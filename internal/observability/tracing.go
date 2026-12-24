package observability

import (
	"context"
	"net/http"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gorilla/mux/otelmux"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// NewTracing uses the standard OTLP/HTTP environment variables for export.
func NewTracing(ctx context.Context, serviceName, stage string) (*sdktrace.TracerProvider, error) {
	res, err := newTraceResource(ctx, serviceName, stage)
	if err != nil {
		return nil, err
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(filteredExporter{exporter}),
	), nil
}

func newTraceResource(ctx context.Context, serviceName, stage string) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", serviceName),
			attribute.String("deployment.environment.name", stage),
		),
		resource.WithTelemetrySDK(),
		resource.WithProcessRuntimeName(),
		resource.WithProcessRuntimeVersion(),
		resource.WithFromEnv(),
	)
}

func InstrumentHTTP(router *mux.Router, provider trace.TracerProvider, serviceName string) {
	if provider == nil {
		return
	}
	router.Use(otelmux.Middleware(serviceName,
		otelmux.WithTracerProvider(provider),
		otelmux.WithPropagators(propagation.TraceContext{}),
		otelmux.WithPublicEndpoint(),
		otelmux.WithFilter(func(r *http.Request) bool {
			return r.URL.Path != "/health" && r.URL.Path != "/openapi.yaml"
		}),
	))
}

// Limit exported attributes to those needed to diagnose latency and failures.
// Instrumentation libraries may add request paths, queries and error messages.
type filteredExporter struct {
	sdktrace.SpanExporter
}

func (e filteredExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	filtered := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		filtered[i] = filteredSpan{span}
	}
	return e.SpanExporter.ExportSpans(ctx, filtered)
}

type filteredSpan struct {
	sdktrace.ReadOnlySpan
}

func (s filteredSpan) Attributes() []attribute.KeyValue {
	var attrs []attribute.KeyValue
	for _, attr := range s.ReadOnlySpan.Attributes() {
		switch string(attr.Key) {
		case "http.request.method", "http.method", "http.route",
			"http.response.status_code", "http.status_code",
			"http.request.body.size", "http.response.body.size",
			"network.protocol.version", "url.scheme", "error.type",
			"db.system.name", "db.system", "db.operation.name", "db.operation",
			"db.response.status_code":
			attrs = append(attrs, attr)
		}
	}
	return attrs
}

func (s filteredSpan) Events() []sdktrace.Event { return nil }

func (s filteredSpan) Status() sdktrace.Status {
	return sdktrace.Status{Code: s.ReadOnlySpan.Status().Code}
}
