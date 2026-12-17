# AgentForge

<p align="center"><img src="internal/dashboard/brand-mark.svg" width="96" height="96" alt="AgentForge mark"></p>

**Make your repository ready for AI coding agents.**

AgentForge adds project instructions, reusable skills, and a focused plan for Codex, Claude, Cursor, Gemini, and OpenCode. The files live in your repository, where your team can review them with Git.

[![GitHub stars](https://img.shields.io/github/stars/dhileepdev/agentforge?style=social)](https://github.com/dhileepdev/agentforge/stargazers)
[![Release downloads](https://img.shields.io/github/downloads/dhileepdev/agentforge/total?label=release%20downloads)](https://github.com/dhileepdev/agentforge/releases)

These public counts come from GitHub. AgentForge does not collect in-app usage telemetry.

## Install

### Download a binary

Get the latest release from **[AgentForge Releases](https://github.com/dhileepdev/agentforge/releases)**. Choose the archive for your operating system and processor, then verify it with `checksums.txt` from the same release.

| System | Archive |
| --- | --- |
| macOS, Apple silicon | `agentforge_VERSION_darwin_arm64.tar.gz` |
| macOS, Intel | `agentforge_VERSION_darwin_amd64.tar.gz` |
| Linux, ARM64 | `agentforge_VERSION_linux_arm64.tar.gz` |
| Linux, x86-64 | `agentforge_VERSION_linux_amd64.tar.gz` |

Replace `VERSION` with the release number. **Binary downloads will appear on the Releases page when the first release is published.**

### Homebrew

The Homebrew Formula is being prepared and will be available after its review and merge. Then install with:

```sh
brew tap dhileepdev/agentforge https://github.com/dhileepdev/agentforge
brew install agentforge
```

### Install script

On macOS or Linux, download and inspect the installer before running it:

```sh
curl -fsSLo install-release.sh https://raw.githubusercontent.com/dhileepdev/agentforge/main/scripts/install-release.sh
less install-release.sh
bash install-release.sh
```

To install a specific version, run `bash install-release.sh --version VERSION`. The installer checks the archive's SHA-256 checksum and installs AgentForge under `~/.local`. Ensure `~/.local/bin` is on your `PATH`. This method will work after the first binary release is published.

### Build from source

For now, you can build from a checkout. This requires Go and Git:

```sh
git clone https://github.com/dhileepdev/agentforge.git
cd agentforge
bash scripts/install.sh
```

## Get started

<table>
<tr><td><img src="internal/dashboard/brand-mark.svg" width="56" height="56" alt=""></td><td><strong>Initialize a project, then review what your coding assistant will follow.</strong><br>AgentForge adds project instructions and skills locally. Planning stays reviewable: inspect the generated plan and prompts before implementation.</td></tr>
</table>

Initialize and validate a project:

```sh
agentforge init --blueprint ai-agent ~/Projects/my-agent
agentforge validate ~/Projects/my-agent
```

Run `agentforge --help` to see the available commands and examples. Running `agentforge` without arguments shows the same help page.

To create a plan from your idea, edit `docs/IDEA.md` in the new project and ask your coding assistant to follow `.agentforge/prompts/plan-agents-from-idea.md` and the `agent-planner` skill. Review `docs/AGENT_PLAN.md` and the generated prompts before starting implementation.

## What it sets up

- Repository instructions for Codex, Claude, Cursor, Gemini, and OpenCode.
- Reusable project skills and a structured idea-to-plan workflow.
- Validation that detects missing or changed managed instructions and project context.
- Reviewable project state stored alongside your code.

AgentForge provides workflow guardrails; it does not force a model to obey instructions or sandbox local tools. Review generated changes and agent output.

## Documentation

- [Project instructions and agent planning](docs/releases/positioning-and-distribution.md)
- [Brand mark and design usage](docs/branding.md)
- [v0.5.1 release acceptance](docs/releases/v0.5.1.md)
- [Architecture decisions](docs/decisions/)
- [Security guidance](standards/SECURITY.md)
- [Contributing and development guidance](AGENTS.md)

## Development

```sh
go test -race ./...
go vet ./...
bash scripts/test.sh
```

## License

See [LICENSE](LICENSE).
