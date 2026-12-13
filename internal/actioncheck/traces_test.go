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
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTraceFixturesManifestOnly(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ton-index-worker", "ton-mch-engine", "goldens")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"fixtures":{
		"hFbFBeQ9VAFwAAkBtMW12x9717DagEwu6U22kGHN-oA=":{"group":"wallet","name":"On chain"},
		"S1UoXTW1Xn0GwZurMs51oJDDwZHlV7NZ3b5-PsrCnnw=":{"group":"wallet","name":"Local","note":"Local W5R1 execution with a test vector"},
		"CFl6PQXQyJ4FQFj9YsZwblnCg3m8Po9wuiBmrR4zGz4=":{"group":"wallet","name":"Synthetic","note":"synthetic: generated trace"}
	}}`
	if err := os.WriteFile(filepath.Join(dir, "fixtures.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	fixtures, err := loadTraceFixtures(root, "wallet")
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 1 || fixtures[0].ID != "hFbFBeQ9VAFwAAkBtMW12x9717DagEwu6U22kGHN-oA" {
		t.Fatalf("expected only the on-chain trace, got %+v", fixtures)
	}
}

func TestTraceFixturesLiveAndOffline(t *testing.T) {
	const (
		traceID     = "yP_Yos0hs4BFWKUhwJcyi-esSS1Ate5DPfb68dBeevc"
		yamlTraceID = "yP_Yos0hs4BFWKUhwJcyi+esSS1Ate5DPfb68dBeevc="
		apiTraceID  = "yP/Yos0hs4BFWKUhwJcyi+esSS1Ate5DPfb68dBeevc="
		otherTrace  = "CFl6PQXQyJ4FQFj9YsZwblnCg3m8Po9wuiBmrR4zGz4="
		exactAmount = "9007199254740993"
	)
	root := t.TempDir()
	files := map[string]string{
		"indexer/tests/test_cases/payments.yaml": fmt.Sprintf("cases:\n  YAML case:\n    trace-id: %s\n", yamlTraceID),
		"ton-index-worker/ton-mch-engine/goldens/fixtures.json": fmt.Sprintf(`{"fixtures":{
			%q:{"group":"payments","name":"Golden case"},
			%q:{"group":"different_group","name":"Other golden case"}
		}}`, apiTraceID, otherTrace),
	}
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	allFixtures, err := loadTraceFixtures(root, "")
	if err != nil || len(allFixtures) != 2 {
		t.Fatalf("expected two distinct traces from both sources, got %+v, %v", allFixtures, err)
	}

	cfg := TraceConfig{Config: testConfig(t, "sample", "alternate"), IndexerDir: root, Group: "payments"}
	cfg.Limit = 2
	const fullSchema = `{
		"type":"object",
		"properties":{
			"action_id":{"type":"string"}, "trace_id":{"type":"string"}, "type":{"const":"sample"},
			"details":{"type":"object","properties":{"amount":{"const":9007199254740993}},"required":["amount"]}
		},
		"required":["action_id","trace_id","type","details"],
		"additionalProperties":false
	}`
	if err := os.WriteFile(filepath.Join(cfg.SchemaDir, "sample.schema.json"), []byte(fullSchema), 0o644); err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		q := r.URL.Query()
		if q.Get("trace_id") != traceID || q.Get("limit") != "2" || q.Has("action_type") ||
			q.Get("include_accounts") != "true" || q.Get("include_transactions") != "true" ||
			!slices.Contains(q["supported_action_types"], "latest") || !slices.Contains(q["supported_action_types"], "tgbtc") {
			t.Errorf("unexpected trace query: %v", q)
		}
		switch r.URL.Path {
		case "/mainnet":
			if q.Has("cursor") {
				t.Errorf("unexpected cursor in Mainnet request: %v", q)
			}
			fmt.Fprint(w, `{"actions":[]}`)
			return
		case "/testnet":
		default:
			t.Errorf("unexpected endpoint: %q", r.URL.Path)
			http.Error(w, "bad endpoint", http.StatusNotFound)
			return
		}
		switch q.Get("cursor") {
		case "":
			fmt.Fprintf(w, `{"actions":[
				{"type":"sample","action_id":"one","trace_id":%q,"details":{"amount":%s}},
				{"type":"sample","action_id":"rounded","trace_id":%q,"details":{"amount":9007199254740992}}
			],"next_cursor":"page two"}`, apiTraceID, exactAmount, apiTraceID)
		case "page two":
			fmt.Fprintf(w, `{"actions":[
				{"type":"alternate","action_id":"two","trace_id":%q,"details":{"transfer":{"amount":%s}}},
				{"type":"unsupported","action_id":"missing","trace_id":%q,"details":{}}
			],"next_cursor":"page three"}`, apiTraceID, exactAmount, apiTraceID)
		case "page three":
			fmt.Fprintf(w, `{"actions":[
				{"type":"sample","action_id":"wrong-trace","trace_id":%q,"details":{"amount":%s}}
			]}`, otherTrace, exactAmount)
		default:
			t.Errorf("unexpected cursor: %q", q.Get("cursor"))
			http.Error(w, "bad cursor", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	cfg.Endpoint = server.URL + "/mainnet"
	cfg.TestnetEndpoint = server.URL + "/testnet"
	if err := RunTraces(t.Context(), cfg, &bytes.Buffer{}); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("live: got %v, want failed checks", err)
	}
	server.Close()
	if got := requests.Load(); got != 4 {
		t.Fatalf("got %d requests, want one Mainnet page and three Testnet pages", got)
	}

	live := readTraceReport(t, cfg.OutputDir, "report.json")
	want := traceSummary{CheckedTraces: 1, InvalidTraces: 1, Valid: 2, Invalid: 3, ValidByType: map[string]int{"sample": 1, "alternate": 1}}
	if !reflect.DeepEqual(live.Summary, want) {
		t.Fatalf("unexpected live summary: %+v", live.Summary)
	}
	result := live.Results[0]
	if !result.Testnet || result.Pages != 4 || !slices.Equal(result.Cases, []string{"payments / Golden case", "payments / YAML case"}) {
		t.Fatalf("missing Testnet pages or fixture labels: %+v", result)
	}
	for i, want := range []struct {
		index   int
		message string
	}{{1, "/details/amount"}, {3, "missing schema"}, {4, "received trace ID"}} {
		failure := result.Failures[i]
		if failure.Index != want.index || !strings.Contains(failure.Error, want.message) {
			t.Fatalf("unexpected failure: %+v", failure)
		}
	}

	cfg.Offline = true
	cfg.Limit = 1
	cfg.TestnetEndpoint = ""
	if err := RunTraces(context.Background(), cfg, &bytes.Buffer{}); !errors.Is(err, ErrChecksFailed) {
		t.Fatalf("offline: got %v, want failed checks", err)
	}
	offline := readTraceReport(t, cfg.OutputDir, "report-offline.json")
	if !offline.Offline || !reflect.DeepEqual(offline.Summary, live.Summary) || !reflect.DeepEqual(offline.Results, live.Results) {
		t.Fatalf("offline results differ: %+v", offline)
	}
}

func readTraceReport(t *testing.T, dir, name string) traceReport {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}

	var report traceReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return report
}
