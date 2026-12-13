# ADR-0016: Patched Go toolchain and vulnerability gate

Status: accepted for development/v0.5.1

The current module floor remains Go 1.22 for source compatibility, while `toolchain go1.27.5` selects the fixed standard library for module builds. CI installs Go 1.27.5 on both supported operating systems. Add a pinned govulncheck tool to CI and scan reachable code on every workflow run; use the live vulnerability database so newly disclosed reachable issues fail the gate.

Session 007 confirmed govulncheck advisories GO-2026-7052, GO-2026-7038 and GO-2026-7037 against Go 1.27.4. All are fixed in Go 1.27.5, and a repeat scan against 1.27.5 reported no vulnerabilities. The application has no third-party runtime modules.

The toolchain directive preserves the Go language/API floor while preventing normal Go toolchain selection from building this module with the affected local patch. CI pins the same fixed toolchain. Users who force `GOTOOLCHAIN=local` must use Go 1.27.5 or newer. Re-evaluate the pin as security patches are released.

Alternatives considered: retain Go 1.22.x CI (leaves CI/runtime selection divergent from the audited patched build); ignore standard-library findings because the dashboard is loopback-only (does not cover local authenticated inputs or future changes); require the latest Go toolchain (less reproducible than a patched floor). A fixed patch floor plus continuous vulnerability scan is the smallest safe change.
