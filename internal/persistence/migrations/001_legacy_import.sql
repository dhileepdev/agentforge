CREATE TABLE legacy_import_batches (
    id TEXT PRIMARY KEY NOT NULL,
    created_at TEXT NOT NULL,
    record_count INTEGER NOT NULL CHECK (record_count > 0)
);

CREATE TABLE legacy_records (
    batch_id TEXT NOT NULL REFERENCES legacy_import_batches(id) ON DELETE CASCADE,
    source_path TEXT NOT NULL,
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
    payload BLOB NOT NULL,
    PRIMARY KEY (batch_id, source_path)
);
