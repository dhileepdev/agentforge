# ADR-0018: Explicit provider plugin contract

Status: Accepted for AF-007

## Decision

Define an in-process `provider.Plugin` contract with a stable descriptor, an execution mode (`manual`, `cli`, `api`, or `local`), an approved request, a context, and an output writer. Register implementations explicitly in application code; do not scan the filesystem, execute discovered binaries, download plugins, or load Go plugins dynamically. The default registry contains the existing manual, Codex CLI, Claude CLI and Gemini CLI providers. API and local modes are extension points only; no API client or local model service is activated by this task.

Descriptors declare network use, potential metered charges, host-credential access, and worktree read/write. The descriptor is stored on the planned run, included in the canonical revision and approval policy, and checked against the live registered descriptor before approval and start. Provider implementations must honor the run context, stream output only through the provided writer, and return on cancellation. The orchestrator retains ownership of timeout, cancellation, log redaction and durability.

Explicit run approval authorizes the descriptor's declared effects. A provider marked `metered` additionally requires `--allow-metered`; the dashboard displays the provider effects and requests this separate confirmation. No paid API request is made by this change.

## Consequences and trust boundary

- Existing direct CLI and manual workflows remain available. Old planned runs can be approved under the current descriptor; old approved or verified runs lacking the versioned provider policy cannot start or merge and must be abandoned and replanned.
- Provider descriptors are policy metadata, not enforcement. Plugin implementations are trusted in-process code running with AgentForge's privileges; worktrees are not sandboxes.
- API credentials, network access, local model serving, plugin packaging and provider health checks remain future work. Adding an actual API provider requires an explicit cost path, secret handling, and endpoint allowlist review before implementation.
- Descriptor versions must be bumped when provider behavior or effect declarations change so pending approvals cannot silently carry over.

## Alternatives considered

- Continue the provider switch statement: smaller today, but gives no typed capability declaration or extension contract.
- Discover executables or plugins at runtime: rejected because local binaries and plugin paths are untrusted inputs and discovery would create an execution path outside explicit registration.
- Add live API clients now: deferred because no provider, credential lifecycle, endpoint policy or cost budget has been selected.
