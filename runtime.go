package telemetry

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	telemetrymetric "github.com/faustbrian/go-telemetry/v4/metric"
	telemetryotlp "github.com/faustbrian/go-telemetry/v4/otlp"
	telemetrypropagation "github.com/faustbrian/go-telemetry/v4/propagation"
	telemetrytrace "github.com/faustbrian/go-telemetry/v4/trace"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	otelpropagation "go.opentelemetry.io/otel/propagation"
	metricexport "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	traceapi "go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

var (
	// ErrAlreadyInitialized indicates that a globally registered runtime is
	// already active in this process.
	ErrAlreadyInitialized = errors.New("telemetry runtime already initialized")
)

var globalRuntime struct {
	sync.Mutex
	active *Runtime
}

// Option customizes runtime construction. Options are primarily useful for
// deterministic testing and custom Collector transports.
type Option interface {
	apply(*options)
}

type optionFunc func(*options)

func (f optionFunc) apply(options *options) {
	f(options)
}

type options struct {
	traceExporter      trace.SpanExporter
	metricExporter     metricexport.Exporter
	buildResource      func(context.Context, Config) (*resource.Resource, error)
	buildPropagator    func(telemetrypropagation.Config) (*telemetrypropagation.Policy, error)
	buildSampler       func(telemetrytrace.Config) (trace.Sampler, error)
	buildMetricOptions func(telemetrymetric.Config) ([]metricexport.Option, error)
}

// WithTraceExporter supplies a standard OpenTelemetry span exporter for an enabled
// trace signal. Options apply left to right; the last wins and nil falls back to
// OTLP construction. Once attached, the runtime shuts the exporter down, including
// applicable partial-init cleanup. Unused/overridden exporters remain caller-owned;
// do not share an attached exporter with another lifecycle owner.
func WithTraceExporter(exporter trace.SpanExporter) Option {
	return optionFunc(func(options *options) {
		options.traceExporter = exporter
	})
}

// WithMetricExporter supplies a standard OpenTelemetry metric exporter for an
// enabled metric signal. Options apply left to right; the last wins and nil uses
// OTLP construction. The attached SDK reader owns export/flush/shutdown calls;
// unused or overridden exporters are not closed. Do not share its lifecycle.
// Config validation still applies and custom implementations must honor context.
func WithMetricExporter(exporter metricexport.Exporter) Option {
	return optionFunc(func(options *options) {
		options.metricExporter = exporter
	})
}

// Runtime owns its configured SDK providers, readers and attached exporters.
// Accessors lend standard API handles; callers must coordinate application drain
// with Shutdown rather than independently closing concrete providers. Disabled
// signals use no-op providers. Runtime retains Config by value, not a deep copy.
// The zero value is not a constructed runtime.
type Runtime struct {
	config Config

	tracerProvider traceapi.TracerProvider
	meterProvider  metric.MeterProvider
	sdkTracer      *trace.TracerProvider
	sdkMeter       *metricexport.MeterProvider
	propagator     *telemetrypropagation.Policy
	traceExporter  *shutdownRecordingSpanExporter
	metricExporter *shutdownRecordingMetricExporter

	previousTracer     traceapi.TracerProvider
	previousMeter      metric.MeterProvider
	previousPropagator otelpropagation.TextMapPropagator
	registered         bool

	shutdownMu   sync.Mutex
	shutdownDone chan struct{}
	shutdownErr  error
}

// Init validates config, constructs resource/propagation and enabled providers,
// then optionally registers globals. Nil options are ignored. Init does not
// read environment variables (call ApplyEnvironment first to use OTEL_*
// settings), and every OTLP exporter setting comes from
// Config: the SDK still parses OTEL_EXPORTER_OTLP_* but each value is replaced
// by an explicit option. Proxy environment variables apply only when no
// ExporterConfig.HTTPClient is supplied. After Config validates, Init replaces the process-wide
// OpenTelemetry error handler and internal logger with content-free ones (see
// installContentFreeDiagnostics), even when RegisterGlobal is false.
// Partial providers are cleaned up with one ShutdownTimeout budget detached from
// caller cancellation (context values retained). Errors join cleanup failures and
// may expose SDK/custom-exporter causes: they are not universally secret-safe.
// A successful constructor does not establish Collector reachability or delivery.
func Init(ctx context.Context, config Config, opts ...Option) (*Runtime, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	installContentFreeDiagnostics()

	settings := options{
		buildResource:      BuildResource,
		buildPropagator:    telemetrypropagation.New,
		buildSampler:       telemetrytrace.NewSampler,
		buildMetricOptions: telemetrymetric.Options,
	}
	for _, option := range opts {
		switch option := option.(type) {
		case nil:
		default:
			option.apply(&settings)
		}
	}

	res, err := settings.buildResource(ctx, config)
	if err != nil {
		return nil, err
	}
	propagator, err := settings.buildPropagator(config.Propagation)
	if err != nil {
		return nil, err
	}

	runtime := &Runtime{
		config:         config,
		tracerProvider: tracenoop.NewTracerProvider(),
		meterProvider:  metricnoop.NewMeterProvider(),
		propagator:     propagator,
	}
	if config.Traces.Enabled {
		if settings.traceExporter == nil {
			settings.traceExporter, err = telemetryotlp.NewTraceExporter(ctx, otlpConfig(config.Traces.Exporter))
			if err != nil {
				return nil, fmt.Errorf("construct trace exporter: %w", err)
			}
		}
		sampler, err := settings.buildSampler(telemetrytrace.Config{
			Mode:           config.Traces.Sampler.Mode,
			Ratio:          config.Traces.Sampler.Ratio,
			ParentBased:    config.Traces.Sampler.ParentBased,
			ParentDropOnly: config.Traces.Sampler.ParentDropOnly,
		})
		if err != nil {
			cleanup, cancel := boundedCleanupContext(ctx, config.ShutdownTimeout)
			defer cancel()
			return nil, errors.Join(err, settings.traceExporter.Shutdown(cleanup))
		}
		runtime.traceExporter = &shutdownRecordingSpanExporter{SpanExporter: settings.traceExporter}
		runtime.sdkTracer = trace.NewTracerProvider(
			trace.WithResource(res),
			trace.WithSampler(sampler),
			trace.WithBatcher(
				runtime.traceExporter,
				trace.WithMaxQueueSize(config.Traces.Batch.MaxQueueSize),
				trace.WithMaxExportBatchSize(config.Traces.Batch.MaxExportBatchSize),
				trace.WithBatchTimeout(config.Traces.Batch.BatchTimeout),
				trace.WithExportTimeout(config.Traces.Batch.ExportTimeout),
			),
		)
		runtime.tracerProvider = runtime.sdkTracer
	}
	if config.Metrics.Enabled {
		providerOptions, err := settings.buildMetricOptions(telemetrymetric.Config{
			CardinalityLimit: config.Metrics.CardinalityLimit,
			Views:            config.Metrics.Views,
		})
		if err != nil {
			return nil, errors.Join(err, runtime.cleanup(ctx))
		}
		switch settings.metricExporter.(type) {
		case nil:
			settings.metricExporter, err = telemetryotlp.NewMetricExporter(ctx, otlpConfig(config.Metrics.Exporter))
			if err != nil {
				return nil, errors.Join(fmt.Errorf("construct metric exporter: %w", err), runtime.cleanup(ctx))
			}
		}
		runtime.metricExporter = &shutdownRecordingMetricExporter{Exporter: settings.metricExporter}
		reader := metricexport.NewPeriodicReader(
			runtime.metricExporter,
			metricexport.WithInterval(config.Metrics.ExportInterval),
			metricexport.WithTimeout(config.Metrics.ExportTimeout),
		)
		providerOptions = append(providerOptions, metricexport.WithResource(res), metricexport.WithReader(reader))
		runtime.sdkMeter = metricexport.NewMeterProvider(providerOptions...)
		runtime.meterProvider = runtime.sdkMeter
	}

	if config.RegisterGlobal {
		globalRuntime.Lock()
		if globalRuntime.active != nil {
			globalRuntime.Unlock()
			return nil, errors.Join(ErrAlreadyInitialized, runtime.cleanup(ctx))
		}
		runtime.previousTracer = otel.GetTracerProvider()
		runtime.previousMeter = otel.GetMeterProvider()
		runtime.previousPropagator = otel.GetTextMapPropagator()
		otel.SetTracerProvider(runtime.tracerProvider)
		otel.SetMeterProvider(runtime.meterProvider)
		otel.SetTextMapPropagator(runtime.propagator)
		runtime.registered = true
		globalRuntime.active = runtime
		globalRuntime.Unlock()
	}

	return runtime, nil
}

func (r *Runtime) cleanup(ctx context.Context) error {
	bounded, cancel := boundedCleanupContext(ctx, r.config.ShutdownTimeout)
	defer cancel()
	var steps []func(context.Context) error
	if r.sdkMeter != nil {
		steps = append(steps, r.shutdownMeter)
	}
	if r.sdkTracer != nil {
		steps = append(steps, r.shutdownTracer)
	}
	return runCleanupSteps(bounded, steps...)
}

func boundedCleanupContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), timeout) //glippy:ignore-line context/no-background -- bounded cleanup that must run after the caller is canceled
}

func otlpConfig(config ExporterConfig) telemetryotlp.Config {
	return telemetryotlp.Config{
		Protocol:    telemetryotlp.Protocol(config.Protocol),
		Endpoint:    config.Endpoint,
		URLPath:     config.URLPath,
		Headers:     config.Headers,
		Compression: telemetryotlp.Compression(config.Compression),
		TLS: telemetryotlp.TLSConfig{
			FileReader:         config.TLS.FileReader,
			Insecure:           config.TLS.Insecure,
			CAFile:             config.TLS.CAFile,
			CertificateFile:    config.TLS.CertificateFile,
			PrivateKeyFile:     config.TLS.PrivateKeyFile,
			ServerName:         config.TLS.ServerName,
			InsecureSkipVerify: config.TLS.InsecureSkipVerify,
		},
		Retry: telemetryotlp.RetryConfig{
			Enabled:         config.Retry.Enabled,
			InitialInterval: config.Retry.InitialInterval,
			MaxInterval:     config.Retry.MaxInterval,
			MaxElapsedTime:  config.Retry.MaxElapsedTime,
		},
		Timeout:    config.Timeout,
		HTTPClient: config.HTTPClient,
	}
}

// TracerProvider returns the standard OpenTelemetry tracer provider API.
// The handle is borrowed; the runtime retains lifecycle ownership.
func (r *Runtime) TracerProvider() traceapi.TracerProvider {
	return r.tracerProvider
}

// MeterProvider returns the standard OpenTelemetry meter provider API.
// The handle is borrowed; the runtime retains lifecycle ownership.
func (r *Runtime) MeterProvider() metric.MeterProvider {
	return r.meterProvider
}

// Propagator returns the runtime's standard OpenTelemetry propagator.
// The handle is borrowed; the runtime retains lifecycle ownership.
func (r *Runtime) Propagator() otelpropagation.TextMapPropagator {
	return r.propagator
}

// Tracer returns a standard OpenTelemetry tracer.
func (r *Runtime) Tracer(name string, options ...traceapi.TracerOption) traceapi.Tracer {
	return r.tracerProvider.Tracer(name, options...)
}

// Meter returns a standard OpenTelemetry meter.
func (r *Runtime) Meter(name string, options ...metric.MeterOption) metric.Meter {
	return r.meterProvider.Meter(name, options...)
}

// ForceFlush asks enabled providers to flush traces, then metrics, within one
// caller/configuration timeout and joins their errors. It does not end active
// spans, recover dropped telemetry, guarantee backend persistence or stop readers.
// A slow trace flush may leave only an expired context for metrics; custom SDK
// collaborators must honor cancellation. It is not serialized with Shutdown.
func (r *Runtime) ForceFlush(ctx context.Context) error {
	bounded, cancel := context.WithTimeout(ctx, r.config.ShutdownTimeout)
	defer cancel()
	var errs []error
	if r.sdkTracer != nil {
		errs = append(errs, r.sdkTracer.ForceFlush(bounded))
	}
	if r.sdkMeter != nil {
		errs = append(errs, r.sdkMeter.ForceFlush(bounded))
	}
	return errors.Join(errs...)
}

// Shutdown unregisters globals owned by this runtime, flushes providers, and
// shuts them down. A pre-canceled call before shutdown starts is rejected
// without consuming the one attempt; after shutdown starts every call returns
// the same aggregate result, waiting for the first attempt even if their own
// context is canceled. Meter flush/close precedes tracer flush/close; each step
// receives an equal share of the remaining caller/configuration deadline.
// Globals are restored only if still owned. Shutdown does not drain application
// work, retry partial closure, or preempt noncooperative exporters. An exporter
// panic reaches the initiating caller; joiners receive an aborted result.
func (r *Runtime) Shutdown(ctx context.Context) error {
	_, err := r.ShutdownAttempt(ctx)
	return err
}

// ShutdownAttempt performs Shutdown and reports whether the shared shutdown
// attempt started. A false result means this call was rejected before admission
// and the owner may retry with a usable bounded context. A true result means
// the call initiated or joined the one terminal attempt, not that every resource
// closed successfully; err retains its aggregate outcome. Admission is decided
// atomically with concurrent Shutdown calls, including borrowed-runtime callers.
// Like Shutdown, joiners wait for that attempt even if their context is canceled,
// and neither method can preempt a noncooperative exporter.
func (r *Runtime) ShutdownAttempt(ctx context.Context) (started bool, err error) {
	contextErr := ctx.Err()
	r.shutdownMu.Lock()
	if done := r.shutdownDone; done != nil {
		r.shutdownMu.Unlock()
		<-done
		return true, r.shutdownErr
	}
	if contextErr != nil {
		r.shutdownMu.Unlock()
		return false, contextErr
	}
	r.shutdownDone = make(chan struct{})
	done := r.shutdownDone
	r.shutdownMu.Unlock()

	// Closing done publishes the one terminal result even if a caller-owned
	// exporter panics; the initiating caller still observes that panic.
	r.shutdownErr = errors.New("telemetry shutdown aborted")
	defer close(done)
	bounded, cancel := context.WithTimeout(ctx, r.config.ShutdownTimeout)
	defer cancel()

	if r.registered {
		globalRuntime.Lock()
		if globalRuntime.active == r {
			if otel.GetTracerProvider() == r.tracerProvider {
				otel.SetTracerProvider(r.previousTracer)
			}
			if otel.GetMeterProvider() == r.meterProvider {
				otel.SetMeterProvider(r.previousMeter)
			}
			if otel.GetTextMapPropagator() == r.propagator {
				otel.SetTextMapPropagator(r.previousPropagator)
			}
			globalRuntime.active = nil
		}
		globalRuntime.Unlock()
	}

	var steps []func(context.Context) error
	if r.sdkMeter != nil {
		steps = append(steps, r.sdkMeter.ForceFlush, r.shutdownMeter)
	}
	if r.sdkTracer != nil {
		steps = append(steps, r.sdkTracer.ForceFlush, r.shutdownTracer)
	}
	r.shutdownErr = runCleanupSteps(bounded, steps...)

	return true, r.shutdownErr
}

// Reserve a share of the one bounded deadline for every remaining operation.
// A slow flush must not spend the time needed to close later providers.
func runCleanupSteps(ctx context.Context, steps ...func(context.Context) error) error {
	deadline, _ := ctx.Deadline() // All callers supply a bounded context.
	var errs []error
	for index, step := range steps {
		budget := time.Until(deadline) / time.Duration(len(steps)-index)
		bounded, cancel := context.WithTimeout(ctx, budget)
		err := func() error {
			defer cancel()
			return step(bounded)
		}()
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (r *Runtime) shutdownTracer(ctx context.Context) error {
	providerErr := r.sdkTracer.Shutdown(ctx)
	return joinDistinct(providerErr, r.traceExporter.err())
}

func (r *Runtime) shutdownMeter(ctx context.Context) error {
	providerErr := r.sdkMeter.Shutdown(ctx)
	return joinDistinct(providerErr, r.metricExporter.err())
}

func joinDistinct(primary, secondary error) error {
	if secondary == nil {
		return primary
	}
	if errors.Is(primary, secondary) {
		return primary
	}
	return errors.Join(primary, secondary)
}

type shutdownRecordingSpanExporter struct {
	trace.SpanExporter
	mu          sync.Mutex
	shutdownErr error
}

func (exporter *shutdownRecordingSpanExporter) Shutdown(ctx context.Context) error {
	err := exporter.SpanExporter.Shutdown(ctx)
	exporter.mu.Lock()
	exporter.shutdownErr = err
	exporter.mu.Unlock()
	return err
}

func (exporter *shutdownRecordingSpanExporter) err() error {
	exporter.mu.Lock()
	defer exporter.mu.Unlock()
	return exporter.shutdownErr
}

type shutdownRecordingMetricExporter struct {
	metricexport.Exporter
	mu          sync.Mutex
	shutdownErr error
}

func (exporter *shutdownRecordingMetricExporter) Temporality(kind metricexport.InstrumentKind) metricdata.Temporality {
	return exporter.Exporter.Temporality(kind)
}

func (exporter *shutdownRecordingMetricExporter) Aggregation(kind metricexport.InstrumentKind) metricexport.Aggregation {
	return exporter.Exporter.Aggregation(kind)
}

func (exporter *shutdownRecordingMetricExporter) Shutdown(ctx context.Context) error {
	err := exporter.Exporter.Shutdown(ctx)
	exporter.mu.Lock()
	exporter.shutdownErr = err
	exporter.mu.Unlock()
	return err
}

func (exporter *shutdownRecordingMetricExporter) err() error {
	exporter.mu.Lock()
	defer exporter.mu.Unlock()
	return exporter.shutdownErr
}
