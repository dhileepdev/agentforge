# ADR-0015: Durable dashboard operation journal

Status: accepted for v0.5.1 development

Persist one versioned JSON record per dashboard action under the private AgentForge config directory. Write the `running` record atomically and durably before starting the fixed-argv CLI command, then persist a terminal result. Store only action, run ID, timestamps, status and a redacted message capped at 4 KiB; never store prompts, complete arguments or logs. Use private directory/file permissions and reject symlinks, malformed entries and records over 16 KiB. Atomic writes sync the file and containing directory.

Hold a global active-operation lock across non-cancel actions and a per-operation lock for each journal record. On startup and authenticated snapshots, mark a `running` entry interrupted only when its per-operation lock can be acquired. A lock still held by another dashboard process means the action is live. Never replay an interrupted action automatically; expose the operation and associated run ID so a person can inspect run state and use the existing explicit recovery action.

On SIGINT or SIGTERM, stop accepting actions, cancel active command contexts (which terminate the process group), wait for action goroutines to finalize their records, then exit. A forced kill can release locks while a child process survives; the journal marks the record interrupted, but the user must inspect the run and process state before retrying.

Keep all journal records on disk; the dashboard returns the newest 100. Retention and pagination are deferred to later dashboard work. These files are local operational history, not authenticated audit evidence: same-user processes can rewrite them. Redaction is best effort, though prompts and full arguments are excluded by design.

Alternatives: one append-only event log, a database-backed queue, or automatic CLI recovery. Per-operation files reuse the existing atomic local store, isolate writes, and make interrupted state easy to identify. SQLite remains deferred until import and rollback tests are planned. Automatic recovery is rejected because command completion and repository state cannot safely be inferred after every crash point.
