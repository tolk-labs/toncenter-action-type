package actioncheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	var rateLimitedAttempts atomic.Int32
	var timeoutAttempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		name := q.Get("action_type")
		if q.Get("supported_action_types") != name || q.Get("limit") != "100" || q.Get("sort") != "desc" {
			t.Errorf("unexpected query: %v", q)
		}
		seqno := q.Get("mc_seqno")
		switch name {
		case "valid":
			if seqno != "123" && seqno != "456" {
				t.Errorf("unexpected block for %s: %q", name, seqno)
			}
		case "wrong_type":
			if seqno != "789" {
				t.Errorf("unexpected block for %s: %q", name, seqno)
			}
		default:
			if seqno != "" {
				t.Errorf("unexpected block for %s: %q", name, seqno)
			}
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

		case "rate_limited":
			rateLimitedAttempts.Add(1)
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)

		case "timeout":
			timeoutAttempts.Add(1)
			<-r.Context().Done()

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
	defer server.Close()

	cfg := testConfig(t, "empty", "error", "invalid", "rate_limited", "timeout", "valid", "wrong_type")
	cfg.Endpoint = server.URL
	cfg.APIKey = "test-secret"
	cfg.Blocks = map[string]BlockSet{
		"valid":      {Seqnos: []int32{123, 456}},
		"wrong_type": {Seqnos: []int32{789}},
	}
	var output bytes.Buffer
	if err := Run(context.Background(), cfg, &output); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("got %v, want failed checks", err)
	}

	server.Close()
	if got := rateLimitedAttempts.Load(); got != 1 {
		t.Fatalf("got %d attempts after HTTP 429, want 1", got)
	}

	if got := timeoutAttempts.Load(); got != 1 {
		t.Fatalf("got %d attempts after a timeout, want 1", got)
	}

	report := readReport(t, cfg.OutputDir, "report.json")
	if report.Summary != (Summary{CheckedTypes: 7, PassedTypes: 1, InvalidTypes: 2, EmptyTypes: 1, ErrorTypes: 3, Valid: 2, Invalid: 3}) {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}

	if report.FinishedAt.IsZero() || report.TypeCount != 7 {
		t.Fatalf("incomplete report: %+v", report)
	}

	if result := report.Results[4]; result.Type != "timeout" || result.Status != "error" || !strings.Contains(result.Error, "context deadline exceeded") {
		t.Fatalf("timeout was not reported: %+v", result)
	}

	invalid := report.Results[2]
	if !strings.Contains(invalid.Failures[0].Error, "/transfer/amount") || invalid.Failures[1].ActionID != "extra" || invalid.Failures[1].TraceID != "trace" {
		t.Fatalf("missing failure details: %+v", invalid.Failures)
	}

	if !strings.Contains(invalid.Failures[1].Error, "min_out_amount") {
		t.Fatalf("unknown field was lost: %+v", invalid.Failures[1])
	}

	valid := report.Results[5]
	if valid.Valid != 2 || len(valid.Blocks) != 2 || valid.Blocks[0].MCSeqno != 123 || valid.Blocks[1].MCSeqno != 456 {
		t.Fatalf("block results were not reported: %+v", valid)
	}
	if wrongType := report.Results[6]; wrongType.Failures[0].MCSeqno != 789 {
		t.Fatalf("failure block was not reported: %+v", wrongType)
	}
	for _, filename := range []string{"valid.123.json", "valid.456.json"} {
		saved, err := os.ReadFile(filepath.Join(cfg.OutputDir, filename))
		if err != nil || !bytes.Contains(saved, []byte("9007199254740993")) {
			t.Fatalf("raw response %s not preserved: %s, %v", filename, saved, err)
		}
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

func TestRunSkipsDerivedActionFilters(t *testing.T) {
	cfg := testConfig(t, "sample", "extra_currency_transfer")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name := r.URL.Query().Get("action_type"); name != "sample" {
			t.Errorf("unexpected action filter: %s", name)
		}

		w.Write([]byte(`{"actions":[{"action_id":"ok","type":"sample","details":{"transfer":{"amount":9007199254740993}}}]}`))
	}))
	defer server.Close()

	cfg.Endpoint = server.URL
	if err := Run(context.Background(), cfg, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	report := readReport(t, cfg.OutputDir, "report.json")
	if report.TypeCount != 1 || report.Summary.Valid != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestRunOfflineChecksDerivedActionWhenSaved(t *testing.T) {
	cfg := testConfig(t, "sample", "extra_currency_transfer")
	cfg.Offline = true
	writeResponse := func(name, amount string) {
		t.Helper()
		data := fmt.Sprintf(`{"actions":[{"action_id":"id","type":%q,"details":{"transfer":{"amount":%s}}}]}`, name, amount)
		if err := os.WriteFile(filepath.Join(cfg.OutputDir, name+".json"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeResponse("sample", "9007199254740993")
	if err := Run(t.Context(), cfg, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	report := readReport(t, cfg.OutputDir, "report-offline.json")
	if report.TypeCount != 1 || report.Summary.Valid != 1 {
		t.Fatalf("unexpected report with only directly queryable snapshots: %+v", report)
	}

	writeResponse("extra_currency_transfer", "9007199254740992")
	if err := Run(t.Context(), cfg, &bytes.Buffer{}); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("got %v, want failed checks for invalid extra currency response", err)
	}
	report = readReport(t, cfg.OutputDir, "report-offline.json")
	if report.TypeCount != 2 || report.Summary.Valid != 1 || report.Summary.Invalid != 1 {
		t.Fatalf("unexpected report with a saved derived action: %+v", report)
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

func TestRunRetries(t *testing.T) {
	for _, test := range []struct {
		name     string
		attempts int
		wantErr  error
	}{
		{"limit reached", 2, ErrChecksFailed},
		{"recovers", 3, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch attempts.Add(1) {
				case 1:
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(http.StatusTooManyRequests)

				case 2:
					w.WriteHeader(http.StatusServiceUnavailable)

				default:
					w.Write([]byte(`{"actions":[{"action_id":"ok","type":"sample","details":{"transfer":{"amount":9007199254740993}}}]}`))
				}
			}))
			defer server.Close()

			cfg := testConfig(t, "sample")
			cfg.Endpoint = server.URL
			cfg.Attempts = test.attempts
			if err := Run(context.Background(), cfg, &bytes.Buffer{}); !errors.Is(err, test.wantErr) {
				t.Fatalf("got %v, want %v", err, test.wantErr)
			}

			if got := int(attempts.Load()); got != test.attempts {
				t.Fatalf("got %d attempts, want %d", got, test.attempts)
			}
		})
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

func TestCancellationDuringRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
	}))
	defer server.Close()
	cfg := testConfig(t, "sample")
	cfg.Endpoint = server.URL
	cfg.Attempts = 3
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

	cfg := testConfig(t, "sample")
	cfg.Attempts = 0
	if err := Run(context.Background(), cfg, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted zero attempts")
	}

	cfg = testConfig(t)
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

	return Config{
		SchemaDir: dir,
		OutputDir: t.TempDir(),
		Endpoint:  "http://127.0.0.1:1/actions",
		Limit:     100,
		Timeout:   time.Second,
		Attempts:  1,
	}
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
