# ADR-0019: Managed project guardrails and instruction-bound runs

Status: Accepted for AF-008

## Decision

New and adopted projects receive one canonical, AgentForge-managed guardrail policy plus a managed instruction block in the supported assistant entrypoints: Codex `AGENTS.md`, Claude `CLAUDE.md`, Gemini `GEMINI.md`, Cursor `.cursor/rules/agentforge.mdc`, OpenCode `.opencode/AGENTS.md`, and the native OpenCode guardrails skill at `.opencode/skills/agentforge-guardrails/SKILL.md`. Bootstrap appends or refreshes only its marked block, preserves surrounding user instructions, and refuses symlinked managed paths. `agentforge validate` and registration fail closed if the canonical policy, block, or required project context is missing or modified. Running `agentforge init` restores managed blocks from the AgentForge installation.

Before planning, the orchestrator fingerprints the policy and all recognized project instruction inputs: assistant entrypoints, project context/state/tasks/handoff/security register/session notes, accepted Markdown decisions, AgentForge standards/prompts, and installed assistant skills, including `.opencode/skills`. The ordered relative paths and bytes are hashed with bounded per-file and total sizes. The digest is bound into the canonical plan, revision fingerprint, and approval policy. Approval rejects drift since planning; start and merge reject drift since approval. Candidate submit and verify reject changes to the instruction set, including changes by verification commands.

## Trust boundary

These controls gate AgentForge's supported CLI workflow and tell assistants how to handle untrusted input, conflicts, approvals, testing, and evidence. They do not cryptographically authenticate the local toolkit source, force an arbitrary model or editor to obey instructions, sandbox provider processes, or prevent a same-user process from modifying local files. Projects must retain human review and OS-level protections for secrets and execution.

## Consequences

- Existing repositories can be adopted with `agentforge init`; registration without a passing policy validation is rejected.
- Existing user instructions remain in place around the managed block. Project owners may add compatible instructions; validation rejects edits to the managed block and the execution digest binds all recognized instructions.
- Intentional policy or instruction changes require bootstrap refresh, review, and a new run approval.
- Old run records without an instruction digest cannot start or merge; abandon and replan them.
- The bounded fingerprint rejects symlinks in recognized instruction trees, oversized instruction files/sets, and projects with more than 50,000 entries or 32 levels of nesting while locating assistant instructions.

## Alternatives considered

- Copy instruction files without validation: rejected because missing, weakened, or stale instructions would still pass onboarding.
- Treat project policy text as a sandbox or cryptographic trust anchor: rejected because a same-user local process can modify source and files, and model instructions are cooperative controls.
- Fingerprint the whole repository: rejected because source changes are the run's intended output; bind only recognized instruction and policy inputs.
