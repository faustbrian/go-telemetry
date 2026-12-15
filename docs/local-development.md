# Local development

[Documentation map](index.md) · [Repository README](../README.md)
[Next: FAQ](faq.md)

## No Collector

Disable export when telemetry is irrelevant to the task:

```go
config := telemetry.DefaultConfig("orders", "dev")
runtime, err := telemetry.Init(ctx, config)
```

The runtime still returns standard no-op providers and supports the same
shutdown path.

## Deterministic tests

Use `testtelemetry` for assertions without ports, timers, or network:

```go
harness := testtelemetry.New()
defer harness.Shutdown(context.Background())

_, span := harness.TracerProvider().Tracer("test").Start(ctx, "orders.list")
span.End()
spans := harness.Spans()
```

IDs repeat from a known sequence in every harness. `Metrics` performs a manual
collection, and `ResetSpans` isolates test phases.

## Local Collector

Save the configuration from [Collector deployment](collector.md), run the
Collector container with ports 4317 and 4318 exposed, and retain the default
`localhost:4317` gRPC endpoint. For HTTP:

```go
config.Traces.Exporter.Protocol = telemetry.ProtocolHTTPProtobuf
config.Traces.Exporter.Endpoint = "localhost:4318"
config.Traces.Exporter.URLPath = "/v1/traces"
config.Metrics.Exporter.Protocol = telemetry.ProtocolHTTPProtobuf
config.Metrics.Exporter.Endpoint = "localhost:4318"
config.Metrics.Exporter.URLPath = "/v1/metrics"
config.Traces.Enabled = true
config.Metrics.Enabled = true
config.Traces.Exporter.TLS.Insecure = true
config.Metrics.Exporter.TLS.Insecure = true
```

`telemetry.ApplyEnvironment(&config, os.Getenv)`, which the runnable examples
call, reads the standard OpenTelemetry variables into `Config`. Unlike the
explicit Go `ExporterConfig.Endpoint` field, the standard environment endpoint
includes its scheme:

```text
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
OTEL_EXPORTER_OTLP_PROTOCOL=grpc
```

For `http/protobuf`, a path in the generic endpoint is treated as a prefix for
`/v1/traces` and `/v1/metrics`, while `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` and
`OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` are used as given. `http` selects
plaintext and `https` TLS. `OTEL_EXPORTER_OTLP_HEADERS`,
`OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SERVICE_NAME` and `OTEL_SDK_DISABLED` are
read as well. Setting only `OTEL_EXPORTER_OTLP_PROTOCOL` selects that
protocol's default endpoint, `http://localhost:4318` for `http/protobuf`.
Malformed URLs, credentials, queries, fragments, unsupported
protocols, paths on gRPC endpoints and malformed key=value lists are rejected
instead of silently changing their meaning, and the configuration is left
unchanged.

Use the debug exporter only with non-sensitive development traffic. The same
privacy rules apply locally because copied fixtures and URLs often contain real
identifiers.
