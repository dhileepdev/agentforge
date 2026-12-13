// Package persistence provides the reversible SQLite import foundation. JSON
// files remain authoritative until a later task adopts database-backed stores.
package persistence

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

const schemaVersion = 1

const (
	maxLegacyRecords = 10000
	maxLegacyRecord  = 16 << 20
	maxLegacyBatch   = 64 << 20
)

// LegacyFile is one existing JSON record copied into the staging database.
// Path is a repository-relative logical source path, never a host path.
type LegacyFile struct {
	Path string
	Data []byte
}

// LegacyRecord preserves the exact bytes so imports can be compared or
// discarded without transforming the original JSON representation.
type LegacyRecord struct {
	Path   string
	SHA256 string
	Data   []byte
}

// Open creates or opens a local SQLite database and applies embedded
// migrations. WAL is intended only for a local filesystem, as required by
// ADR-0012. The caller owns the returned database handle.
func Open(ctx context.Context, filename string) (*sql.DB, error) {
	if strings.TrimSpace(filename) == "" {
		return nil, errors.New("database filename is required")
	}
	filename, err := filepath.Abs(filename)
	if err != nil {
		return nil, err
	}
	if err := ensureDatabaseFile(filename); err != nil {
		return nil, err
	}
	dsn := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filename)}).String() + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ensureDatabaseFile(filename string) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		return err
	}
	info, err := os.Lstat(filename)
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("SQLite database path must be a regular file")
		}
		if info.Mode().Perm()&0077 != 0 {
			return errors.New("SQLite database permissions must be private (0600 or stricter)")
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		info, statErr := os.Lstat(filename)
		if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return errors.New("SQLite database path must be a private regular file")
		}
		return nil
	}
	return f.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return fmt.Errorf("database schema %d is newer than supported schema %d", version, schemaVersion)
	}
	if version == schemaVersion {
		return tx.Commit()
	}
	sqlBytes, err := migrations.ReadFile("migrations/001_legacy_import.sql")
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
		return fmt.Errorf("apply SQLite migration 1: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
		return err
	}
	return tx.Commit()
}

// ImportLegacy copies a batch atomically. It validates paths and JSON before
// opening the transaction, and never modifies the source files.
func ImportLegacy(ctx context.Context, db *sql.DB, files []LegacyFile) (string, error) {
	if len(files) == 0 {
		return "", errors.New("no legacy records to import")
	}
	if len(files) > maxLegacyRecords {
		return "", fmt.Errorf("legacy import exceeds %d records", maxLegacyRecords)
	}
	seen := make(map[string]struct{}, len(files))
	var totalBytes int64
	for _, file := range files {
		if err := validateSourcePath(file.Path); err != nil {
			return "", err
		}
		if _, ok := seen[file.Path]; ok {
			return "", fmt.Errorf("duplicate legacy source path %q", file.Path)
		}
		seen[file.Path] = struct{}{}
		if !json.Valid(file.Data) {
			return "", fmt.Errorf("invalid JSON in legacy source %q", file.Path)
		}
		if len(file.Data) > maxLegacyRecord {
			return "", fmt.Errorf("legacy source %q exceeds %d bytes", file.Path, maxLegacyRecord)
		}
		totalBytes += int64(len(file.Data))
		if totalBytes > maxLegacyBatch {
			return "", fmt.Errorf("legacy import exceeds %d bytes", maxLegacyBatch)
		}
	}
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", fmt.Errorf("create import ID: %w", err)
	}
	batchID := hex.EncodeToString(randomID[:])
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "INSERT INTO legacy_import_batches(id, created_at, record_count) VALUES(?, ?, ?)", batchID, time.Now().UTC().Format(time.RFC3339Nano), len(files)); err != nil {
		return "", err
	}
	for _, file := range files {
		digest := sha256.Sum256(file.Data)
		if _, err := tx.ExecContext(ctx, "INSERT INTO legacy_records(batch_id, source_path, sha256, payload) VALUES(?, ?, ?, ?)", batchID, file.Path, hex.EncodeToString(digest[:]), file.Data); err != nil {
			return "", fmt.Errorf("import legacy source %q: %w", file.Path, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return batchID, nil
}

// ReadLegacy returns one imported batch in source-path order and verifies each
// record's digest before returning it.
func ReadLegacy(ctx context.Context, db *sql.DB, batchID string) ([]LegacyRecord, error) {
	var expected int
	if err := db.QueryRowContext(ctx, "SELECT record_count FROM legacy_import_batches WHERE id = ?", batchID).Scan(&expected); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT source_path, sha256, payload FROM legacy_records WHERE batch_id = ? ORDER BY source_path", batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []LegacyRecord
	for rows.Next() {
		var record LegacyRecord
		if err := rows.Scan(&record.Path, &record.SHA256, &record.Data); err != nil {
			return nil, err
		}
		digest := sha256.Sum256(record.Data)
		if hex.EncodeToString(digest[:]) != record.SHA256 {
			return nil, fmt.Errorf("legacy record digest mismatch for %q", record.Path)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(records) != expected {
		return nil, fmt.Errorf("legacy batch %q has %d records; expected %d", batchID, len(records), expected)
	}
	return records, nil
}

// DiscardImport removes only a staging batch. The JSON source files are not
// touched, so this is a safe rollback while JSON remains authoritative.
func DiscardImport(ctx context.Context, db *sql.DB, batchID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM legacy_import_batches WHERE id = ?", batchID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("import batch %q not found", batchID)
	}
	return tx.Commit()
}

func validateSourcePath(source string) error {
	if source == "" || path.IsAbs(source) || path.Clean(source) != source || source == "." || strings.Contains(source, "\\") {
		return fmt.Errorf("invalid legacy source path %q", source)
	}
	for _, segment := range strings.Split(source, "/") {
		if segment == ".." || segment == "." || segment == "" {
			return fmt.Errorf("invalid legacy source path %q", source)
		}
	}
	if !strings.HasSuffix(source, ".json") {
		return fmt.Errorf("legacy source %q must be JSON", source)
	}
	return nil
}
