package telemetry

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func FuzzResourceAttributes(f *testing.F) {
	f.Add("region", "eu-north-1")
	f.Add("service.name", "untrusted")
	f.Add(string([]byte{0xff}), string([]byte{0xfe}))
	f.Fuzz(func(t *testing.T, key, value string) {
		config := enabledConfig("fuzz-service", "1.0.0")
		config.Resource[key] = value
		if err := config.Validate(); err == nil {
			if _, err := BuildResource(context.Background(), config); err != nil {
				t.Fatalf("validated resource failed to build: %v", err)
			}
		}
	})
}

func FuzzConfiguration(f *testing.F) {
	f.Add("service", "localhost:4317", "grpc", float64(0.1), int64(time.Second))
	f.Add("", "", "udp", float64(-1), int64(-1))
	f.Fuzz(func(_ *testing.T, service, endpoint, protocol string, ratio float64, timeoutNanos int64) {
		config := enabledConfig(service, "fuzz")
		config.Traces.Exporter.Endpoint = endpoint
		config.Traces.Exporter.Protocol = Protocol(protocol)
		config.Traces.Sampler.Ratio = ratio
		config.ShutdownTimeout = time.Duration(timeoutNanos)
		_ = config.Validate()
	})
}

func FuzzApplyEnvironment(f *testing.F) {
	f.Add("team=payments,service.name=orders", "authorization=Bearer%20token", "https://collector.example:4318/prefix", "http/protobuf")
	f.Add("=x,,a=%zz", "a=b,a=c", "http://collector.example:4317/path", "grpc")
	f.Add("telemetry.sdk.name=x", "", "ftp://user:pass@host?q#f", "json")
	f.Fuzz(func(t *testing.T, resource, headers, endpoint, protocol string) {
		config := DefaultConfig("fuzz-service", "1.0.0")
		before := DefaultConfig("fuzz-service", "1.0.0")
		values := map[string]string{
			envResourceAttributes: resource,
			envExporterHeaders:    headers,
			envExporterEndpoint:   endpoint,
			envExporterProtocol:   protocol,
		}
		err := ApplyEnvironment(&config, func(name string) string { return values[name] })
		if err == nil {
			return
		}
		if !errors.Is(err, ErrInvalidEnvironment) {
			t.Fatalf("error %v does not wrap ErrInvalidEnvironment", err)
		}
		if !reflect.DeepEqual(config, before) {
			t.Fatal("failed ApplyEnvironment changed config")
		}
	})
}
