# ADR-0021: Binary, Homebrew, and bootstrap distribution

## Status
Accepted

## Context

AgentForge is a Go CLI, but its `init`, `sync`, and `doctor` commands also need checked-in scripts, templates, skills, adapters, and guardrail documents. A binary-only package would install successfully but fail when those commands are used. Users need a supported install path that does not require a local Go toolchain.

## Decision

Use GoReleaser to build versioned archives for macOS and Linux on amd64 and arm64. Each archive contains the executable and the toolkit resources required by the CLI. Publish SHA-256 checksums with tagged GitHub releases.

Use a Homebrew Formula in this repository as a custom tap. `scripts/update-homebrew-formula.sh` generates platform URLs and SHA-256 values from the release manifest. After publishing assets for a tag, release automation opens a reviewable formula update PR against `main`; it does not merge the PR. Users tap this repository with its explicit Git URL, then install the prebuilt archive. The formula installs the executable under `bin` and toolkit data under `share/agentforge`.

Provide `scripts/install-release.sh` as the non-Homebrew bootstrap installer. It downloads a selected or latest stable release, verifies the archive against the release checksum manifest, rejects unsafe archive paths and mismatched versions, and installs versioned files under `~/.local/share/agentforge/versions/` with a managed launcher under `~/.local/bin/`. It refuses to replace an unmanaged launcher. It does not edit shell startup files.

Keep `scripts/bootstrap.sh` as the existing project-initialization command. When `AGENTFORGE_HOME` is unset, the CLI may discover toolkit resources next to the running executable or in the adjacent Homebrew `share/agentforge` directory. An explicit `AGENTFORGE_HOME` continues to take precedence.

## Alternatives considered

- Ship only a binary: rejected because core project initialization and skill synchronization depend on toolkit files.
- Compile source during Homebrew installation: rejected because the selected distribution should install a downloadable executable without a Go toolchain.
- Homebrew Cask: rejected for the initial CLI release because Casks are expected to use signed binaries; removing Gatekeeper quarantine would hide a security warning, and signing/notarization would add an unapproved paid dependency.
- Install a Python wrapper through `uv`: deferred because the application and runtime are Go, and a wrapper would add another maintained package without improving the native CLI.
- Automatically edit shell configuration: rejected because PATH setup is user-specific and should remain explicit.

## Consequences

- Homebrew and bootstrap installs use the same tagged, checksummed build artifacts.
- The latest-release bootstrap path follows the GitHub stable release redirect; explicit semantic versions support reproducible installs.
- SHA-256 checks detect corrupt or mismatched downloads but do not authenticate a compromised GitHub release account or repository.
- Formula changes are submitted as reviewable PRs after tagged releases; a maintainer must merge the formula update before Homebrew users receive the new version.
- The repository must allow GitHub Actions to create pull requests for the formula workflow; otherwise a maintainer must publish the generated formula PR manually.
- This change configures distribution only. It does not publish a release, push a tag, or merge formula updates.
