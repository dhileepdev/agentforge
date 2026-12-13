# ADR-0014: Revision-bound run approvals

Status: accepted for v0.5.1 development

Represent the immutable execution plan as a versioned, ordered JSON record and bind execution approval to its SHA-256 fingerprint. A separate canonical run revision covers the visible record state, including status, candidate and verification commits. The dashboard sends the revision shown to the user with approval, start and merge requests; the CLI accepts the same optional `--revision` value. Reject a request if the run changed after the displayed snapshot. Starting also requires the persisted approval fingerprint to match the current plan.

Bind merge approval to the exact candidate commit and current run revision. Under the per-run lock and global merge lock, require the candidate to equal the verified commit, remain reachable from the approved base, and retain a valid verification seal. After fast-forward, confirm that the target branch points exactly at the approved candidate and that the worktree is clean before marking the run merged. Preserve the `merging` state when these postconditions fail so explicit recovery can inspect the target. Keep existing CLI callers working: direct CLI operations without `--revision` validate against the current durable run record and its stored approval; dashboard actions always include the reviewed revision.

Older approved records do not contain the new approval binding and must be replanned. Older verified records use a legacy policy digest and must be reverified before merge. A changed planned record can receive a new approval only through a fresh approval action.

These fingerprints detect stale UI state and accidental record edits; they are not signatures or tamper-proof storage. A local process able to rewrite run records, evidence and hashes remains trusted. The merge locks coordinate AgentForge processes but not arbitrary external Git writers. Post-merge target checks fail conservatively if the target moves during the operation. No unattended execution is enabled.

Alternatives considered: server-side approval tokens with expiry, signed records, and database-backed transactions. Defer these to avoid new identity, key-management and persistence requirements before local workflows are validated.
