# ADR-0008: Local context hardening
Status: Accepted for v0.3.1

Use Unix flock for registry and task/skill transactions instead of PID/TTL deletion, avoiding stale-owner races on local filesystems. Retain lock files; kernel releases ownership on exit. Legacy directory locks require manual migration. No distributed locking guarantee.

Keep schema 1 task JSON; append per-attempt logs and JSON metadata. Verification is evidence of command success, not proof of functional correctness. Logs are sensitive and not tamper-proof. Markdown is a generated marked projection, not an independent source of truth.

Skill manifests store last accepted upstream release and hash per adapter path. Compare baseline, local and upstream; upgrade only known clean or missing files. Preserve conflicts for manual merge. Full baseline content and automatic three-way text merging are deferred.

Alternative: SQLite and transactional migration. Deferred to avoid new dependencies and preserve existing project formats. Individual atomic writes do not guarantee cross-file atomicity.
