# ADR-0020: Requirements-driven agent and skill planning

## Status
Accepted

## Context

New projects need prompts and role assignments that match their idea and constraints without loading every skill into each prompt. The current AgentForge setup copies its checked-in role skills to supported assistants, but does not explain how to choose a small relevant set, create focused prompts, or review external skills. Product quality also needs explicit copy and UI review criteria.

## Decision

Distribute a first-party `agent-planner` skill and prompt with every initialized project. The skill reads the project's idea and relevant requirements, inventories available skill metadata, selects the minimum relevant roles, and creates a reviewable `docs/AGENT_PLAN.md` plus compact prompt packets under `.agentforge/prompts/generated/`. It does not spawn agents or contact model providers itself.

AgentForge continues to distribute checked-in skills using its existing file-based bootstrap and sync workflow. The skill is installed for Codex, Claude, Cursor, Gemini, and OpenCode. Validation requires the planner skill in each supported assistant path. Run fingerprints include the idea, PRD, agent plan, generated prompt files, and installed skills so approvals cannot outlive changes to these instructions.

Third-party skills are optional. Discovery may identify candidates, but installation and execution require owner approval after review of source, revision, license, scripts, dependencies, permissions, and security results. External skills stay project-local and their provenance is recorded.

## Alternatives considered

- Automatically download and install recommended skills: rejected because skill packages can execute code or add untrusted instructions, and requirements do not justify silent supply-chain changes.
- Load every role and skill into each prompt: rejected because it wastes context and makes unrelated instructions compete with the task.
- Add a remote model-backed planner command: rejected for this iteration because it adds provider/cost/network behavior; the existing assistant can execute the checked-in planner skill under current approval gates.
- Spawn role agents automatically: rejected because current AgentForge provider contracts supervise one provider execution and do not implement multi-agent orchestration.

## Consequences

- Initialized projects have a repeatable workflow from `docs/IDEA.md` to approved role prompts.
- Prompt generation is local, reviewable, and uses existing assistant subscriptions; AgentForge itself makes no model call.
- Prompts stay focused by referencing project files and limiting routine packets to 350 words, with acceptance detail taking precedence when necessary.
- External skill acquisition remains explicit and reviewable; AgentForge does not guarantee skill safety or model compliance.
- Changes to idea, plan, prompt, or skill files invalidate run approval fingerprints.
