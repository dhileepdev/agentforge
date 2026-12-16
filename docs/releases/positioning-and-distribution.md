# AgentForge positioning and distribution

## Who we are trying to reach

Initial audience: independent developers and small engineering teams that use more than one AI coding assistant and want each new repository to start with project-specific instructions, skills, and reviewable context.

The first release should optimize for a first successful project initialization, not for the number of package managers supported. AgentForge already supports Codex, Claude, Cursor, Gemini, and OpenCode project files. Its central value is getting those instructions into the repository and keeping the process reviewable in Git.

## Positioning options

### Recommended lead: prepare the repository for AI coding

**Headline:** Make your repository ready for AI coding agents.

**Description:** AgentForge adds project instructions, reusable skills, and an idea-to-agent plan for Codex, Claude, Cursor, Gemini, and OpenCode. Keep the setup in Git and review what each assistant receives.

This leads with a concrete job and supported tools. It avoids promising that a model will obey its instructions.

### Alternative: one project playbook across assistants

**Headline:** One project playbook for the coding assistants your team uses.

This angle fits teams that switch between tools or have different personal preferences. Lead with it only after a short demo shows the generated files and their locations.

### Alternative: turn an idea into focused agent prompts

**Headline:** Turn a rough project idea into a plan your coding assistant can use.

This angle highlights `docs/IDEA.md`, `docs/AGENT_PLAN.md`, and compact role prompts. Avoid promising a measured token reduction until a benchmark compares equivalent tasks and providers.

## Distribution by platform

| Channel | Audience and fit | Current state | Next evidence |
| --- | --- | --- | --- |
| GitHub release archives | Developers who want a direct download or automation | GoReleaser config builds macOS/Linux amd64/arm64 archives with toolkit resources and checksums | First authorized tagged release; test install on clean macOS and Linux hosts |
| Homebrew Formula | macOS and Linux users who already use Brew | Formula generator and release PR workflow are implemented; formula is not public until release and PR merge | Review generated formula, `brew audit`, install/upgrade smoke test |
| Shell installer | macOS/Linux users who want a one-command setup | Latest/pinned installer verifies SHA-256 and installs user-local files | Clean-machine tests on macOS and Linux, then publish docs with the first release |
| Debian/RPM/Arch packages | Linux users who prefer `apt`, `dnf`, or `pacman` | Not configured | Add only after early users request distro-native updates; test package upgrade and uninstall behavior |
| Docker image | Teams running AgentForge in a self-hosted environment | Approved as a deployment target, but image packaging and runtime acceptance are not part of this task | Define CLI versus dashboard image use, persistence, non-root behavior, and upgrade/backup expectations |
| Scoop or WinGet | Windows developers | Not supported by the current release targets or CI matrix | Treat Windows as a platform decision first; add native Windows CI, path/process tests, and assistant adapter review before packaging |
| `go install` | Go developers comfortable building from source | Possible through the Go module; requires Go and dependency downloads | Offer as a secondary contributor path, not the default install |

Avoid adding every package manager before there is evidence of demand. Homebrew and the shell installer cover the approved macOS/Linux audience; GitHub archives cover direct and scripted use.

## Launch angles and sample copy

### README first fold

> **Make your repository ready for AI coding agents.**
>
> AgentForge bootstraps project instructions, reusable skills, and a focused agent plan for Codex, Claude, Cursor, Gemini, and OpenCode. The files live in your repository, so your team can review and maintain them with Git.

Primary action: install AgentForge and initialize a project. Secondary action: inspect the generated plan and assistant instructions before using an agent.

### Short release announcement

> AgentForge gives a new project a useful starting point for AI-assisted engineering. It adds repository-level instructions for five coding assistants, a structured idea file, and a small role-and-skill plan with focused prompts. Everything stays in the project for review. AgentForge does not make models obey instructions or sandbox local tools.

### Demo outline (under one minute)

1. Start with an empty project directory.
2. Run `agentforge init --blueprint web-app ./sample-app`.
3. Open `docs/IDEA.md` and fill in the product constraints.
4. Show `docs/AGENT_PLAN.md` and the generated prompt folder.
5. Show the assistant-specific skill paths and run `agentforge validate ./sample-app`.
6. End with the Git diff, so viewers can see what the command changed.

The demo should use a real sample project and show the actual current output. Do not use fabricated metrics or imply automatic agent spawning.

## Claims to keep accurate

- Say “adds reviewable project instructions” rather than “ensures every model follows guardrails.”
- Say “works with the checked-in adapters for Codex, Claude, Cursor, Gemini, and OpenCode” rather than “works with every model.”
- Say “creates compact prompts” rather than claiming a percentage of token savings until measured.
- Explain that validation binds project inputs to approvals, but local providers still run with the user's privileges and are not sandboxed.
- Do not imply that a Homebrew install or shell checksum makes the release immune to a compromised GitHub account or release pipeline.

## First release sequence

1. Review and commit the implementation, then run hosted CI on the release commit.
2. Enable the repository Actions setting that permits `GITHUB_TOKEN` to create pull requests, then publish an authorized stable tag after the commit lands on `main`.
3. Review and merge the generated Homebrew formula PR; test formula install and upgrade on a clean Mac and Linux machine.
4. Test the release installer on clean macOS arm64 and Linux amd64 hosts; then add the remaining supported architectures.
5. Publish the demo and announcement with exact install commands and a link to the security limitations.
6. Review GitHub release downloads, formula install issues, and user-reported first-run failures. Do not add product telemetry without a separate privacy decision.

## Early success signals

- A new user installs AgentForge and completes `agentforge init` plus `agentforge validate` without help.
- Users keep the generated files and customize the idea/plan rather than deleting the bootstrap output.
- Issues reveal concrete platform or assistant gaps instead of basic install failures.
- More than one team reports using the same repository guardrails across different assistants.

GitHub stars and release downloads can show reach, but they do not establish successful onboarding or ongoing use.
