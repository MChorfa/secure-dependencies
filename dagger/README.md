# dep-analysis Dagger module

Go module companion for the `secure-dependencies` AI skill. Runs each package
analysis in a fresh isolated Python container, providing:

- Isolation: no cross-contamination between packages
- Caching: Dagger layer cache reuses the base image across runs
- Retry: hardened Python scripts handle network transients inside the container
- Atomic state: session JSON is written atomically; container crash cannot corrupt it

## Setup

```bash
cd dagger
dagger develop          # generates internal/ SDK bindings + updates go.mod
```

Requires Dagger v0.20.8+ and Go 1.22+.

## Usage

### Full pipeline (automated)

```bash
dagger call check \
  --project-dir ../path/to/your/project \
  --mode CURRENT \
  --output ./analysis-output
```

### Step-by-step (interactive)

```bash
# 1. Seed the BFS queue
dagger call init \
  --project-dir . \
  --mode UPDATE \
  --output session.json

# 2. Analyze next package (repeat until done=true)
dagger call review \
  --project-dir . \
  --session session.json \
  --output review-result/

# 3. Generate final report
dagger call report \
  --session session.json \
  --output report.md
```

## Architecture

Each `Review()` call:

1. Creates a fresh `python:3.12-slim` container
2. Mounts the project directory (read-only) at `/project`
3. Mounts `references/scripts/` (read-only) at `/scripts`
4. Runs `dep_review.py` for the next queued package
5. Returns `signals.txt` for AI review and an updated `session.json`
6. Destroys the container (isolation guaranteed)

Network calls happen inside the container. The hardened retry logic in
`analysis_shared.py` handles transient failures (3 attempts with exponential
backoff; 429 with `Retry-After` header; 5xx retried; 4xx not retried).

## Conformance

This module is registered as a CKODEX CapabilitySpec at:
- Spec: `skills/specs/dep-analysis.yaml`
- Lock: `skills/locks/dep-analysis.json` (unsigned stub; sign via cosign before production)

Guards enforced: `no-execute-untrusted`, `adversarial-content-gate`,
`hash-verify-before-install`, `sub-agent-isolation`, `critical-abort`,
`no-raw-reads`, `token-validation`, `user-confirmation`.
