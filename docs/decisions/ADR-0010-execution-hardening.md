# ADR-0010: Supervised execution hardening
Status: accepted for v0.4.1 (experimental)

Use run records as reservations under a global planning lock rather than a separate database. Terminal states release reservations; abandon preserves artifacts. Bind the approved plan and verification log to SHA-256 fingerprints. These are integrity checks, not signatures or immutable storage. Preserve the existing explicit merge gate and recover completed fast-forward transactions by checking target branch, commit and evidence. Do not guess on other interrupted operations.

Use bounded best-effort line redaction for orchestration output and explicit terminal log pruning. Do not automatically delete failed worktrees. Docker verification is opt-in, manual-provider only, with a pinned image, read-only bind mount and disabled network; agent sandboxing is deferred. Provider discovery reports executable presence only. Alternatives include SQLite transactions, signed evidence and VM isolation; defer these until the local supervised workflow is validated. No unattended execution is authorized.
