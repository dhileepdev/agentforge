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

Requires Go 1.22+, Git and Bash. No external Go modules required.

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

Remove any v0.1 shell function named agentforge (`unset -f agentforge` and remove its definition from ~/.zshrc). Persist PATH and AGENTFORGE_HOME in ~/.zshrc. Use `register --name NAME PATH` to register without installing files. Flags precede paths. Registry defaults to ~/.config/agentforge/projects.json; override with AGENTFORGE_CONFIG_DIR. Registry writes are atomic but concurrent writers are not supported. Checkpoints append session records with Git evidence and user-reported notes; they do not run tests, update task completion, or commit. Review state and handoff manually or with the coding agent. Run `bash scripts/test.sh` and `bash scripts/test-cli.sh` to verify. Use trusted local repositories and do not put secrets in checkpoint notes. Existing shell scripts are retained.
