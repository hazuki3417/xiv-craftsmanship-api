package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
					child.SetAttributes(attribute.String("db.system.name", "postgresql"), attribute.String("db.query.text", "secret SQL"), attribute.String("db.response.status_code", "23505"))
					child.SetStatus(codes.Error, "secret error")
					child.AddEvent("secret event")
					child.End()
				}
				_, _ = io.Copy(io.Discard, r.Body)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("response"))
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
				req := httptest.NewRequest(http.MethodGet, path, strings.NewReader("private-body"))
				req.Header.Set("User-Agent", "private-agent")
				router.ServeHTTP(res, req)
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
					case "http.request.method", "http.method", "http.route", "http.response.status_code", "http.status_code",
						"http.request.body.size", "http.response.body.size", "network.protocol.version", "url.scheme", "error.type",
						"db.system.name", "db.response.status_code":
					default:
						t.Fatalf("unexpected attribute %s", attr.Key)
					}
				}
			}
			var foundRoute, foundStatus, foundRequestSize, foundResponseSize, foundProtocol, foundScheme bool
			for _, attr := range parent.Attributes {
				if attr.Key == "http.route" && attr.Value.AsString() == "/recipe/{recipeId}" {
					foundRoute = true
				}
				if (attr.Key == "http.response.status_code" || attr.Key == "http.status_code") && attr.Value.AsInt64() == 200 {
					foundStatus = true
				}
				switch attr.Key {
				case "http.request.body.size":
					foundRequestSize = attr.Value.AsInt64() == int64(len("private-body"))
				case "http.response.body.size":
					foundResponseSize = attr.Value.AsInt64() == int64(len("response"))
				case "network.protocol.version":
					foundProtocol = attr.Value.AsString() == "1.1"
				case "url.scheme":
					foundScheme = attr.Value.AsString() == "http"
				}
			}
			if !foundRoute || !foundStatus || !foundRequestSize || !foundResponseSize || !foundProtocol || !foundScheme {
				t.Fatalf("missing HTTP attributes: %v", parent.Attributes)
			}
			for _, attr := range child.Attributes {
				if attr.Key == "db.response.status_code" && attr.Value.AsString() == "23505" {
					return
				}
			}
			t.Fatal("missing SQLSTATE")
		})
	}
}

func TestHTTPErrorType(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(filteredExporter{exporter}))
	defer tp.Shutdown(context.Background())

	router := mux.NewRouter()
	router.HandleFunc("/craft", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "private error", http.StatusInternalServerError)
	})
	InstrumentHTTP(router, tp, "test-api")
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/craft", nil))

	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Status.Code != codes.Error || spans[0].Status.Description != "" || len(spans[0].Events) != 0 {
		t.Fatalf("unexpected spans: %v", spans)
	}
	for _, attr := range spans[0].Attributes {
		if attr.Key == "error.type" && attr.Value.AsString() == "500" {
			return
		}
	}
	t.Fatal("missing HTTP error type")
}

func TestNewTraceResource(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	res, err := newTraceResource(context.Background(), "test-api", "development")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[attribute.Key]string{
		"service.name":                "test-api",
		"deployment.environment.name": "development",
		"telemetry.sdk.name":           "opentelemetry",
		"telemetry.sdk.language":       "go",
		"telemetry.sdk.version":        "",
		"process.runtime.name":         "",
		"process.runtime.version":      "",
	} {
		value, ok := res.Set().Value(key)
		if !ok || value.AsString() == "" || (want != "" && value.AsString() != want) {
			t.Errorf("unexpected resource attribute %s: %v", key, value)
		}
	}

	t.Setenv("OTEL_SERVICE_NAME", "custom-api")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "deployment.environment.name=testing")
	res, err = newTraceResource(context.Background(), "test-api", "development")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[attribute.Key]string{
		"service.name":                "custom-api",
		"deployment.environment.name": "testing",
	} {
		value, ok := res.Set().Value(key)
		if !ok || value.AsString() != want {
			t.Errorf("unexpected resource attribute %s: %v", key, value)
		}
	}
}
