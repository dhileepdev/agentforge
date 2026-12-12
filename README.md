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
