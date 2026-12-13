package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAppliesMigrationIdempotentlyAndCreatesPrivateDatabase(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "state", "agentforge.db")
	for range 2 {
		db, err := Open(ctx, filename)
		if err != nil {
			t.Fatal(err)
		}
		var version int
		if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version != schemaVersion {
			t.Fatalf("schema version = %d, want %d", version, schemaVersion)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("database permissions = %04o, want 0600", got)
	}
}

func TestOpenRejectsUnsafePathAndNewerSchema(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	link := filepath.Join(root, "link.db")
	if err := os.Symlink(filepath.Join(root, "target.db"), link); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(ctx, link); err == nil {
		db.Close()
		t.Fatal("expected symlink path to be rejected")
	}
	shared := filepath.Join(root, "shared.db")
	if err := os.WriteFile(shared, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(ctx, shared); err == nil {
		db.Close()
		t.Fatal("expected group/world-readable database path to be rejected")
	}

	filename := filepath.Join(root, "newer.db")
	db, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if db, err = Open(ctx, filename); err == nil {
		db.Close()
		t.Fatal("expected unsupported future schema to be rejected")
	}
}

func TestLegacyImportPreservesBytesAndCanBeRolledBack(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := Open(ctx, filepath.Join(root, "agentforge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	registry := []byte("{\n  \"demo\": {\"path\": \"/work/demo\"}\n}\n")
	run := []byte("{\"id\":\"abc\",\"status\":\"verified\"}\n")
	registryPath := filepath.Join(root, "projects.json")
	runPath := filepath.Join(root, "run.json")
	if err := os.WriteFile(registryPath, registry, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runPath, run, 0600); err != nil {
		t.Fatal(err)
	}
	batchID, err := ImportLegacy(ctx, db, []LegacyFile{{Path: "config/projects.json", Data: registry}, {Path: "runs/abc/run.json", Data: run}})
	if err != nil {
		t.Fatal(err)
	}
	records, err := ReadLegacy(ctx, db, batchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].Path != "config/projects.json" || string(records[0].Data) != string(registry) {
		t.Fatalf("imported records = %#v", records)
	}
	digest := sha256.Sum256(registry)
	if records[0].SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("digest = %s, want %x", records[0].SHA256, digest)
	}
	if err := DiscardImport(ctx, db, batchID); err != nil {
		t.Fatal(err)
	}
	if records, err = ReadLegacy(ctx, db, batchID); err == nil || len(records) != 0 {
		t.Fatalf("records after rollback = %#v, err = %v; want missing batch", records, err)
	}
	if got, err := os.ReadFile(registryPath); err != nil || string(got) != string(registry) {
		t.Fatalf("JSON source changed after rollback: %q, %v", got, err)
	}
	if got, err := os.ReadFile(runPath); err != nil || string(got) != string(run) {
		t.Fatalf("JSON source changed after rollback: %q, %v", got, err)
	}
	if err := DiscardImport(ctx, db, batchID); err == nil {
		t.Fatal("discarding a missing batch should fail")
	}
}

func TestLegacyImportFailureRollsBackWholeBatch(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "agentforge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_second_record BEFORE INSERT ON legacy_records
WHEN NEW.source_path = 'runs/fail.json' BEGIN SELECT RAISE(ABORT, 'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = ImportLegacy(ctx, db, []LegacyFile{{Path: "config/projects.json", Data: []byte(`{}`)}, {Path: "runs/fail.json", Data: []byte(`{}`)}})
	if err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("ImportLegacy error = %v, want injected SQL failure", err)
	}
	var batches, records int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM legacy_import_batches").Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM legacy_records").Scan(&records); err != nil {
		t.Fatal(err)
	}
	if batches != 0 || records != 0 {
		t.Fatalf("partial import survived rollback: batches=%d records=%d", batches, records)
	}
}

func TestReadLegacyRejectsTamperedPayloadAndMissingBatch(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "agentforge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	batchID, err := ImportLegacy(ctx, db, []LegacyFile{{Path: "config/projects.json", Data: []byte(`{}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLegacy(ctx, db, "missing"); err == nil {
		t.Fatal("expected a missing batch to be rejected")
	}
	if _, err := db.ExecContext(ctx, "UPDATE legacy_records SET sha256 = ? WHERE batch_id = ?", strings.Repeat("0", 64), batchID); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLegacy(ctx, db, batchID); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("ReadLegacy error = %v, want digest mismatch", err)
	}
}

func TestLegacyImportRejectsUnsafePathsAndInvalidJSON(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "agentforge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, file := range []LegacyFile{
		{Path: "../outside.json", Data: []byte(`{}`)},
		{Path: "/absolute/path.json", Data: []byte(`{}`)},
		{Path: "config/broken.json", Data: []byte(`{`)},
		{Path: "config/projects.txt", Data: []byte(`{}`)},
	} {
		if _, err := ImportLegacy(ctx, db, []LegacyFile{file}); err == nil {
			t.Fatalf("ImportLegacy accepted %#v", file)
		}
	}
	var batches int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM legacy_import_batches").Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if batches != 0 {
		t.Fatalf("validation failures wrote %d batches", batches)
	}
}
