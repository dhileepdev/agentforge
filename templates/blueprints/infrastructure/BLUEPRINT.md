# infrastructure
Suggested stack: Terraform, Terragrunt, OPA
Example: Cloud tooling
Suggested layout: modules/, environments/, policies/, tests/
Acceptance gates: terraform fmt -check, validate, plan review, policy tests, drift and rollback.
These are design defaults, not installed dependencies. Confirm requirements and ADRs before scaffolding application code.
First milestone: validate a minimal end-to-end workflow and its failure cases.
