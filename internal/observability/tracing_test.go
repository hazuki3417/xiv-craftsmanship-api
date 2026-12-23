package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestInstrumentHTTP(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
			exporter := tracetest.NewInMemoryExporter()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(filteredExporter{exporter}))
			defer tp.Shutdown(context.Background())

			router := mux.NewRouter()
			router.HandleFunc("/recipe/{recipeId}", func(w http.ResponseWriter, r *http.Request) {
				if enabled {
					_, child := tp.Tracer("test").Start(r.Context(), "sql.conn.query")
					child.SetAttributes(attribute.String("db.system.name", "postgresql"), attribute.String("db.query.text", "secret SQL"))
					child.SetStatus(codes.Error, "secret error")
					child.AddEvent("secret event")
					child.End()
				}
				w.WriteHeader(http.StatusOK)
			})
			router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			router.HandleFunc("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

			var provider trace.TracerProvider
			if enabled {
				provider = tp
			}
			InstrumentHTTP(router, provider, "test-api")
			for _, path := range []string{"/recipe/private-recipe?name=private-search", "/health", "/openapi.yaml"} {
				res := httptest.NewRecorder()
				router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
				if res.Code != http.StatusOK {
					t.Fatalf("status = %d", res.Code)
				}
			}

			spans := exporter.GetSpans()
			if !enabled {
				if len(spans) != 0 {
					t.Fatalf("unexpected spans: %v", spans)
				}
				return
			}
			if len(spans) != 2 {
				t.Fatalf("got %d spans, want 2", len(spans))
			}
			child, parent := spans[0], spans[1]
			if parent.Name != "GET /recipe/{recipeId}" || parent.SpanKind != trace.SpanKindServer {
				t.Fatalf("unexpected HTTP span %q", parent.Name)
			}
			if child.Parent.SpanID() != parent.SpanContext.SpanID() || child.SpanContext.TraceID() != parent.SpanContext.TraceID() {
				t.Fatal("SQL span is not a child of the HTTP span")
			}
			if len(child.Events) != 0 || child.Status.Code != codes.Error || child.Status.Description != "" {
				t.Fatal("unexpected error detail")
			}
			for _, span := range spans {
				for _, attr := range span.Attributes {
					switch string(attr.Key) {
					case "http.request.method", "http.method", "http.route", "http.response.status_code", "http.status_code", "db.system.name":
					default:
						t.Fatalf("unexpected attribute %s", attr.Key)
					}
				}
			}
			var foundRoute, foundStatus bool
			for _, attr := range parent.Attributes {
				if attr.Key == "http.route" && attr.Value.AsString() == "/recipe/{recipeId}" {
					foundRoute = true
				}
				if (attr.Key == "http.response.status_code" || attr.Key == "http.status_code") && attr.Value.AsInt64() == 200 {
					foundStatus = true
				}
			}
			if !foundRoute || !foundStatus {
				t.Fatalf("missing route or status: %v", parent.Attributes)
			}
		})
	}
}
