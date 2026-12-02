// Command worker demonstrates explicit OTLP signals around a once-per-second
// synthetic job and signal-driven shutdown. It reads example endpoint settings
// and requires the intended Collector; it does not consume a real queue or prove
// production cancellation, exporter delivery or a hard process termination bound.
package main

import (
	"context"
	"errors"
	"log"
	"os/signal"
	"syscall"
	"time"

	telemetry "github.com/faustbrian/go-telemetry/v4"
	"github.com/faustbrian/go-telemetry/v4/examples/internal/exampleconfig"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	config := telemetry.DefaultConfig("example-worker", "dev")
	config.Traces.Enabled = true
	config.Metrics.Enabled = true
	if err := exampleconfig.ApplyEnvironment(&config); err != nil {
		return err
	}
	config.Environment = "local"
	runtime, err := telemetry.Init(ctx, config)
	if err != nil {
		return err
	}
	counter, err := runtime.Meter("example-worker").Int64Counter("worker.jobs.processed")
	if err != nil {
		return errors.Join(err, runtime.Shutdown(context.WithoutCancel(ctx)))
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			return runtime.Shutdown(shutdownCtx)
		case <-ticker.C:
			jobCtx, span := runtime.Tracer("example-worker").Start(ctx, "worker.process")
			counter.Add(jobCtx, 1)
			span.End()
		}
	}
}
