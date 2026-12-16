# ADR-0022: Portable design defaults for frontend work

- Status: Accepted
- Date: 2026-12-16

## Context

AgentForge bootstraps project skills for multiple coding assistants. A generic frontend role alone can leave new applications without a product-specific visual direction, design contract, or rendered review criteria. External design skills vary by source, license, permissions, dependencies, and availability, so they cannot be assumed in every initialized project.

## Decision

Ship a first-party `interface-design` skill with AgentForge and distribute it through the existing skill bootstrap. For user-visible interfaces, the agent planner selects that skill together with `frontend-engineer`. The design skill creates a reviewable `docs/DESIGN.md` contract before implementation; the frontend engineer implements against it and reports rendered review evidence at target viewport sizes. QA and accessibility roles are selected when the task warrants them.

External design skills may supplement this portable baseline only after source, license, scripts, dependencies, permissions, and security results are reviewed, the revision is pinned, the project owner approves local installation, and provenance is recorded. No external design skill is added as a dependency.

## Consequences

- New projects receive the design skill through the existing `scripts/bootstrap.sh` skill copy without new dependencies.
- Existing project templates gain a structured design contract and the web-app blueprint points to it.
- UI plans become more explicit about visual direction, responsive behavior, accessibility, and rendered review.
- Existing initialized projects receive new skill files only when bootstrap or an approved skill sync is run; existing user files remain preserved.
