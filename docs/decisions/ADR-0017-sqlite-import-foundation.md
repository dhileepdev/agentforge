# ADR-0017: Reversible SQLite import foundation

Status: Accepted for AF-006

## Decision

Use `database/sql` with `modernc.org/sqlite` v1.34.5 for the local SQLite foundation. This release is pure Go, supports the project's macOS and Linux targets, bundles SQLite 3.46.0, and declares Go 1.21, preserving AgentForge's Go 1.22 module floor. The current v1.64.0 release requires Go 1.26, so adopting it would silently raise the accepted compatibility floor. `mattn/go-sqlite3` was not selected because its CGO/compiler requirement complicates native and cross-platform builds.

Use an embedded, numbered SQL migration and SQLite `user_version`; apply migration DDL transactionally. Open local databases with WAL, a bounded busy timeout, one connection, and foreign key enforcement. Keep database files private. WAL is supported only on a local filesystem.

AF-006 adds a staging table that stores each legacy JSON document byte-for-byte with its logical source path and SHA-256 digest. Each batch imports in one transaction, is validated on read, and can be discarded transactionally. The JSON source remains unchanged and authoritative. The package does not switch application reads or writes to SQLite and does not infer or transform domain records.

## Consequences

- Driver and migration behavior can be exercised without changing the active JSON contracts.
- Import failures leave no partial batch; explicit discard removes the copied batch while original JSON remains intact.
- Before any runtime persistence cutover, a follow-on decision must inventory every JSON store, provide a typed import/export path, validate counts and domain invariants, and exercise backup/restore on representative data.
- `modernc.org/sqlite` v1.34.5 brings a transitive `golang.org/x/sys` v0.22.0 module advisory (GO-2026-5024) for an uncalled Windows-only API. The project targets macOS and Linux; govulncheck reports no reachable or imported-package vulnerabilities. The fixed x/sys v0.44.0 raises its module floor to Go 1.25, so upgrading it would conflict with the accepted Go 1.22 compatibility floor. Reassess this residual when the driver is upgraded or Windows is supported.

## Alternatives considered

- Latest `modernc.org/sqlite`: pure Go and newer bundled SQLite, but requires Go 1.26.
- `mattn/go-sqlite3`: mature `database/sql` integration, but requires CGO and a C compiler.
- Goose or another migration dependency: deferred; one small embedded migration does not justify another dependency yet.
- Direct runtime conversion from JSON to relational tables: deferred until typed store mappings and production backup/restore semantics are specified and tested.
