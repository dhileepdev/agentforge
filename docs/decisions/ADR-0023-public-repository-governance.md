# ADR-0023: Protect the public repository from unreviewed changes

Status: Accepted

Date: 2026-12-17

## Context

AgentForge is a public repository. Public visibility should support discovery and downloads without granting the public permission to modify the canonical project. The repository had no branch rules, allowed any user to create issues and pull requests, and allowed fork workflows to run after the first contribution.

## Decision

Keep the repository public and grant write access only to the owner. Limit issue and pull-request creation to collaborators and disable individual commit comments. Require approval before any external contributor's fork workflow runs, and keep the Actions `GITHUB_TOKEN` default permission read-only.

An active GitHub branch ruleset covers the default branch and `development/*`. It requires pull requests and successful `test (ubuntu-latest)` and `test (macos-latest)` checks against an up-to-date target branch. It blocks force pushes and branch deletion. Its bypass list is empty.

## Consequences

Anyone can still read and fork the source. Only the owner can contribute directly or open a pull request against this repository unless collaborator access is deliberately granted. Canonical branch updates must pass both CI jobs through a pull request. New or renamed branches are not covered until they match the ruleset patterns.

GitHub settings are external state and are not enforced by this ADR or by repository files. Review collaborator access and ruleset coverage when the repository's ownership or branch strategy changes. Keep release-tag permissions and the release workflow's scoped write token under separate review.
