# Security policy

## Reporting

Do not open public issues for suspected vulnerabilities or telemetry data
leaks. Use GitHub private vulnerability reporting for this repository. Include
the affected version, configuration, reproduction, expected trust boundary,
and whether secrets or untrusted identifiers were exported.

Maintainers assess severity, coordinate a fix and publish a GitHub security
advisory for confirmed vulnerabilities. Targets begin when sufficient private
evidence exists to reproduce or confidently bound the report. Maintainers
communicate evidence gaps and target changes; private reporter data and
credentials do not enter public artifacts.

## Supported versions

Security fixes target the latest published major; earlier major lines receive
no further fixes. Follow the [current migration guide](docs/compatibility.md#version-4-migration)
when adopting version 4, including canonical package imports, Service binding
and instrumentation-scope selectors. Publication does not migrate consumers or
establish that their deployed dependency graph has been rebuilt.

See the [published security disposition](docs/security/release-disposition.md)
for inspected source versions, corrected boundaries and upgrade guidance.

## Security model

`telemetry` treats inbound headers, HTTP metadata, SQL, cache keys, queue
messages, error strings, and payloads as untrusted. Default instrumentation
does not export them. Baggage is disabled until a trusted allow-list and bounds
are configured. Export credentials remain caller-owned configuration.

The project assumes no production access and contains no remote management,
dynamic code loading, cgo, `unsafe`, or `go:linkname` paths.
