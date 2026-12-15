package telemetry

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"

	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"golang.org/x/net/http/httpguts"
)

// ErrInvalidEnvironment reports an OTEL_* variable that ApplyEnvironment cannot
// use. Its wrapping error names the variable, never its value.
var ErrInvalidEnvironment = errors.New("invalid OpenTelemetry environment variable")

// Environment variables read by ApplyEnvironment.
const (
	envSDKDisabled             = "OTEL_SDK_DISABLED"
	envServiceName             = "OTEL_SERVICE_NAME"
	envResourceAttributes      = "OTEL_RESOURCE_ATTRIBUTES"
	envExporterEndpoint        = "OTEL_EXPORTER_OTLP_ENDPOINT"
	envExporterTracesEndpoint  = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"
	envExporterMetricsEndpoint = "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"
	envExporterProtocol        = "OTEL_EXPORTER_OTLP_PROTOCOL"
	envExporterTracesProtocol  = "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"
	envExporterMetricsProtocol = "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL"
	envExporterHeaders         = "OTEL_EXPORTER_OTLP_HEADERS"
	envExporterTracesHeaders   = "OTEL_EXPORTER_OTLP_TRACES_HEADERS"
	envExporterMetricsHeaders  = "OTEL_EXPORTER_OTLP_METRICS_HEADERS"
)

// maxEnvironmentListBytes bounds one key=value list variable before parsing.
const maxEnvironmentListBytes = 64 << 10

// defaultEnvironmentEndpoints are the specification defaults applied when an
// OTLP protocol variable is set without an endpoint variable.
var defaultEnvironmentEndpoints = map[Protocol]string{
	ProtocolGRPC:         "http://localhost:4317",
	ProtocolHTTPProtobuf: "http://localhost:4318",
}

type signalEnvironment struct {
	endpoint string
	protocol string
	headers  string
	urlPath  string
}

var (
	traceEnvironment = signalEnvironment{
		endpoint: envExporterTracesEndpoint, protocol: envExporterTracesProtocol,
		headers: envExporterTracesHeaders, urlPath: "/v1/traces",
	}
	metricEnvironment = signalEnvironment{
		endpoint: envExporterMetricsEndpoint, protocol: envExporterMetricsProtocol,
		headers: envExporterMetricsHeaders, urlPath: "/v1/metrics",
	}
)

// ApplyEnvironment reads the standard OpenTelemetry environment variables
// through getenv, usually os.Getenv, and writes them into config. An unset,
// empty or blank variable leaves its fields unchanged, and set variables
// replace them, so call ApplyEnvironment before applying code-level overrides
// that must win:
//
//   - OTEL_SDK_DISABLED set to "true" in any case disables traces and metrics;
//     any other value is read as false, as the specification requires. The
//     function never enables a signal.
//   - OTEL_SERVICE_NAME sets Service.Name and wins over service.name in
//     OTEL_RESOURCE_ATTRIBUTES.
//   - OTEL_RESOURCE_ATTRIBUTES is a comma-separated key=value list with
//     percent-encoded keys and values. service.name, service.version,
//     service.namespace, service.instance.id and deployment.environment.name
//     set the matching Service or Environment field; telemetry.sdk.* keys are
//     rejected; other keys are added to Resource.
//   - OTEL_EXPORTER_OTLP_ENDPOINT is an absolute http or https URL without
//     credentials, query or fragment. http selects plaintext and https TLS. For
//     http/protobuf its path is a prefix for /v1/traces and /v1/metrics; gRPC
//     rejects a path. OTEL_EXPORTER_OTLP_TRACES_ENDPOINT and
//     OTEL_EXPORTER_OTLP_METRICS_ENDPOINT replace it for one signal and their
//     path is used as given.
//   - OTEL_EXPORTER_OTLP_PROTOCOL is grpc or http/protobuf; the _TRACES_ and
//     _METRICS_ variants replace it for one signal. A protocol set without
//     any endpoint variable selects the specification default endpoint,
//     http://localhost:4317 for grpc and http://localhost:4318 for
//     http/protobuf, in plaintext. Without either variable the exporter keeps
//     its configured protocol, grpc in DefaultConfig.
//   - OTEL_EXPORTER_OTLP_HEADERS is a comma-separated key=value list with
//     percent-encoded keys and values, merged into each exporter's Headers.
//     Decoded names must be HTTP tokens and values must not contain CR, LF or
//     other control bytes. The _TRACES_ and _METRICS_ variants replace it for
//     one signal.
//
// Config is changed only when every variable is valid, so a failed call
// leaves it as it was. Errors wrap ErrInvalidEnvironment and name the
// variable but never echo its value, because headers often carry
// credentials. The function performs no I/O beyond getenv and does not run
// Validate; Init still checks the result.
func ApplyEnvironment(config *Config, getenv func(string) string) error {
	if config == nil {
		return fmt.Errorf("%w: config is nil", ErrInvalidEnvironment)
	}
	if getenv == nil {
		return fmt.Errorf("%w: getenv is nil", ErrInvalidEnvironment)
	}

	next := *config
	next.Resource = maps.Clone(config.Resource)
	if next.Resource == nil {
		next.Resource = make(map[string]string)
	}
	next.Traces.Exporter.Headers = maps.Clone(config.Traces.Exporter.Headers)
	next.Metrics.Exporter.Headers = maps.Clone(config.Metrics.Exporter.Headers)

	if strings.EqualFold(strings.TrimSpace(getenv(envSDKDisabled)), "true") {
		next.Traces.Enabled = false
		next.Metrics.Enabled = false
	}
	if err := applyResourceEnvironment(&next, getenv); err != nil {
		return err
	}
	if err := applySignalEnvironment(&next.Traces.Exporter, traceEnvironment, getenv); err != nil {
		return err
	}
	if err := applySignalEnvironment(&next.Metrics.Exporter, metricEnvironment, getenv); err != nil {
		return err
	}

	*config = next
	return nil
}

func applyResourceEnvironment(config *Config, getenv func(string) string) error {
	attributes, err := parseEnvironmentList(envResourceAttributes, getenv(envResourceAttributes))
	if err != nil {
		return err
	}
	for key, value := range attributes {
		switch key {
		case string(semconv.ServiceNameKey):
			config.Service.Name = value
		case string(semconv.ServiceVersionKey):
			config.Service.Version = value
		case string(semconv.ServiceNamespaceKey):
			config.Service.Namespace = value
		case string(semconv.ServiceInstanceIDKey):
			config.Service.Instance = value
		case string(semconv.DeploymentEnvironmentNameKey):
			config.Environment = value
		default:
			if _, reserved := reservedResourceKeys[key]; reserved {
				return fmt.Errorf("%w: %s sets a reserved key", ErrInvalidEnvironment, envResourceAttributes)
			}
			config.Resource[key] = value
		}
	}
	if name := strings.TrimSpace(getenv(envServiceName)); name != "" {
		config.Service.Name = name
	}
	return nil
}

func applySignalEnvironment(exporter *ExporterConfig, signal signalEnvironment, getenv func(string) string) error {
	protocolName, protocolValue := envExporterProtocol, strings.TrimSpace(getenv(envExporterProtocol))
	if value := strings.TrimSpace(getenv(signal.protocol)); value != "" {
		protocolName, protocolValue = signal.protocol, value
	}
	protocol := exporter.Protocol
	if protocolValue != "" {
		switch Protocol(protocolValue) {
		case ProtocolGRPC, ProtocolHTTPProtobuf:
			protocol = Protocol(protocolValue)
		default:
			return fmt.Errorf("%w: %s must be grpc or http/protobuf", ErrInvalidEnvironment, protocolName)
		}
	}

	headersName, headersValue := envExporterHeaders, getenv(envExporterHeaders)
	if value := getenv(signal.headers); strings.TrimSpace(value) != "" {
		headersName, headersValue = signal.headers, value
	}
	headers, err := parseEnvironmentList(headersName, headersValue)
	if err != nil {
		return err
	}
	for key, value := range headers {
		if !httpguts.ValidHeaderFieldName(key) || !httpguts.ValidHeaderFieldValue(value) {
			return fmt.Errorf("%w: %s has an invalid header name or value", ErrInvalidEnvironment, headersName)
		}
	}

	endpointName, endpointValue, signalSpecific := envExporterEndpoint, strings.TrimSpace(getenv(envExporterEndpoint)), false
	if value := strings.TrimSpace(getenv(signal.endpoint)); value != "" {
		endpointName, endpointValue, signalSpecific = signal.endpoint, value, true
	}
	if endpointValue == "" && protocolValue != "" {
		// The specification's default endpoint follows the protocol, so a
		// protocol chosen without an endpoint must not keep the other
		// protocol's port.
		endpointValue = defaultEnvironmentEndpoints[protocol]
	}
	endpoint, err := parseEnvironmentEndpoint(endpointName, endpointValue)
	if err != nil {
		return err
	}

	exporter.Protocol = protocol
	if exporter.Headers == nil && len(headers) > 0 {
		exporter.Headers = make(map[string]string, len(headers))
	}
	maps.Copy(exporter.Headers, headers)
	if endpoint == nil {
		return nil
	}
	exporter.Endpoint = endpoint.Host
	exporter.TLS.Insecure = endpoint.Scheme == "http"
	switch {
	case protocol == ProtocolGRPC:
		if strings.TrimSuffix(endpoint.Path, "/") != "" {
			return fmt.Errorf("%w: %s must not contain a path for gRPC", ErrInvalidEnvironment, endpointName)
		}
		exporter.URLPath = ""
	case signalSpecific:
		exporter.URLPath = endpoint.Path
		if exporter.URLPath == "" {
			exporter.URLPath = "/"
		}
	default:
		exporter.URLPath = strings.TrimSuffix(endpoint.Path, "/") + signal.urlPath
	}
	return nil
}

func parseEnvironmentEndpoint(name, value string) (*url.URL, error) {
	if value == "" {
		return nil, nil
	}
	endpoint, err := url.Parse(value)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" ||
		strings.Contains(value, "#") {
		return nil, fmt.Errorf("%w: %s must be an absolute http or https URL without credentials, query or fragment",
			ErrInvalidEnvironment, name)
	}
	return endpoint, nil
}

// parseEnvironmentList reads the W3C Baggage-style key=value list used by
// OTEL_RESOURCE_ATTRIBUTES and the OTLP header variables. Values are
// percent-decoded; keys are trimmed and then percent-decoded.
func parseEnvironmentList(name, value string) (map[string]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	if len(value) > maxEnvironmentListBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrInvalidEnvironment, name, maxEnvironmentListBytes)
	}
	entries := make(map[string]string)
	for member := range strings.SplitSeq(value, ",") {
		if strings.TrimSpace(member) == "" {
			continue
		}
		encodedKey, encoded, found := strings.Cut(member, "=")
		key, err := url.PathUnescape(strings.TrimSpace(encodedKey))
		if err != nil {
			return nil, fmt.Errorf("%w: %s has an invalid percent-encoded key", ErrInvalidEnvironment, name)
		}
		if !found || key == "" {
			return nil, fmt.Errorf("%w: %s must be a comma-separated key=value list", ErrInvalidEnvironment, name)
		}
		decoded, err := url.PathUnescape(strings.TrimSpace(encoded))
		if err != nil {
			return nil, fmt.Errorf("%w: %s has an invalid percent-encoded value", ErrInvalidEnvironment, name)
		}
		if _, duplicate := entries[key]; duplicate {
			return nil, fmt.Errorf("%w: %s sets a key more than once", ErrInvalidEnvironment, name)
		}
		entries[key] = decoded
	}
	return entries, nil
}
