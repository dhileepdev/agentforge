# cli-tool
Suggested stack: Go, Cobra, GoReleaser
Example: ShipGuard / DevFlow
Suggested layout: cmd/, internal/, policies/, tests/
Acceptance gates: CLI exit codes, deterministic rules, fixtures, go test ./..., go vet ./....
These are design defaults, not installed dependencies. Confirm requirements and ADRs before scaffolding application code.
First milestone: validate a minimal end-to-end workflow and its failure cases.
