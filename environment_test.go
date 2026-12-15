package telemetry_test

import (
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	telemetry "github.com/faustbrian/go-telemetry/v4"
)

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func applyEnvironment(t *testing.T, values map[string]string) telemetry.Config {
	t.Helper()
	config := telemetry.DefaultConfig("example", "1.0.0")
	if err := telemetry.ApplyEnvironment(&config, environment(values)); err != nil {
		t.Fatalf("ApplyEnvironment() error = %v", err)
	}
	return config
}

func TestApplyEnvironmentRejectsNilInputs(t *testing.T) {
	t.Parallel()

	if err := telemetry.ApplyEnvironment(nil, environment(nil)); !errors.Is(err, telemetry.ErrInvalidEnvironment) {
		t.Fatalf("nil config error = %v", err)
	}
	config := telemetry.DefaultConfig("example", "1.0.0")
	if err := telemetry.ApplyEnvironment(&config, nil); !errors.Is(err, telemetry.ErrInvalidEnvironment) {
		t.Fatalf("nil getenv error = %v", err)
	}
}

func TestApplyEnvironmentWithoutVariablesKeepsConfig(t *testing.T) {
	t.Parallel()

	want := telemetry.DefaultConfig("example", "1.0.0")
	got := applyEnvironment(t, map[string]string{"OTEL_EXPORTER_OTLP_HEADERS": " ", "OTEL_SDK_DISABLED": ""})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("config changed without variables:\n got %#v\nwant %#v", got, want)
	}
}

func TestApplyEnvironmentSDKDisabled(t *testing.T) {
	t.Parallel()

	for value, disabled := range map[string]bool{
		"true": true, "TRUE": true, " True ": true,
		"false": false, "1": false, "yes": false,
	} {
		config := telemetry.DefaultConfig("example", "1.0.0")
		config.Traces.Enabled = true
		config.Metrics.Enabled = true
		if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{"OTEL_SDK_DISABLED": value})); err != nil {
			t.Fatalf("%q: error = %v", value, err)
		}
		if config.Traces.Enabled == disabled || config.Metrics.Enabled == disabled {
			t.Fatalf("OTEL_SDK_DISABLED=%q: traces=%t metrics=%t, want enabled=%t", value, config.Traces.Enabled, config.Metrics.Enabled, !disabled)
		}
	}

	config := applyEnvironment(t, map[string]string{"OTEL_SDK_DISABLED": "false"})
	if config.Traces.Enabled || config.Metrics.Enabled {
		t.Fatal("OTEL_SDK_DISABLED=false enabled a signal")
	}
}

func TestApplyEnvironmentServiceAndResource(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_RESOURCE_ATTRIBUTES": "service.name=from-attributes, service.version=2.0.0,service.namespace=shop," +
			"service.instance.id=pod-1,deployment.environment.name=staging,team=core%20payments,,region=eu%2C%20west",
	})
	if config.Service != (telemetry.ServiceConfig{Name: "from-attributes", Version: "2.0.0", Namespace: "shop", Instance: "pod-1"}) ||
		config.Environment != "staging" {
		t.Fatalf("service = %#v, environment = %q", config.Service, config.Environment)
	}
	if want := map[string]string{"team": "core payments", "region": "eu, west"}; !maps.Equal(config.Resource, want) {
		t.Fatalf("resource = %v, want %v", config.Resource, want)
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	config = applyEnvironment(t, map[string]string{
		"OTEL_SERVICE_NAME":        "checkout",
		"OTEL_RESOURCE_ATTRIBUTES": "service.name=from-attributes",
	})
	if config.Service.Name != "checkout" {
		t.Fatalf("service name = %q, want OTEL_SERVICE_NAME to win", config.Service.Name)
	}
}

func TestApplyEnvironmentKeepsExistingResourceKeys(t *testing.T) {
	t.Parallel()

	config := telemetry.DefaultConfig("example", "1.0.0")
	config.Resource["team"] = "core"
	config.Resource["owner"] = "platform"
	if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "team=payments"})); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"team": "payments", "owner": "platform"}; !maps.Equal(config.Resource, want) {
		t.Fatalf("resource = %v, want %v", config.Resource, want)
	}

	config = telemetry.Config{Service: telemetry.ServiceConfig{Name: "example"}}
	if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "team=payments"})); err != nil {
		t.Fatal(err)
	}
	if config.Resource["team"] != "payments" {
		t.Fatalf("nil Resource map was not created: %v", config.Resource)
	}
}

func TestApplyEnvironmentGRPCEndpoint(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector.example:4317/",
		"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc",
	})
	for name, exporter := range map[string]telemetry.ExporterConfig{"traces": config.Traces.Exporter, "metrics": config.Metrics.Exporter} {
		if exporter.Protocol != telemetry.ProtocolGRPC || exporter.Endpoint != "collector.example:4317" ||
			exporter.URLPath != "" || !exporter.TLS.Insecure {
			t.Fatalf("%s exporter = %#v", name, exporter)
		}
	}
}

func TestApplyEnvironmentHTTPProtobufEndpointPrefix(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.example:4318/tenant/",
		"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
	})
	if exporter := config.Traces.Exporter; exporter.Protocol != telemetry.ProtocolHTTPProtobuf ||
		exporter.Endpoint != "collector.example:4318" || exporter.URLPath != "/tenant/v1/traces" || exporter.TLS.Insecure {
		t.Fatalf("traces exporter = %#v", exporter)
	}
	if exporter := config.Metrics.Exporter; exporter.URLPath != "/tenant/v1/metrics" || exporter.TLS.Insecure {
		t.Fatalf("metrics exporter = %#v", exporter)
	}
}

func TestApplyEnvironmentSignalSpecificSettingsWin(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://collector.example:4317",
		"OTEL_EXPORTER_OTLP_PROTOCOL":         "grpc",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":  "https://traces.example:4318/custom/traces",
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL":  "http/protobuf",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "https://metrics.example:4318",
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": "http/protobuf",
	})
	if exporter := config.Traces.Exporter; exporter.Protocol != telemetry.ProtocolHTTPProtobuf ||
		exporter.Endpoint != "traces.example:4318" || exporter.URLPath != "/custom/traces" || exporter.TLS.Insecure {
		t.Fatalf("traces exporter = %#v", exporter)
	}
	if exporter := config.Metrics.Exporter; exporter.Protocol != telemetry.ProtocolHTTPProtobuf ||
		exporter.Endpoint != "metrics.example:4318" || exporter.URLPath != "/" || exporter.TLS.Insecure {
		t.Fatalf("metrics exporter = %#v", exporter)
	}

	config = applyEnvironment(t, map[string]string{
		"OTEL_EXPORTER_OTLP_PROTOCOL":         "http/protobuf",
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": "grpc",
	})
	if config.Traces.Exporter.Protocol != telemetry.ProtocolHTTPProtobuf || config.Metrics.Exporter.Protocol != telemetry.ProtocolGRPC {
		t.Fatalf("protocols = %q/%q", config.Traces.Exporter.Protocol, config.Metrics.Exporter.Protocol)
	}
}

func TestApplyEnvironmentProtocolWithoutEndpointUsesSpecificationDefault(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf"})
	if exporter := config.Traces.Exporter; exporter.Protocol != telemetry.ProtocolHTTPProtobuf ||
		exporter.Endpoint != "localhost:4318" || exporter.URLPath != "/v1/traces" || !exporter.TLS.Insecure {
		t.Fatalf("traces exporter = %#v, want http://localhost:4318/v1/traces", exporter)
	}
	if exporter := config.Metrics.Exporter; exporter.Endpoint != "localhost:4318" || exporter.URLPath != "/v1/metrics" {
		t.Fatalf("metrics exporter = %#v, want http://localhost:4318/v1/metrics", exporter)
	}

	base := telemetry.DefaultConfig("example", "1.0.0")
	base.Traces.Exporter.Protocol = telemetry.ProtocolHTTPProtobuf
	base.Traces.Exporter.Endpoint = "collector.example:4318"
	base.Traces.Exporter.URLPath = "/v1/traces"
	if err := telemetry.ApplyEnvironment(&base, environment(map[string]string{"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "grpc"})); err != nil {
		t.Fatal(err)
	}
	if exporter := base.Traces.Exporter; exporter.Protocol != telemetry.ProtocolGRPC || exporter.Endpoint != "localhost:4317" ||
		exporter.URLPath != "" || !exporter.TLS.Insecure {
		t.Fatalf("traces exporter = %#v, want grpc http://localhost:4317", exporter)
	}

	kept := applyEnvironment(t, map[string]string{"OTEL_SERVICE_NAME": "orders"})
	if exporter := kept.Traces.Exporter; exporter.Protocol != telemetry.ProtocolGRPC || exporter.Endpoint != "localhost:4317" || exporter.TLS.Insecure {
		t.Fatalf("exporter changed without protocol or endpoint variables: %#v", exporter)
	}
}

func TestApplyEnvironmentIgnoresBlankSignalVariables(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":        "https://collector.example:4318",
		"OTEL_EXPORTER_OTLP_PROTOCOL":        "http/protobuf",
		"OTEL_EXPORTER_OTLP_HEADERS":         "x-tenant=acme",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "   ",
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": " \t",
		"OTEL_EXPORTER_OTLP_TRACES_HEADERS":  "  ",
	})
	if exporter := config.Traces.Exporter; exporter.Protocol != telemetry.ProtocolHTTPProtobuf ||
		exporter.Endpoint != "collector.example:4318" || exporter.URLPath != "/v1/traces" || exporter.Headers["x-tenant"] != "acme" {
		t.Fatalf("blank per-signal variables replaced the generic ones: %#v", exporter)
	}
}

func TestApplyEnvironmentDecodesKeys(t *testing.T) {
	t.Parallel()

	config := applyEnvironment(t, map[string]string{
		"OTEL_RESOURCE_ATTRIBUTES":   "team%2E9=payments",
		"OTEL_EXPORTER_OTLP_HEADERS": "x%2D9=acme",
	})
	if config.Resource["team.9"] != "payments" || config.Traces.Exporter.Headers["x-9"] != "acme" {
		t.Fatalf("resource = %v, headers = %v; want decoded keys", config.Resource, config.Traces.Exporter.Headers)
	}
}

func TestApplyEnvironmentHeaders(t *testing.T) {
	t.Parallel()

	config := telemetry.DefaultConfig("example", "1.0.0")
	config.Traces.Exporter.Headers["x-existing"] = "kept"
	if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{
		"OTEL_EXPORTER_OTLP_HEADERS":         "authorization=Bearer%20token, x-tenant=acme",
		"OTEL_EXPORTER_OTLP_METRICS_HEADERS": "x-metrics=yes",
	})); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"x-existing": "kept", "authorization": "Bearer token", "x-tenant": "acme"}; !maps.Equal(config.Traces.Exporter.Headers, want) {
		t.Fatalf("trace headers = %v, want %v", config.Traces.Exporter.Headers, want)
	}
	if want := map[string]string{"x-metrics": "yes"}; !maps.Equal(config.Metrics.Exporter.Headers, want) {
		t.Fatalf("metric headers = %v, want the signal-specific list only: %v", config.Metrics.Exporter.Headers, want)
	}

	config = telemetry.Config{Service: telemetry.ServiceConfig{Name: "example"}}
	if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{"OTEL_EXPORTER_OTLP_TRACES_HEADERS": "a=b"})); err != nil {
		t.Fatal(err)
	}
	if config.Traces.Exporter.Headers["a"] != "b" || config.Metrics.Exporter.Headers != nil {
		t.Fatalf("headers = %v / %v", config.Traces.Exporter.Headers, config.Metrics.Exporter.Headers)
	}
}

func TestApplyEnvironmentRejectsInvalidValuesWithoutChangingConfig(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t"
	for name, values := range map[string]map[string]string{
		"relative endpoint":     {"OTEL_EXPORTER_OTLP_ENDPOINT": "collector.example:4317"},
		"unsupported scheme":    {"OTEL_EXPORTER_OTLP_ENDPOINT": "ftp://collector.example:4317"},
		"endpoint credentials":  {"OTEL_EXPORTER_OTLP_ENDPOINT": "https://user:" + secret + "@collector.example:4317"},
		"endpoint query":        {"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.example:4317?token=" + secret},
		"endpoint empty query":  {"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.example:4317?"},
		"endpoint fragment":     {"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "https://collector.example:4317/#" + secret},
		"endpoint without host": {"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "https:///v1/metrics"},
		"gRPC path":             {"OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.example:4317/tenant"},
		"invalid protocol":      {"OTEL_EXPORTER_OTLP_PROTOCOL": "http/json"},
		"invalid signal protocol": {
			"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL": "json",
		},
		"header without equals":   {"OTEL_EXPORTER_OTLP_HEADERS": "authorization " + secret},
		"header without key":      {"OTEL_EXPORTER_OTLP_TRACES_HEADERS": "=" + secret},
		"header bad encoding":     {"OTEL_EXPORTER_OTLP_HEADERS": "authorization=" + secret + "%zz"},
		"header bad key encoding": {"OTEL_EXPORTER_OTLP_HEADERS": "auth%zz=" + secret},
		"header value CRLF":       {"OTEL_EXPORTER_OTLP_HEADERS": "authorization=" + secret + "%0D%0AX-Injected:%201"},
		"header value control":    {"OTEL_EXPORTER_OTLP_TRACES_HEADERS": "authorization=" + secret + "%00"},
		"header name with space":  {"OTEL_EXPORTER_OTLP_HEADERS": "x%20tenant=" + secret},
		"header name with colon":  {"OTEL_EXPORTER_OTLP_METRICS_HEADERS": "x%3A9=" + secret},
		"duplicate header":        {"OTEL_EXPORTER_OTLP_HEADERS": "a=" + secret + ",a=other"},
		"oversized header list":   {"OTEL_EXPORTER_OTLP_HEADERS": "a=" + strings.Repeat("x", 64<<10)},
		"reserved resource key":   {"OTEL_RESOURCE_ATTRIBUTES": "telemetry.sdk.name=" + secret},
		"malformed resource list": {"OTEL_RESOURCE_ATTRIBUTES": "team"},
	} {
		config := telemetry.DefaultConfig("example", "1.0.0")
		config.Traces.Enabled = true
		values["OTEL_SDK_DISABLED"] = "true"
		values["OTEL_SERVICE_NAME"] = "changed"
		err := telemetry.ApplyEnvironment(&config, environment(values))
		if err == nil || !errors.Is(err, telemetry.ErrInvalidEnvironment) {
			t.Fatalf("%s: error = %v; want ErrInvalidEnvironment", name, err)
		}
		if !strings.Contains(err.Error(), "OTEL_") || strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: error %q must name the variable without its value", name, err)
		}
		want := telemetry.DefaultConfig("example", "1.0.0")
		want.Traces.Enabled = true
		if !reflect.DeepEqual(config, want) {
			t.Fatalf("%s: failed call changed config: %#v", name, config)
		}
	}
}

func TestApplyEnvironmentDoesNotAliasCallerMaps(t *testing.T) {
	t.Parallel()

	config := telemetry.DefaultConfig("example", "1.0.0")
	resource := config.Resource
	headers := config.Traces.Exporter.Headers
	if err := telemetry.ApplyEnvironment(&config, environment(map[string]string{
		"OTEL_RESOURCE_ATTRIBUTES":   "team=payments",
		"OTEL_EXPORTER_OTLP_HEADERS": "a=b",
	})); err != nil {
		t.Fatal(err)
	}
	if len(resource) != 0 || len(headers) != 0 {
		t.Fatalf("caller maps were mutated: %v / %v", resource, headers)
	}
}
