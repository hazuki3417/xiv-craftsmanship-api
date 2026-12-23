package bootstrap

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func TestDatasetTracing(t *testing.T) {
	if os.Getenv("TEST_DATABASE") != "1" {
		t.Skip("requires initialized PostgreSQL")
	}

	var mu sync.Mutex
	var spans []*tracepb.Span
	var payload []byte
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/traces" {
			t.Errorf("unexpected OTLP path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var req collector.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		payload = append(payload, body...)
		for _, resource := range req.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				spans = append(spans, scope.Spans...)
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	t.Setenv("OTEL_SDK_DISABLED", "false")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", receiver.URL+"/v1/traces")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_COMPRESSION", "none")
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
	api, close, err := NewAPI(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	api.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/craft?name=private-search-term", nil))
	close()
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	var parent *tracepb.Span
	for _, span := range spans {
		if span.Name == "GET /craft" {
			parent = span
		}
	}
	if parent == nil {
		t.Fatal("HTTP span was not exported")
	}
	foundSQL := false
	for _, span := range spans {
		if strings.HasPrefix(span.Name, "sql.") && string(span.TraceId) == string(parent.TraceId) && string(span.ParentSpanId) == string(parent.SpanId) {
			foundSQL = true
		}
	}
	if !foundSQL {
		t.Fatal("no PostgreSQL span under HTTP span")
	}
	if strings.Contains(string(payload), "private-search-term") || strings.Contains(string(payload), "db.query.text") || strings.Contains(string(payload), "db.statement") {
		t.Fatal("OTLP payload contains prohibited data")
	}
}
