# web-app
Suggested stack: Next.js, TypeScript, PostgreSQL
Example: SocialHub
Suggested layout: src/app/, src/modules/, tests/
Acceptance gates: Auth, tenant isolation, migrations, browser tests, npm test after configuring scripts.
For user-facing screens, use the checked-in `interface-design` skill to produce an approved `docs/DESIGN.md` contract before implementation. Pair it with the `frontend-engineer` skill and review real rendered screens at narrow and wide target sizes; do not treat this suggested stack as a visual design system.
These are design defaults, not installed dependencies. Confirm requirements and ADRs before scaffolding application code.
First milestone: validate a minimal end-to-end workflow and its failure cases.
