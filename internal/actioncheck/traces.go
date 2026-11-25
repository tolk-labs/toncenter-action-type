package actioncheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

type TraceConfig struct {
	Config
	IndexerDir      string
	Group           string
	TestnetEndpoint string
}

type traceResult struct {
	traceFixture
	Status      string         `json:"status"`
	Testnet     bool           `json:"testnet,omitempty"`
	Pages       int            `json:"pages"`
	Valid       int            `json:"valid"`
	Invalid     int            `json:"invalid"`
	ValidByType map[string]int `json:"valid_by_type,omitempty"`
	Error       string         `json:"error,omitempty"`
	Failures    []Failure      `json:"failures,omitempty"`
}

type traceSummary struct {
	CheckedTraces int            `json:"checked_traces"`
	PassedTraces  int            `json:"passed_traces"`
	InvalidTraces int            `json:"invalid_traces"`
	EmptyTraces   int            `json:"empty_traces"`
	ErrorTraces   int            `json:"error_traces"`
	Valid         int            `json:"valid"`
	Invalid       int            `json:"invalid"`
	ValidByType   map[string]int `json:"valid_by_type"`
}

type traceReport struct {
	StartedAt       time.Time     `json:"started_at"`
	FinishedAt      time.Time     `json:"finished_at,omitzero"`
	Endpoint        string        `json:"endpoint"`
	TestnetEndpoint string        `json:"testnet_endpoint,omitempty"`
	Offline         bool          `json:"offline"`
	Group           string        `json:"group,omitempty"`
	TraceCount      int           `json:"trace_count"`
	Summary         traceSummary  `json:"summary"`
	Results         []traceResult `json:"results"`
}

type traceChecker struct {
	client       *apiClient
	testnet      *url.URL
	responsesDir string
	offline      bool
	shortcuts    []string
	schemas      map[string]actionSchema
}

// RunTraces checks every Action returned for the selected ton-indexer traces.
func RunTraces(ctx context.Context, cfg TraceConfig, output io.Writer) error {
	client, err := newAPIClient(cfg.Config)
	if err != nil {
		return err
	}
	if cfg.TestnetEndpoint == "" && cfg.Endpoint == DefaultActionsEndpoint {
		cfg.TestnetEndpoint = testnetActionsEndpoint
	}
	var testnet *url.URL
	if cfg.TestnetEndpoint != "" {
		testnet, err = parseActionsEndpoint(cfg.TestnetEndpoint)
		if err != nil {
			return fmt.Errorf("testnet: %w", err)
		}
	}
	fixtures, err := loadTraceFixtures(cfg.IndexerDir, cfg.Group)
	if err != nil {
		return err
	}
	entries, err := loadSchemas(cfg.SchemaDir)
	if err != nil {
		return err
	}
	schemas := make(map[string]actionSchema, len(entries))
	for _, entry := range entries {
		schemas[entry.name] = entry
	}

	responsesDir := filepath.Join(cfg.OutputDir, "responses")
	if err := os.MkdirAll(responsesDir, 0o755); err != nil {
		return err
	}
	reportName := "report.json"
	if cfg.Offline {
		reportName = "report-offline.json"
	}
	reportPath := filepath.Join(cfg.OutputDir, reportName)
	report := traceReport{
		StartedAt: time.Now().UTC(), Endpoint: cfg.Endpoint, TestnetEndpoint: cfg.TestnetEndpoint, Offline: cfg.Offline,
		Group: cfg.Group, TraceCount: len(fixtures), Results: make([]traceResult, 0, len(fixtures)),
		Summary: traceSummary{ValidByType: make(map[string]int)},
	}
	if err := writeReport(reportPath, report); err != nil {
		return err
	}

	checker := traceChecker{
		client: client, testnet: testnet, responsesDir: responsesDir, offline: cfg.Offline,
		shortcuts: slices.Sorted(maps.Keys(models.ActionTypeShortcuts)), schemas: schemas,
	}
	for i, fixture := range fixtures {
		if err := ctx.Err(); err != nil {
			return err
		}
		result := traceResult{traceFixture: fixture, ValidByType: make(map[string]int)}
		err := checker.check(ctx, &result)
		switch {
		case err != nil:
			result.Status, result.Error = "error", err.Error()
			report.Summary.ErrorTraces++
		case result.Invalid > 0:
			result.Status = "invalid"
			report.Summary.InvalidTraces++
		case result.Valid == 0:
			result.Status = "empty"
			report.Summary.EmptyTraces++
		default:
			result.Status = "ok"
			report.Summary.PassedTraces++
		}
		report.Results = append(report.Results, result)
		report.Summary.CheckedTraces++
		report.Summary.Valid += result.Valid
		report.Summary.Invalid += result.Invalid
		for name, count := range result.ValidByType {
			report.Summary.ValidByType[name] += count
		}

		if i == len(fixtures)-1 && ctx.Err() == nil {
			report.FinishedAt = time.Now().UTC()
		}
		if err := writeReport(reportPath, report); err != nil {
			return err
		}

		fmt.Fprintf(output, "[%d/%d] %s: %s, %d valid, %d invalid", i+1, len(fixtures), fixture.ID, result.Status, result.Valid, result.Invalid)
		if result.Error != "" {
			fmt.Fprintf(output, " (%s)", result.Error)
		}
		fmt.Fprintln(output)
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	s := report.Summary
	fmt.Fprintf(output, "Checked %d traces: %d passed, %d invalid, %d empty, %d errors; actions: %d valid across %d types, %d invalid\nReport: %s\n",
		s.CheckedTraces, s.PassedTraces, s.InvalidTraces, s.EmptyTraces, s.ErrorTraces, s.Valid, len(s.ValidByType), s.Invalid, reportPath)
	if s.InvalidTraces+s.EmptyTraces+s.ErrorTraces > 0 {
		return ErrChecksFailed
	}
	return nil
}

func (c traceChecker) check(ctx context.Context, result *traceResult) error {
	path := filepath.Join(c.responsesDir, result.ID+".json")
	err := c.checkPages(ctx, c.client.endpoint, path, result)
	if err != nil || result.Valid+result.Invalid > 0 {
		return err
	}

	testnetPath := filepath.Join(c.responsesDir, result.ID+".testnet.json")
	if c.offline {
		if _, err := os.Lstat(testnetPath); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	} else if c.testnet == nil {
		return nil
	}
	result.Testnet = true
	if err := c.checkPages(ctx, c.testnet, testnetPath, result); err != nil {
		return fmt.Errorf("testnet: %w", err)
	}
	return nil
}

func (c traceChecker) checkPages(ctx context.Context, endpoint *url.URL, path string, result *traceResult) error {
	var responses []json.RawMessage
	pageLimit := c.client.limit
	if c.offline {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &responses); err != nil {
			return fmt.Errorf("decode saved pages: %w", err)
		}
		pageLimit = maxPageLimit
	}

	cursor := ""
	seenCursors := make(map[string]bool)
	for i := 0; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		var data []byte
		if c.offline {
			if i >= len(responses) {
				return fmt.Errorf("missing saved page %d", i+1)
			}
			data = responses[i]
		} else {
			var err error
			data, err = c.client.fetchTrace(ctx, endpoint, result.ID, cursor, c.shortcuts)
			if err != nil {
				return fmt.Errorf("page %d: %w", i+1, err)
			}
			responses = append(responses, data)
		}

		page, err := decodeActions(data, pageLimit)
		if err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}
		result.Pages++
		for _, raw := range page.Actions {
			result.checkAction(raw, c.schemas)
		}

		cursor = ""
		if len(page.NextCursor) != 0 {
			if err := json.Unmarshal(page.NextCursor, &cursor); err != nil {
				return fmt.Errorf("page %d next_cursor: %w", i+1, err)
			}
		}
		if cursor == "" {
			if c.offline && i+1 != len(responses) {
				return fmt.Errorf("unexpected pages after final saved page %d", i+1)
			}
			break
		}
		if seenCursors[cursor] {
			return fmt.Errorf("page %d repeated next_cursor", i+1)
		}
		seenCursors[cursor] = true
	}

	if c.offline {
		return nil
	}
	data, err := json.Marshal(responses)
	if err != nil {
		return fmt.Errorf("encode response pages: %w", err)
	}
	return writeAtomic(path, append(data, '\n'))
}

func (result *traceResult) checkAction(raw json.RawMessage, schemas map[string]actionSchema) {
	var action actionPayload
	err := json.Unmarshal(raw, &action)
	if err == nil {
		id, traceErr := normalizeTraceID(action.TraceID)
		entry, exists := schemas[action.Type]
		switch {
		case traceErr != nil:
			err = traceErr
		case id != result.ID:
			err = fmt.Errorf("received trace ID %q, expected %q", action.TraceID, result.ID)
		case !exists:
			err = fmt.Errorf("missing schema for action type %q", action.Type)
		default:
			err = action.validate(entry, raw)
		}
	}
	if err != nil {
		result.Failures = append(result.Failures, Failure{
			Index: result.Valid + result.Invalid, ActionID: action.ActionID,
			TraceID: action.TraceID, Type: action.Type, Error: err.Error(),
		})
		result.Invalid++
		return
	}
	result.Valid++
	result.ValidByType[action.Type]++
}
