# Changelog

All user-visible changes to this project are documented here. The format is
based on Keep a Changelog, and releases follow Semantic Versioning.

## [Unreleased]

### Changed

- Run CI with this repository's own `scripts/check.sh` and standard tools
  pinned in `tools/go.mod`: `go vet`, race-enabled tests, glippy, govulncheck,
  gosec, gitleaks and apidiff. The repository no longer depends on
  go-library-tools; `.golib.yaml`, `modules.json`, `packages.json`, the golib
  Makefile targets, the cspell setup, the API text baseline and the
  `.verification` evidence are removed.

## [4.4.0] - 2026-12-15

### Security

- Require `golang.org/x/net` v0.64.0 to address GO-2026-7051, which affects
  v0.63.0.

### Added

- Add `ApplyEnvironment`, which reads `OTEL_SDK_DISABLED`,
  `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES` and the generic and
  per-signal `OTEL_EXPORTER_OTLP_ENDPOINT`, `_PROTOCOL` and `_HEADERS`
  variables into `Config` through an injected `getenv`, and
  `ErrInvalidEnvironment` for its failures. Header names and values are
  validated after percent-decoding, and a protocol variable without an
  endpoint selects the specification default endpoint. It replaces the
  examples' internal `exampleconfig` helper; `Init` still reads no
  environment.

### Changed

- List the `Other` operation and outcome explicitly in the cache
  instrumentation normalizers for the Golib lint floor. Recorded attributes
  are unchanged.

## [4.3.1] - 2026-11-15

### Security

- Build with Go 1.27.4 to address GO-2026-6859 in `net/http`.
  Consumers should use Go 1.27.4 or newer.

## [4.3.0] - 2026-10-29

### Changed

- `Init` replaces the process-wide OpenTelemetry error handler and internal
  logger with content-free ones before building exporters, whether or not
  `RegisterGlobal` is set. The SDK defaults wrote export failures and parsed
  environment values to stderr, including collector URLs, resolved addresses,
  header values and collector response bodies. An application that installed
  its own handler or logger before `Init` must install it again afterwards.
- OTLP exporters no longer honor `OTEL_EXPORTER_OTLP_*` environment
  variables. The endpoint, signal path, TLS mode and material, headers,
  timeout, compression and metric temporality and aggregation all come from
  `Config`. Migration: move any collector settings supplied through those
  variables, such as `OTEL_EXPORTER_OTLP_HEADERS` for collector
  authentication, into `ExporterConfig`.
- An `Endpoint` or `URLPath` that does not form an exact URL now fails
  exporter construction instead of silently falling back to an environment
  or default endpoint. A `URLPath` without a leading slash still works.

## [4.2.0] - 2026-10-29

### Added

- Add `trace.Config.ParentDropOnly` and `SamplerConfig.ParentDropOnly` for
  untrusted callers: an unsampled remote parent drops the trace, a sampled
  remote parent is sampled again by an independent random draw at the local
  ratio (not by its caller-chosen trace ID), and local parents keep their
  decision. It excludes `ParentBased`.
- Add `otlp.Config.HTTPClient` and `ExporterConfig.HTTPClient` so an HTTP/protobuf
  exporter uses a caller-owned client for proxy, dialing, redirect and TLS
  policy instead of the SDK client, which reads proxies from the environment.
  The client's own timeout must be positive and bounds export attempts. It is
  rejected for gRPC and with TLS settings other than `Insecure`.

## [4.1.0] - 2026-10-28

### Added

- Add `Runtime.ShutdownAttempt` to distinguish rejected calls from an admitted
  shared shutdown without inferring ownership from context errors.
- Add opt-in `adapters/service.Options.RetainRejectedShutdown` so a pre-canceled
  or expired stop retains the runtime for an explicit bounded retry. Existing
  one-shot adapter behavior and runtime deadlines remain unchanged; an admitted
  partial shutdown is still terminal and is not retried.

## [4.0.0] - 2026-10-22

### Changed

- Move the module to `github.com/faustbrian/go-telemetry/v4` and bind the
  Service adapter's `Component()` to `github.com/faustbrian/go-service/v3`.
- Instrumentation scopes follow the module path:
  `github.com/faustbrian/go-telemetry/v4/instrumentation/...`. Metric names,
  units and categorical labels are unchanged.

### Security

- Record the repository's Go 1.27.3 toolchain, which fixes GO-2026-6809 in
  `crypto/x509`, as the security-qualified build. Consumers should build with
  Go 1.27.3 or newer.

## [3.0.0] - 2026-10-15

### Changed

- Use the `/v3` module path and make canonical Service, cache, PostgreSQL,
  queue and runtime packages own their implementations, types and sentinels.
- Emit canonical major-qualified instrumentation scopes; migrate operational
  selectors with consuming applications. Metric names, units and safe labels
  remain unchanged.
- Bind the Service adapter's sole `Component()` directly to Service v2.
- Qualify the uniform OpenTelemetry 1.46 profile; Correlation requires API
  1.46, so the former uniform 1.45 minimum is no longer advertised.

### Removed

- Remove `telemetryservice`, go-prefixed instrumentation owners, both HTTP
  client forwarding facades, `ComponentV2()` and cache `Start`.
- Remove Service v1 and legacy identity-preservation tests. Use canonical
  imports, `Begin`, and `nethttp.NewTransport` without compatibility shims.

## [2.1.0] - 2026-10-15

### Added

- Add `ComponentV2` to the service adapter for native Service v2 composition,
  retaining the Service v1 binding and one shared runtime lifecycle, failure
  policy and shutdown result.

### Changed

- Clarify best-effort export, borrowed provider/transport ownership, configuration
  aliasing, per-stream rather than whole-process limits, and wrapper privacy
  boundaries. Document shutdown joiners and the service adapter's one-shot stop,
  pgx callback pairing, actual HTTP/SQLSTATE validation and propagation clearing.
  Align current specification prose with those contracts and selected dependency
  versions without changing runtime behavior or historical authority pins.

## [2.0.3] - 2026-10-12

### Fixed

- Reserve shutdown time for every provider operation so a slow metric flush
  cannot skip trace cleanup. Partial-initialization cleanup uses the same
  bounded allocation; repeated calls still return the original joined result.

## [2.0.2] - 2026-10-11

### Security

- Select Go 1.27.2 for builds and x/net 0.60.0 for patched standard-library
  and HTTP/2 dependencies. The Go 1.27 language floor and public v2 API
  remain unchanged; consumers must use a patched compiler as well as the
  updated dependency graph.

### Changed

- Adopt go-service 1.1.3 and its selected correlation 1.1.1, Identifier v2
  2.0.0, and UUID 5.4.0 dependencies. Preserve the service component API,
  telemetry lifecycle, and legacy/successor adapter identities; the upstream
  Identifier module-path change does not change this module’s public v2 API.

- Adopt pgx/v5 5.11.0 while preserving PostgreSQL tracer APIs, instrumentation
  identity, and privacy policy. Driver failures while deallocating cached
  prepared statements now complete their query spans and error observations;
  pgx 5.10.0 omitted that end callback.

- Complete the staged metric adoption with the gRPC OTLP metric exporter at
  1.47.0, matching the selected API/SDK and HTTP metric exporter. Exponential
  histogram exports now preserve nonzero zero-bucket thresholds through the
  upstream serialization fix; OTLP trace exporters remain at 1.45.0.

- Adopt OpenTelemetry API/SDK and the HTTP metric exporter at 1.47.0 while
  retaining the gRPC metric exporter at 1.46.0 and trace exporters at 1.45.0.
  Keep resource identity tied to the selected SDK and preserve owned telemetry
  names, privacy policy, transport configuration, and provider lifecycle.
- Preserve exact large integer counter values through the selected SDK's
  aggregation fix. SDK 1.45 and 1.46 can round values above the exact float64
  integer range before exporter serialization; SDK 1.47 fixes this upstream
  defect. Applications requiring lossless large counters must use SDK 1.47.
- The selected SDK limits nested span, event, link, and instrumentation-scope
  attributes to depth 64. The HTTP metric exporter retains its existing 4 MiB
  decompressed Collector response limit. Ordinary shallow attributes and normal
  Collector success responses remain supported.
- The upstream experimental `OTEL_GO_X_METRIC_EXPORT_BATCH_SIZE` setting no
  longer controls metric batches. This runtime does not expose its replacement
  reader batch-size option; applications relying on that setting must reassess
  export sizing. These selected-dependency defaults do not narrow the documented
  minimum OpenTelemetry version.

## [2.0.1] - 2026-10-01

### Changed

- Complete the staged metric update by adopting the HTTP OTLP metric
  exporter at 1.46.0. Both metric exporters now use 1.46.0; OTLP trace
  exporters remain at 1.45.0.

- Follow the API-only update by adopting OpenTelemetry SDK and the gRPC
  metric exporter at 1.46.0. HTTP metric and OTLP trace exporters remain at
  1.45.0, and resource metadata continues to identify the selected SDK.
- Upgrade httpsnoop to 1.1.0 and protobuf to 1.36.12, with updated gRPC
  gateway and generated protocol dependencies for OTLP transport.

- Upgrade the OpenTelemetry API to 1.46.0 while retaining SDK and OTLP
  exporters at 1.45.0; report the selected SDK version in resource metadata
  even when the API version differs.

- Keep reusable CI and its checked-out tooling on the same v1.8.5 source
  while retaining the checksum-verified v1.7.2 CLI bootstrap.

## [2.0.0] - 2026-09-28

### Changed

- Validate resources and exporter-header budgets at every public construction
  boundary, redact rejected configuration and file diagnostics, and bound trace
  queues, metric cardinality, and trusted baggage configuration.
- Require an explicit context-aware TLS material reader for configured paths,
  with a 1 MiB per-result budget and custom-CA-only trust instead of implicitly
  augmenting system roots.
- Upgrade the OpenTelemetry API, SDK, and OTLP exporters together to 1.45.0,
  fixing conditional endpoint disclosure in verbose internal SDK diagnostics.
- Update gRPC-Go to 1.83.2 so downstream builds include the upstream fix for
  xDS-server denial of service from missing authority headers.
- Pin the v1.7.2 shared release contract so the selected release checks honor
  risk-based coverage while retaining tests, race, fuzz, API, lint, and security
  gates.

- Move the module and all package imports to
  `github.com/faustbrian/go-telemetry/v2`. Consumers must remain on released
  version 1.2.0 until the `v2.0.0` tag resolves publicly; direct-consumer
  migrations follow publication.
- Make telemetry signals, global OpenTelemetry registration, and plaintext
  OTLP transport explicit opt-ins; bound aggregate resource, exporter-header,
  metric-view, attribute, and histogram configuration.
- Require request-specific authentication proof before HTTP handlers accept
  trusted inbound baggage. Proof panics now return a redacted HTTP 500 before
  business handling. A pre-canceled call can retry before shutdown starts;
  concurrent calls share the terminal result once it does, without retrying
  partially completed provider shutdown.
- Select hostile configuration and propagation fuzz targets in the repository
  fuzz gate and document the versioned threat model and residual risks.

## [1.2.0] - 2026-09-09

### Added

- Add target-oriented cache, HTTP client, PostgreSQL, queue, runtime, and
  service adapter packages, preserving all released types and behavior.
- Add `instrumentation/cache.Instrumenter.Begin` as the direct cache
  observation entry point.

### Changed

- Keep released instrumentation and service paths as compatibility paths for
  the target-oriented packages, preserving named-type, reflection, sentinel,
  and instrumentation identity; cache `Start` now delegates to `Begin`.
- Select mutation, fuzz, and benchmark campaigns only when a change has a
  corresponding material risk instead of requiring them for every PR.
- Document the runtime option contract: options apply left to right, literal
  nil options are ignored, and the last trace or metric exporter wins.

- Adopt the checksum-verified `go-library-tools` v1.4.0 CLI and immutable W14
  workflow, require online specification authority validation in local CI, and
  retain schema-v2 metadata, cohesion enforcement, package-owned source,
  decisions, and evidence.
- Reconcile the `go-cli`, `go-correlation`, `go-identifier`, and `go-service`
  v1.0.0 checksums with the public Go checksum database so clean dependency
  resolution and verification remain available.

### Documentation

- Link the public module to the immutable v1.4.0 Golib ecosystem index and
  Observability family guidance.

## [1.1.1] - 2026-09-03

### Changed

- Require gRPC v1.83.1 or later so fragmented HTTP/2 DATA frames cannot
  exhaust server heap through unbounded receive-buffer bookkeeping.
- Normalize the missing Go runtime meter-provider validation error to begin
  with lowercase text.

- Publish complete schema-v2 cohesion metadata and versioned Golib ecosystem
  navigation for the telemetry runtime, instrumentation adapters, lifecycle
  adapter, and supporting packages.
- Adopt the checksum-verified `go-library-tools` v1.3.0 CLI, add the local
  `make cohesion` gate to the complete repository contract, and pin reusable
  CI cohesion enforcement to its immutable revision.

- Establish an auditable [specification decision
  register](docs/specification-decisions.md) for OTLP, W3C Trace Context,
  defensive baggage, and OpenTelemetry semantic-convention profiles with
  pinned sources, maintained peer evidence, change monitoring, and CI
  enforcement:
  `TELEMETRY-DEC-001 sha256:527d76eaf1a10a709ea47f001363c1694340bf45396cc16985b2e7b52dd8a587`,
  `TELEMETRY-DEC-002 sha256:10bf687e9f5306fd7f76ad20dc2f81171a8ebaf486b43e52bdc628d1e72b8bed`,
  `TELEMETRY-DEC-003 sha256:cb639d30e8f960f72d78bd8690430d7325e33c706197cbf02a3992b109e72e29`,
  `TELEMETRY-DEC-004 sha256:f8f94fae9bf0f73cffa4e6852727b245262206c298b8b031aa0cedf2482c12b1`,
  `TELEMETRY-DEC-005 sha256:689aa1b13177ce2d06a7aa2b7279495bd1141337f8b224dc464fb09b59c2ddf9`,
  `TELEMETRY-DEC-006 sha256:a0c2ea2a37a914ba1d6ec9e6c39976f59965bbc012c2c9d3cdfb554ac919c0c0`,
  and
  `TELEMETRY-DEC-007 sha256:e46f296581c864efa8dffa9c07d16716d117a7b97d15d720da9330b3621098f1`.

- Replace the copied repository verification implementation with the
  checksum-verified `go-library-tools` v1.2.0 specification-governance
  contract.

## [1.1.0] - 2026-08-28

### Added

- Export Go heap usage, cumulative allocation volume, goroutine count, GC
  cycles, and cumulative GC pause time through an explicitly owned runtime
  registration.

- Record PostgreSQL pool acquisition duration, waiting acquisitions, outcomes,
  and acquired/idle/total/max connection snapshots alongside query metrics.

- Record active HTTP server requests and request and response body sizes so
  services can observe saturation and payload pressure without retaining
  payload content.

### Changed

- Align isolated dependency checks with standalone package module paths.

### Documentation

- Remove completed implementation plans and the archived monorepo portal.

## [1.0.0] - 2026-08-25

### Fixed

- Bind the reviewed zero-mutant Go HTTP client instrumentation facade to its
  exact standalone source identity.

### Changed

- Exclude intentional nested modules from root local-proxy archives so local,
  bootstrap, CI, and public module checksums describe the same source
  boundary.

- Track the pinned documentation-tool lockfile so clean CI checkouts install
  the exact validated cspell dependency.

- Reconcile standalone dependency checksums against deterministic current
  module archives so CI, local verification, and release consumers resolve
  identical content.

- Harden standalone documentation validation with deterministic spelling and
  link checks, package-specific documentation gates, and repository-local
  contributor guidance.

### Documentation

- Replace obsolete repository links and workflow claims with standalone
  package targets and current release guidance.

- Add package discovery documentation.

### Changed

- Publish the module from its standalone `github.com/faustbrian/go-telemetry` identity while preserving its documented API and behavior.
- Replace obsolete owned-module pseudo-version pins with the monorepo's local
  `v0.0.0` source-proxy coordinates; release tooling continues to emit exact
  `v1.0.0` dependency versions.
- Remove unused CLI-related indirect dependencies from canonical module
  metadata.
- Pin owned sibling modules to exact resolvable main pseudo-versions so
  standalone and clean external consumers use immutable dependency content.

### Added

- A `telemetryservice` lifecycle adapter for explicit required or best-effort
  runtime initialization, caller-selected global provider registration, and
  bounded single flush and shutdown.
- Explicit trace and metric runtime lifecycle with standard OpenTelemetry APIs.
- OTLP/gRPC and OTLP/HTTP exporters with endpoints, TLS, mTLS, headers, gzip,
  retry, timeout, batching, and bounded queues.
- Owned service resources, parent-based sampling, metric views, histogram
  boundaries, hard cardinality limits, and trusted propagation policies.
- Idempotent bounded shutdown with global restoration and cross-SDK exporter
  failure aggregation.
- Private-by-default adapters for `net/http`, `http-client`, pgx/
  `postgres`, `cache`, and `queue`.
- Explicit per-handler trusted inbound baggage extraction with safe fallback to
  the standard propagator contract.
- Deterministic in-memory test providers.
- In-process OTLP HTTP and gRPC Collector interoperability and failure tests.
- Race matrices, fuzz targets, allocation benchmarks, exact coverage
  enforcement, vulnerability scanning, compatibility matrices, and release CI.
- Runnable service and worker examples plus complete adoption and operations
  documentation.

### Fixed

- Normalize standard OTLP endpoint URLs in the runnable service and worker
  examples so explicit exporter configuration does not emit misleading SDK
  parse errors or mis-handle transport security and HTTP path prefixes.
- Resolve the unreleased service platform and its sibling modules from their
  main-branch pseudo-versions so clean consumers can install telemetry.
- Select each independently versioned OpenTelemetry module explicitly in the
  compatibility matrix instead of resolving nested modules as root packages.
- Run compatibility dependency updates against writable isolated module files
  without leaking module-only flags into child OpenTelemetry tooling.
- Use deterministic execution counts for default fuzz smoke campaigns to avoid
  treating the Go harness deadline as an application failure.
- Contradictory plaintext and TLS settings now fail closed instead of silently
  ignoring Collector identity or client credentials.
- Failed initialization cleanup now uses a fresh bounded deadline and never
  holds global runtime ownership while an exporter shuts down.
- Non-finite sampling ratios and malformed or oversized service identity now
  fail validation before provider construction.
- PostgreSQL hooks end only their owned query span, and panicking HTTP handlers
  retain accurate duration metrics.

### Security

- Upgrade gRPC to 1.82.1 to remove the reachable `GO-2026-6061` xDS RBAC and
  HTTP/2 transport vulnerability from OTLP/gRPC consumers.
- Untrusted baggage is rejected by default and trusted baggage is allow-listed,
  item-bounded, and byte-bounded.
- Default instrumentation excludes payloads, secrets, raw identifiers, SQL,
  cache keys, queue messages, and error text.
- Standalone module resolution now selects patched `x/net` and `x/text`
  releases instead of relying on higher versions supplied by the repository
  workspace.

[Unreleased]: https://github.com/faustbrian/go-telemetry/compare/v4.4.0...HEAD
[4.4.0]: https://github.com/faustbrian/go-telemetry/compare/v4.3.1...v4.4.0
[4.3.1]: https://github.com/faustbrian/go-telemetry/compare/v4.3.0...v4.3.1
[4.3.0]: https://github.com/faustbrian/go-telemetry/compare/v4.2.0...v4.3.0
[4.2.0]: https://github.com/faustbrian/go-telemetry/compare/v4.1.0...v4.2.0
[4.1.0]: https://github.com/faustbrian/go-telemetry/compare/v4.0.0...v4.1.0
[4.0.0]: https://github.com/faustbrian/go-telemetry/compare/v3.0.0...v4.0.0
[3.0.0]: https://github.com/faustbrian/go-telemetry/compare/v2.1.0...v3.0.0
[2.1.0]: https://github.com/faustbrian/go-telemetry/compare/v2.0.3...v2.1.0
[2.0.3]: https://github.com/faustbrian/go-telemetry/compare/v2.0.2...v2.0.3
[2.0.2]: https://github.com/faustbrian/go-telemetry/compare/v2.0.1...v2.0.2
[2.0.1]: https://github.com/faustbrian/go-telemetry/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/faustbrian/go-telemetry/compare/v1.2.0...v2.0.0
[1.2.0]: https://github.com/faustbrian/go-telemetry/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/faustbrian/go-telemetry/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/faustbrian/go-telemetry/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/faustbrian/go-telemetry/releases/tag/v1.0.0
