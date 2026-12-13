# AgentForge v0.1.0
Portable file-based AI engineering toolkit. Requires Bash (macOS system Bash supported) and Git. No API keys or runtime services.
## Install
Unzip, enter agentforge, run `git log -1` and `bash scripts/test.sh`. Keep this repository as the canonical source.
## New project
`./scripts/new-project.sh ~/Projects/my-app web-app`
## Adopt existing projects
`./scripts/bootstrap.sh ~/Projects/DevFlow cli-tool`
`./scripts/bootstrap.sh ~/Projects/SentinelAI ai-agent`
`./scripts/bootstrap.sh ~/Projects/SocialHub web-app`
Adjust paths to actual repositories. Bootstrap adds missing files only, initializes Git if outside a worktree, and does not commit consumer changes. Existing AGENTS.md or tool instructions are preserved: manually merge references to .agentforge/AGENTS.md and .project files. Review git diff and untracked files before committing. Do not run concurrently against the same target. Use trusted local directories.
## Daily workflow
Open repository in coding agent; ask it to read .agentforge/prompts/resume-session.md and follow canonical instructions. Select approved task; implement and test; use end-session.md to checkpoint. Commit reviewed state with code. For existing projects reconcile real progress before changing the default discovery state.
## Tool adapters
Codex uses AGENTS.md; Claude uses CLAUDE.md; Cursor uses .cursor/rules; Gemini uses GEMINI.md. Skills are copied into tool-specific directories for convenience; automatic discovery varies by version. Explicitly request the skill path if needed. No global home configuration is changed. `sync-skills.sh` adds missing skills and reports differences without replacing files.
## Scope
Six blueprints are planning templates, not runnable applications. Eight skills are reusable instructions, not persistent processes. Persistence is Git-backed project state. No autonomous execution, remote repository creation or cloud deployment is included.
## Versioning
Review changes in this repository and commit new versions. Consumer repositories should review and merge upstream changes explicitly. Never put credentials, private exports or tokens in project context.

## v0.2.0 Go CLI

Requires Go 1.22+, Git and Bash. The module selects the security-patched Go 1.27.5 toolchain; Go's default toolchain mode downloads it when the installed Go is older. Set `GOTOOLCHAIN=local` only when the local toolchain is already at least 1.27.5. Manual workflows need no API keys or hosted runtime services; provider CLIs require their own local installations and authentication.

```sh
export AGENTFORGE_HOME="$PWD" # from toolkit root
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/agentforge" ./cmd/agentforge
export PATH="$HOME/.local/bin:$PATH"
agentforge doctor
agentforge init --blueprint ai-agent "$HOME/Projects/SentinelAI"
agentforge list
agentforge status SentinelAI
agentforge resume SentinelAI
agentforge checkpoint --note 'Describe actual work and checks' SentinelAI
agentforge validate SentinelAI
agentforge sync SentinelAI
```

Remove any v0.1 shell function named agentforge (`unset -f agentforge` and remove its definition from ~/.zshrc). Persist PATH and AGENTFORGE_HOME in ~/.zshrc. Use `register --name NAME PATH` to register an already initialized project that passes managed guardrail validation; use `init` to adopt and bootstrap another repository. Flags precede paths. Registry defaults to ~/.config/agentforge/projects.json; override with AGENTFORGE_CONFIG_DIR. Registry writes are atomic but concurrent writers are not supported. Checkpoints append session records with Git evidence and user-reported notes; they do not run tests, update task completion, or commit. Review state and handoff manually or with the coding agent. Run `bash scripts/test.sh` and `bash scripts/test-cli.sh` to verify. Use trusted local repositories and do not put secrets in checkpoint notes. Existing shell scripts are retained.

## v0.3.0 structured context

Install with `bash scripts/install.sh`. Remove legacy shell wrappers manually; the installer does not edit shell startup files. Use `type -a agentforge` to confirm resolution.

Existing commands and registry format remain supported. New commands use flags after the subcommand:

```sh
agentforge task add --project SocialHub --id SH-001 --title 'Validate library' --check 'npm test'
agentforge task add --project SocialHub --id SH-002 --title 'Build' --deps SH-001 --check 'npm run build'
agentforge task next --project SocialHub
agentforge task start --project SocialHub --id SH-001
agentforge task verify --project SocialHub --id SH-001
agentforge task list --project SocialHub
agentforge context inspect --project SocialHub
agentforge context reconcile --project SocialHub
agentforge status --all
agentforge skills outdated --project SocialHub
agentforge skills diff --project SocialHub
agentforge skills upgrade --project SocialHub
```

Task state lives in `.project/tasks.json`; existing Markdown remains untouched and must be reconciled manually. Adding a task is an explicit approval to track it, not to execute it. Verify executes the stored shell command with your local privileges: inspect it first, never verify untrusted repositories. Checks time out after five minutes; exit status and timestamp are stored, output is streamed, not archived. Verification is conservatively invalidated by changes to non-ignored Git-visible files outside `.project/`; ignored files, environment, external dependencies and submodules are not covered. Reconcile resets stale verified tasks to pending. Dependencies must exist before adding a task. A directory lock serializes task operations; remove a stale lock only after confirming no process is active. Registry concurrency remains a limitation.

Skill comparison uses SHA-256 against the installed toolkit VERSION; diff prints hashes, not line diffs. Upgrade fills missing files only and preserves all differing files; no historical per-skill baseline or automatic replacement is implemented. Review changes manually. No agent execution or automatic commits.

### Managed project guardrails (AF-008)

`agentforge init --blueprint NAME PATH` installs a canonical `.agentforge/PROJECT_GUARDRAILS.md` and adds a managed guardrail block to Codex `AGENTS.md`, Claude `CLAUDE.md`, Gemini `GEMINI.md`, and Cursor `.cursor/rules/agentforge.mdc`. Existing instruction text outside that marked block is preserved. `agentforge register` and `agentforge validate` fail if the baseline, assistant instructions, or required project context are missing or modified; rerun `agentforge init` to restore managed files. Do not edit the canonical policy or marked blocks in a consumer project.

Before planning a run, AgentForge validates onboarding and fingerprints the managed policy, recognized assistant instructions, project context/state/tasks/handoff/security register/session notes, accepted Markdown decisions, installed skills, and AgentForge standards/prompts. The digest is part of the run's approved policy and revision. Drift after planning blocks approval; drift after approval blocks start or merge. Candidates and verification commands cannot change recognized project instructions and still pass submission/verification.

These checks apply to AgentForge's supported workflow. Model instructions are cooperative controls: they do not sandbox a provider, force every editor or arbitrary model call to comply, or protect against a process running as the same local user. Treat generated output as untrusted, review changes, and use least-privilege OS credentials. See [ADR-0019](docs/decisions/ADR-0019-project-guardrail-onboarding.md).

## v0.3.1 hardening

Upgrade with `bash scripts/install.sh`, update AGENTFORGE_HOME, remove the old shell function, and verify `agentforge version` returns 0.3.1. Do not run older binaries concurrently with this release.

- `task verify` retains each completed attempt in `.project/evidence/run-*.log` and matching `.json` metadata. Logs may contain secrets; review before sharing. Interrupted attempts may leave orphan logs. No retention policy is automatic.
- `context reconcile` refreshes a marked task snapshot in STATE.md, TASKS.md and HANDOFF.md; prose outside markers is preserved. JSON remains authoritative. This is one-way reconciliation, not a Markdown parser. Files are individually atomic, not a multi-file transaction.
- `skills upgrade` records per-path release/hash baselines in `.project/skills-manifest.json`. Matching or missing files establish baselines; unchanged baseline files upgrade automatically; customized or unknown divergent files are preserved. This is conservative three-way classification, not automatic text merging. `skills diff` displays unified local/upstream diffs.
- Registry, tasks and skills use local Unix advisory locks. Locks release automatically on process exit; persistent `.flock` files must not be deleted while any process may use them. For old `tasks.json.lock` directories, stop all old processes and use `rmdir .project/tasks.json.lock` only after confirming no writer remains. Locks do not coordinate external editors or old binaries.
- Add `.project/*.flock` and `.project/evidence/` to local Git excludes if appropriate; keep evidence private and back it up separately. Never commit secret-bearing logs.

Run `go vet ./...`, `go test -race ./...`, `bash scripts/test.sh`, `bash scripts/test-cli.sh`, and `bash scripts/test-hardening.sh`. CI is configured for Linux and macOS; remote execution is not implied.

## v0.4.0: supervised execution (experimental)

Install with `bash scripts/install.sh`; update AGENTFORGE_HOME to this checkout. Existing commands remain supported. Commit project context and task definitions before planning. Ignore `.project/*.flock` and `.project/evidence/` locally; never commit secrets. Use trusted repositories and reviewed check commands only.

```bash
agentforge task add --project demo --id A --title 'Implement feature' --check 'go test ./...'
# Review and commit the task definition and project changes first.
agentforge run plan --project demo --task A --provider manual --role backend-engineer --prompt 'Implement approved feature' --timeout 300
# Set ID to the printed run ID.
agentforge run show --id "$ID"
agentforge run approve --id "$ID" --yes
agentforge run start --id "$ID"
# Read Worktree from show; edit and commit changes there, not in the main checkout.
agentforge run submit --id "$ID"
agentforge run verify --id "$ID"
agentforge run review --id "$ID"
agentforge run merge --id "$ID" --yes
agentforge task verify --project demo --id A
agentforge context reconcile --project demo
```

Providers: manual, codex, claude, gemini. CLI flags require locally installed/authenticated vendor tools; no live vendor execution was tested. Inspect the provider descriptor in `run show` or `run capabilities`; it declares network, metered-use, host-credential and worktree effects. Approval for a provider marked `metered` requires `agentforge run approve --id ID --yes --revision REVISION --allow-metered`; the dashboard asks for the same explicit charge approval. No bypass flags are supplied. Use manual for Cursor or incompatible versions. Agent output is not trusted as verification. A human must commit the candidate in the worktree before submission. Merge is fast-forward only to the original clean branch at the original base. No automatic push. Reverify the structured task on the target after merge; other task evidence may become stale.

Provider implementations use the `internal/provider.Plugin` contract and are registered explicitly in code. The contract supports CLI, API and local execution modes; only manual and existing CLI providers are currently registered. API/local providers are not downloaded or discovered at runtime. Plugins run in-process with AgentForge privileges and must honor context deadlines and write output through the supervisor; their declared capabilities are reviewed metadata, not a sandbox.

`run list`, `run show --id ID`, `run cancel --id ID` (active subprocess), `run recover --id ID` (interrupted state, marks failed and requires manual inspection). Runs and logs are under `$AGENTFORGE_CONFIG_DIR/runs` or `~/.config/agentforge/runs`. Worktrees are retained for review; remove manually with `git worktree remove PATH` only after preserving changes. Never delete active lock files. Cancellation uses Unix process groups, not a security sandbox; escaped descendants are not guaranteed to stop. Manual work has no enforced timeout. Logs may contain secrets; restrict access and delete according to local policy. Do not use unattended execution. Concurrent external Git writers, malicious repository hooks, ignored files, modified verification scripts, and direct edits to state are not prevented. No automatic scheduler or parallel task reservation is implemented.

Run `go vet ./...`, `go test -race ./...`, and `bash scripts/test-orchestration.sh` plus existing regression scripts. CI matrix configured for Linux/macOS; native macOS and live provider checks remain pending.

## v0.4.1: supervised execution hardening

Stop older AgentForge processes before upgrading. Install with `bash scripts/install.sh`, update AGENTFORGE_HOME and check `agentforge version`. Existing registry and tasks remain readable. Legacy approved runs without policy fingerprints must be abandoned and replanned; legacy verified runs without evidence seals cannot merge through the new gate.

- `agentforge run capabilities`: executable presence, not authentication or version compatibility.
- `agentforge run abandon --id ID --yes`: release a non-running reservation without deleting work.
- `agentforge run cleanup --id ID --yes`: remove a clean merged worktree, retaining its branch and record.
- `agentforge run prune --days 30 --yes`: remove terminal-run output logs older than 30 days. Evidence verification then cannot be repeated from those logs.
- `agentforge run plan --project demo --task A --prompt '...' --provider manual --sandbox-image IMAGE@sha256:DIGEST`: optional Docker verification only. Use a locally installed trusted digest-pinned image containing bash and the test tools. Network disabled, read-only source mount, unprivileged UID, bounded resources. Tests needing writable source or network will fail. Agent execution itself remains on host. Docker daemon and image behavior are not a security guarantee.

Reservations use persisted run records and a global planning lock; all nonterminal records reserve the canonical project path/task pair. Existing duplicates are not automatically resolved. Approval fingerprints and verification log seals detect accidental edits, not a malicious local user who can rewrite both data and hashes. Candidate-controlled tests can still be weakened: review test diffs and use external trusted checks where appropriate. Logs are best-effort redacted, capped at roughly 4 MiB and oversized lines omitted; do not put secrets in prompts or commands. Older logs and task-engine logs are not retroactively redacted. Run output is written to disk rather than streamed. Recovery recognizes a completed fast-forward merge when the target matches the sealed candidate; other interruptions fail conservatively. No unattended scheduler is enabled.

Run `go vet ./...`, `go test -race ./...`, `bash scripts/test-security.sh` and `bash scripts/test-vuln.sh` in addition to previous suites. Docker and vendor CLI live tests require local setup.

## v0.5.0 local dashboard

Run `agentforge dashboard --port 8765` and open the exact URL printed in the terminal. Keep the URL private; its fragment is a session credential. Port 0 chooses an available port. Stop with Ctrl-C; do not expose through a proxy, tunnel or public interface. Sessions expire after eight hours; restart to issue a fresh session. The server listens only on 127.0.0.1. No external frontend assets or runtime are required.

The dashboard shows registered projects, effective dependency status (including stale evidence), provider executable presence, execution history, local evidence seal status, skill diffs, and bounded redacted logs. Select an eligible task and prepare a run. Expand the plan before approving, explicitly start, commit in the worktree, submit, verify, inspect the review diff, and explicitly merge. Cleanup is restricted by existing CLI rules. No unattended execution. The browser uses SSE refresh notifications every three seconds; actions use the same CLI validation and locking as terminal commands. For long-running operations keep the server alive; use `agentforge run recover` after interruption. Logs are previews, not full evidence; inspect full logs locally if necessary. Best-effort redaction is not a secret management guarantee. See ADR-0011 for trust boundaries.

Tests: `go test -race ./...`, `go vet ./...`, `bash scripts/test-dashboard.sh`, `bash scripts/test-vuln.sh` and the previous integration suites. CI includes Linux and macOS. Browser rendering and real provider/Docker execution require local validation; v0.5.1 browser smoke results are recorded in `.project/sessions/005.md`.

## Engineering workspace (v0.5.1 development)
See `.project/CONTEXT.md`, `STATE.md`, `TASKS.md`, `HANDOFF.md` and `SECURITY_REGISTER.md` for the approved local-first development plan. The CLI and toolkit version are aligned at 0.5.1; see [v0.5.1 release acceptance](docs/releases/v0.5.1.md) for the acceptance gate and platform evidence.

### Dashboard session lifecycle (development/v0.5.1)
The printed login URL is single-use and expires after 15 minutes. The independent session cookie expires after eight hours. Rotate session replaces cookie and CSRF credentials; Log out revokes them and closes the session's SSE streams. Restart the dashboard for a fresh login after logout or expiry. Already accepted operations are not cancelled by logout; use explicit run cancellation. Do not share the login URL. Loopback HTTP is not a security boundary against malicious local processes.

The dashboard adapts to narrow screens and offers light/dark themes (initially following the system preference; a local theme choice is saved in browser storage). Project and execution history filters run in the browser. Execution history is paged 10 records at a time; the current snapshot still loads the full run list. Task dependencies are shown as linked nested lists. Keyboard users can skip to the main content; controls have visible focus outlines and changing result counts use live regions.

### Revision-bound run approvals (development/v0.5.1)
Execution approval records the canonical plan fingerprint and start rejects any plan edit after approval. Dashboard approve/start/merge actions include the run revision from the displayed snapshot; stale actions are rejected and require refresh and review. Merge also includes the exact candidate commit and validates that it is the commit that was verified. `agentforge run show --id ID` reports a `Revision` fingerprint; pass it with `--revision` to `run approve`, `run start` or `run merge` when approving from a saved CLI view. For merge, also pass `--candidate` with the displayed candidate hash. Direct CLI calls without `--revision` preserve the existing interface and validate against the current durable run record; use the flag to reject stale saved views. Fingerprints are local integrity checks, not signatures or protection against a malicious process with access to the same files.

On upgrade, planned runs can be reviewed and approved again. Approved runs without the new approval binding must be abandoned and replanned. Verified runs created with the previous fingerprint format must be reverified before merge.

### Durable dashboard operations (development/v0.5.1)
Each dashboard action is written to `$AGENTFORGE_CONFIG_DIR/dashboard/operations/` before its CLI process starts, then finalized with a redacted, bounded result. Recent operations remain visible after restart. On restart, a still-running record with no live operation lock is marked interrupted; AgentForge does not retry it. Inspect the run and use its existing Recover action when needed. SIGINT/SIGTERM cancels active process groups and records the result. An abrupt kill can leave a child process running, so inspect both the journal and run state before retrying. Journal files are local, retained indefinitely, and are not tamper-proof.

### Provider plugin contract and supervised execution (AF-007)

Each planned run stores the provider ID, implementation version, mode and declared effects. These fields are included in the canonical approval policy; a descriptor change invalidates approval and requires replanning. A provider starts only after the ordinary explicit approve/start transitions. Providers marked metered additionally require `--allow-metered`; the dashboard's approval prompt calls out possible charges. `run capabilities` reports the declared effects and CLI executable presence only; it does not test authentication or provider health.

The plugin contract supports CLI, API and local providers, but the default registry currently contains only manual, Codex CLI, Claude CLI and Gemini CLI. New implementations must be explicitly registered in application code. Runtime discovery, plugin downloads, live API integrations, paid calls and unattended execution are not enabled. Plugins execute in-process and therefore remain trusted code; capability declarations do not enforce OS-level isolation. Existing planned runs can be approved with the current descriptor. Older approved or verified runs whose policy omits the provider descriptor cannot continue through start or merge; abandon and replan them.
