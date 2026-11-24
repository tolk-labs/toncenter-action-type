package actioncheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testSchema = `{
	"$schema": "https://json-schema.org/draft/2020-12/schema",
	"type": "object",
	"properties": {"transfer": {"$ref": "#/$defs/transfer"}},
	"required": ["transfer"],
	"additionalProperties": false,
	"$defs": {"transfer": {
		"type": "object",
		"properties": {"amount": {"const": 9007199254740993}},
		"required": ["amount"],
		"additionalProperties": false
	}}
}`

func TestRunLiveAndOffline(t *testing.T) {
	var retryAttempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		name := q.Get("action_type")
		if q.Get("supported_action_types") != name || q.Get("limit") != "100" || q.Get("sort") != "desc" {
			t.Errorf("unexpected query: %v", q)
		}

		if r.Header.Get("X-API-Key") != "test-secret" {
			t.Error("missing API key header")
		}

		switch name {
		case "empty":
			w.Write([]byte(`{"actions":[]}`))

		case "error":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":"unsupported"}`))

		case "retry":
			switch retryAttempts.Add(1) {
			case 1:
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return

			case 2:
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			fallthrough

		case "valid":
			w.Write([]byte(`{"actions":[{"action_id":"ok","trace_id":"trace","type":"` + name + `","details":{"transfer":{"amount":9007199254740993}}}]}`))

		case "invalid":
			w.Write([]byte(`{"actions":[
				{"action_id":"rounded","type":"invalid","details":{"transfer":{"amount":9007199254740992}}},
				{"action_id":"extra","trace_id":"trace","type":"invalid","details":{"transfer":{"amount":9007199254740993},"min_out_amount":"1"}}
			]}`))

		case "wrong_type":
			w.Write([]byte(`{"actions":[{"action_id":"wrong","type":"valid","details":{"transfer":{"amount":9007199254740993}}}]}`))

		default:
			t.Errorf("unexpected type: %q", name)
		}
	}))
	cfg := testConfig(t, "empty", "error", "invalid", "retry", "valid", "wrong_type")
	cfg.Endpoint = server.URL
	cfg.APIKey = "test-secret"
	var output bytes.Buffer
	if err := Run(context.Background(), cfg, &output); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("got %v, want failed checks", err)
	}

	server.Close()
	if got := retryAttempts.Load(); got != 3 {
		t.Fatalf("got %d retry attempts, want 3", got)
	}

	report := readReport(t, cfg.OutputDir, "report.json")
	if report.Summary != (Summary{CheckedTypes: 6, PassedTypes: 2, InvalidTypes: 2, EmptyTypes: 1, ErrorTypes: 1, Valid: 2, Invalid: 3}) {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}

	if report.FinishedAt.IsZero() || report.TypeCount != 6 {
		t.Fatalf("incomplete report: %+v", report)
	}

	invalid := report.Results[2]
	if !strings.Contains(invalid.Failures[0].Error, "/transfer/amount") || invalid.Failures[1].ActionID != "extra" || invalid.Failures[1].TraceID != "trace" {
		t.Fatalf("missing failure details: %+v", invalid.Failures)
	}

	if !strings.Contains(invalid.Failures[1].Error, "min_out_amount") {
		t.Fatalf("unknown field was lost: %+v", invalid.Failures[1])
	}

	saved, err := os.ReadFile(filepath.Join(cfg.OutputDir, "valid.json"))
	if err != nil || !bytes.Contains(saved, []byte("9007199254740993")) {
		t.Fatalf("raw response not preserved: %s, %v", saved, err)
	}

	cfg.Offline = true
	// The server is closed: offline validation must only read saved responses.
	if err := Run(context.Background(), cfg, &output); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("offline: got %v, want failed checks", err)
	}

	offline := readReport(t, cfg.OutputDir, "report-offline.json")
	if !offline.Offline || offline.Summary != report.Summary {
		t.Fatalf("offline results differ: %+v", offline)
	}
}

func TestMalformedResponses(t *testing.T) {
	cfg := testConfig(t, "sample")
	schemas, err := loadSchemas(cfg.SchemaDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, body := range []string{`{`, `null`, `{}`, `{"actions":null}`, `{"actions":{}}`} {
		t.Run(body, func(t *testing.T) {
			result := validate(schemas[0], []byte(body), 1000)
			if result.Status != "error" || result.Error == "" {
				t.Fatalf("malformed response accepted: %+v", result)
			}
		})
	}

	for _, action := range []string{
		`null`,
		`{"action_id":"id","type":"sample"}`,
		`{"action_id":"id","type":"sample","details":null}`,
		`{"action_id":"id","type":"sample","details":{}}`,
	} {
		result := validate(schemas[0], []byte(`{"actions":[`+action+`]}`), 1000)
		if result.Status != "invalid" || result.Invalid != 1 {
			t.Fatalf("malformed action accepted: %s: %+v", action, result)
		}
	}
}

func TestRunFullActionSchemas(t *testing.T) {
	cfg := testConfig(t, "sample")
	cfg.Offline = true
	files := map[string]string{
		"common_types.schema.json": `{"$defs":{"LogicalTime":{"type":"string"}}}`,
		"common.schema.json": `{"$defs":{"Base":{
			"type":"object","properties":{
				"action_id":{"type":"string"},
				"start_lt":{"$ref":"common_types.schema.json#/$defs/LogicalTime"}
			},
			"required":["action_id","start_lt"]
		}}}`,
		"sample.schema.json": `{
			"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object",
			"allOf":[{"$ref":"common.schema.json#/$defs/Base"}],
			"properties":{"type":{"const":"sample"},"details":{"type":"object"}},
			"required":["type","details"],"unevaluatedProperties":false
		}`,
	}

	for name, data := range files {
		if err := os.WriteFile(filepath.Join(cfg.SchemaDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	response := `{"actions":[
		{"action_id":"ok","type":"sample","start_lt":"42","details":{}},
		{"action_id":"invalid","type":"sample","start_lt":42,"details":{}}
	]}`
	if err := os.WriteFile(filepath.Join(cfg.OutputDir, "sample.json"), []byte(response), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Run(context.Background(), cfg, &bytes.Buffer{}); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("got %v, want failed checks", err)
	}

	report := readReport(t, cfg.OutputDir, "report-offline.json")
	if report.TypeCount != 1 || report.Summary.Valid != 1 || report.Summary.Invalid != 1 {
		t.Fatalf("common schemas must be skipped and complete Actions validated: %+v", report)
	}

	if !strings.Contains(report.Results[0].Failures[0].Error, "/start_lt") {
		t.Fatalf("common field error was not reported: %+v", report.Results[0])
	}
}

func TestCancellationDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		cancel()
	}))
	defer server.Close()
	cfg := testConfig(t, "sample")
	cfg.Endpoint = server.URL
	if err := Run(ctx, cfg, &bytes.Buffer{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestRejectInvalidSetup(t *testing.T) {
	for _, limit := range []int{0, 1001} {
		cfg := testConfig(t, "sample")
		cfg.Limit = limit
		if err := Run(context.Background(), cfg, &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted limit %d", limit)
		}
	}

	cfg := testConfig(t)
	if err := Run(context.Background(), cfg, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted empty schema directory")
	}

	if err := os.WriteFile(filepath.Join(cfg.SchemaDir, "bad.schema.json"), []byte(`{"type":"invalid"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Run(context.Background(), cfg, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "compile bad.schema.json") {
		t.Fatalf("accepted invalid schema: %v", err)
	}
}

func testConfig(t *testing.T, names ...string) Config {
	t.Helper()
	dir := t.TempDir()

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name+".schema.json"), []byte(testSchema), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return Config{SchemaDir: dir, OutputDir: t.TempDir(), Endpoint: "http://127.0.0.1:1/actions", Limit: 100, Timeout: time.Second}
}

func readReport(t *testing.T, dir, name string) Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}

	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}

	return report
}
