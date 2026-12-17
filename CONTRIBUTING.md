# Contributing

## Before Editing

1. Read [`AGENTS.md`](AGENTS.md) and the affected package's docs.
2. Run focused standalone Go tests for the affected package.
3. Identify direct consumers of any changed public contract.
4. Preserve unrelated work and generated/corpus provenance.

## Changes

Keep commits focused and conventional. Update every affected changelog with
the behavior and migration impact. Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected stable decision entries, and complete the Specification Decisions
section of the pull request template. An unresolved interpretation or stale
source pin is release-blocking; peer behavior cannot silently select policy.
The [specification decision register](docs/specification-decisions.md) and
[conformance matrix](specification/README.md) are the review entry points.

When mutation is selected for a named material risk, it must finish with zero
surviving viable mutants.

Do not add package-local workflows, permanent replacements, machine-specific
paths, bypass flags, broad mutation exclusions, or aggregate quality metrics
that hide a failing package.

## Verification

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test -race`, the
glippy lint configured in `.glippy.toml`, govulncheck and gosec. Tool versions
are pinned in `tools/go.mod`, so the Go toolchain is the only prerequisite.
Run one step with `scripts/check.sh test` (or `vet`, `lint`, `vuln`, `gosec`).
`API_BASE=<commit> scripts/check.sh api` fails on incompatible API changes
since that commit; CI runs it against the pull request's base.

Use Go 1.27.4 for verification; the public module minimum remains Go 1.27.0.
OTLP protocol tests use local HTTP/gRPC servers, not a deployed Collector.
PostgreSQL driver integration tests skip unless `TELEMETRY_TEST_POSTGRES_DSN`
points to a disposable fixture; ordinary tests do not certify that live
database boundary.

CI also builds the examples and runs a short fuzz smoke for each native fuzz
target. For a changed hostile-input boundary, select one target for two
seconds:

```bash
GOWORK=off go test ./propagation -run '^$' -fuzz '^FuzzPropagationHeaders$' -fuzztime=2s -timeout=2m
```

`make race`, `make fuzz` and `make benchmark` remain explicit named-risk
commands; benchmark measurement retains its 100ms budget. Use
`./scripts/test-otel-version.sh v1.46.0` for the explicit minimum
OpenTelemetry profile check, and actual deployment/fixture tests when changing
external behavior. See [docs/testing.md](docs/testing.md) and
[docs/release.md](docs/release.md) for focused lifecycle checks and deliberate
release qualification.

glippy accepts the existing findings recorded in `.glippy-baseline.json`; new
findings fail. Fix a finding, or suppress it inline with
`//glippy:ignore <rule> <reason>`. Regenerate the baseline after fixing
findings with:

```bash
GOWORK=off go tool -modfile=tools/go.mod glippy lint --config=.glippy.toml --generate-baseline=.glippy-baseline.json ./...
```

Secret scanning runs gitleaks with `.gitleaks.toml`. Reviewed false positives
go in `.gitleaksignore` as exact finding fingerprints.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
