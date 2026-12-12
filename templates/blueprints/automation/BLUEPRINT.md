# automation
Suggested stack: Python or n8n
Example: Achievement registry
Suggested layout: workflows/, src/, tests/
Acceptance gates: Idempotency, retries, dead letters, credential isolation, replay tests.
These are design defaults, not installed dependencies. Confirm requirements and ADRs before scaffolding application code.
First milestone: validate a minimal end-to-end workflow and its failure cases.
