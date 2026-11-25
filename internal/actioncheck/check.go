package actioncheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/tolk-labs/toncenter-action-type/internal/actions"
)

var ErrChecksFailed = errors.New("action checks failed")

type Config struct {
	SchemaDir string
	OutputDir string
	Endpoint  string
	Limit     int
	Interval  time.Duration
	Timeout   time.Duration
	Attempts  int
	APIKey    string
	Offline   bool
	Blocks    map[string]BlockSet
}

type BlockSet struct {
	Seqnos  []int32
	Testnet bool
}

type Failure struct {
	Index    int    `json:"index"`
	MCSeqno  int32  `json:"mc_seqno,omitempty"`
	ActionID string `json:"action_id,omitempty"`
	TraceID  string `json:"trace_id,omitempty"`
	Type     string `json:"type,omitempty"`
	Error    string `json:"error"`
}

type BlockResult struct {
	MCSeqno int32  `json:"mc_seqno"`
	Testnet bool   `json:"testnet,omitempty"`
	Status  string `json:"status"`
	Count   int    `json:"count"`
	Error   string `json:"error,omitempty"`
}

type Result struct {
	Type     string        `json:"type"`
	Status   string        `json:"status"`
	Count    int           `json:"count"`
	Valid    int           `json:"valid"`
	Invalid  int           `json:"invalid"`
	Error    string        `json:"error,omitempty"`
	Failures []Failure     `json:"failures,omitempty"`
	Blocks   []BlockResult `json:"blocks,omitempty"`
}

type Summary struct {
	CheckedTypes int `json:"checked_types"`
	PassedTypes  int `json:"passed_types"`
	InvalidTypes int `json:"invalid_types"`
	EmptyTypes   int `json:"empty_types"`
	ErrorTypes   int `json:"error_types"`
	Valid        int `json:"valid"`
	Invalid      int `json:"invalid"`
}

type Report struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
	Endpoint   string    `json:"endpoint"`
	Limit      int       `json:"limit"`
	Offline    bool      `json:"offline"`
	TypeCount  int       `json:"type_count"`
	Summary    Summary   `json:"summary"`
	Results    []Result  `json:"results"`
}

type actionSchema struct {
	name   string
	schema *jsonschema.Schema
}

// Run checks recent actions or one page per configured block, preserving responses.
// Empty results and API errors fail the run without stopping the remaining checks.
func Run(ctx context.Context, cfg Config, output io.Writer) error {
	client, err := newAPIClient(cfg)
	if err != nil {
		return err
	}

	schemas, err := loadSchemas(cfg.SchemaDir)
	if err != nil {
		return err
	}

	derivedTypes, err := actions.DerivedActionTypes()
	if err != nil {
		return err
	}
	schemas = slices.DeleteFunc(schemas, func(entry actionSchema) bool {
		if !slices.Contains(derivedTypes, entry.name) {
			return false
		}
		if !cfg.Offline {
			return true
		}
		if len(cfg.Blocks[entry.name].Seqnos) > 0 {
			return false
		}
		_, err := os.Lstat(filepath.Join(cfg.OutputDir, responseFilename(entry.name, 0, false)))
		return errors.Is(err, os.ErrNotExist)
	})
	if len(schemas) == 0 {
		if cfg.Offline {
			return fmt.Errorf("no actions to check in %s", cfg.OutputDir)
		}
		return fmt.Errorf("no schemas for directly queryable actions in %s", cfg.SchemaDir)
	}

	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return err
	}

	report := Report{
		StartedAt: time.Now().UTC(), Endpoint: cfg.Endpoint, Limit: cfg.Limit,
		Offline: cfg.Offline, TypeCount: len(schemas), Results: make([]Result, 0, len(schemas)),
	}

	reportName := "report.json"
	if cfg.Offline {
		reportName = "report-offline.json"
	}

	reportPath := filepath.Join(cfg.OutputDir, reportName)
	if err := writeReport(reportPath, report); err != nil {
		return err
	}

	for i, entry := range schemas {
		if err := ctx.Err(); err != nil {
			return err
		}

		result, err := checkType(ctx, cfg, client, entry)
		if err != nil {
			return err
		}

		report.Results = append(report.Results, result)
		report.Summary.CheckedTypes++
		report.Summary.Valid += result.Valid
		report.Summary.Invalid += result.Invalid

		switch result.Status {
		case "ok":
			report.Summary.PassedTypes++

		case "invalid":
			report.Summary.InvalidTypes++

		case "empty":
			report.Summary.EmptyTypes++

		case "error":
			report.Summary.ErrorTypes++
		}

		if i == len(schemas)-1 && ctx.Err() == nil {
			report.FinishedAt = time.Now().UTC()
		}

		if err := writeReport(reportPath, report); err != nil {
			return err
		}

		fmt.Fprintf(output, "[%d/%d] %s: %s, %d valid, %d invalid", i+1, len(schemas), entry.name, result.Status, result.Valid, result.Invalid)
		if result.Error != "" {
			fmt.Fprintf(output, " (%s)", result.Error)
		}

		fmt.Fprintln(output)
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	s := report.Summary
	fmt.Fprintf(output, "Checked %d types: %d passed, %d invalid, %d empty, %d errors; actions: %d valid, %d invalid\nReport: %s\n",
		s.CheckedTypes, s.PassedTypes, s.InvalidTypes, s.EmptyTypes, s.ErrorTypes, s.Valid, s.Invalid, reportPath)
	if s.InvalidTypes+s.EmptyTypes+s.ErrorTypes > 0 {
		return ErrChecksFailed
	}

	return nil
}

func checkType(ctx context.Context, cfg Config, client *apiClient, entry actionSchema) (Result, error) {
	blocks := cfg.Blocks[entry.name]
	if len(blocks.Seqnos) == 0 {
		return checkPage(ctx, cfg, client, entry, 0, false)
	}

	result := Result{Type: entry.name, Status: "ok"}
	for _, seqno := range blocks.Seqnos {
		page, err := checkPage(ctx, cfg, client, entry, seqno, blocks.Testnet)
		if err != nil {
			return Result{}, err
		}

		result.Count += page.Count
		result.Valid += page.Valid
		result.Invalid += page.Invalid
		for _, failure := range page.Failures {
			failure.MCSeqno = seqno
			result.Failures = append(result.Failures, failure)
		}
		result.Blocks = append(result.Blocks, BlockResult{
			MCSeqno: seqno, Testnet: blocks.Testnet, Status: page.Status, Count: page.Count, Error: page.Error,
		})

		switch page.Status {
		case "error":
			result.Status = "error"
			if result.Error == "" {
				result.Error = fmt.Sprintf("mc_seqno %d: %s", seqno, page.Error)
			}
		case "invalid":
			if result.Status != "error" {
				result.Status = "invalid"
			}
		case "empty":
			if result.Status == "ok" {
				result.Status = "empty"
			}
		}

		if ctx.Err() != nil {
			break
		}
	}

	return result, nil
}

func responseFilename(name string, seqno int32, testnet bool) string {
	if testnet {
		return fmt.Sprintf("%s.testnet.%d.json", name, seqno)
	}
	if seqno != 0 {
		return fmt.Sprintf("%s.%d.json", name, seqno)
	}
	return name + ".json"
}

func checkPage(ctx context.Context, cfg Config, client *apiClient, entry actionSchema, seqno int32, testnet bool) (Result, error) {
	filename := responseFilename(entry.name, seqno, testnet)
	path := filepath.Join(cfg.OutputDir, filename)

	var data []byte
	var err error
	if cfg.Offline {
		data, err = os.ReadFile(path)
	} else {
		data, err = client.fetch(ctx, entry.name, seqno, testnet)
		if err == nil {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return Result{}, fmt.Errorf("save %s response: %w", filename, err)
			}
		}
	}

	if err != nil {
		return Result{Type: entry.name, Status: "error", Error: err.Error()}, nil
	}

	return validate(entry, data, cfg.Limit), nil
}

func loadSchemas(dir string) ([]actionSchema, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	compiler := jsonschema.NewCompiler()
	var schemas []actionSchema

	for _, entry := range entries {
		const suffix = ".schema.json"
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, suffix) {
			continue
		}

		switch name {
		case actions.CommonSchemaFilename, actions.CommonTypesSchemaFilename:
			continue
		}

		path, err := filepath.Abs(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}

		schema, err := compiler.Compile(path)
		if err != nil {
			return nil, fmt.Errorf("compile %s: %w", name, err)
		}

		schemas = append(schemas, actionSchema{strings.TrimSuffix(name, suffix), schema})
	}

	if len(schemas) == 0 {
		return nil, fmt.Errorf("no *.schema.json files in %s; generate schemas first with make run", dir)
	}

	return schemas, nil
}

type actionsResponse struct {
	Actions    []json.RawMessage `json:"actions"`
	NextCursor json.RawMessage   `json:"next_cursor"`
}

func decodeActions(data []byte, limit int) (actionsResponse, error) {
	var response actionsResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return actionsResponse{}, fmt.Errorf("decode response: %w", err)
	}

	if response.Actions == nil {
		return response, errors.New("response must contain an actions array")
	}

	if len(response.Actions) > limit {
		return response, fmt.Errorf("received %d actions, exceeding limit %d", len(response.Actions), limit)
	}

	return response, nil
}

type actionPayload struct {
	ActionID string          `json:"action_id"`
	TraceID  string          `json:"trace_id"`
	Type     string          `json:"type"`
	Details  json.RawMessage `json:"details"`
}

func (action actionPayload) validate(entry actionSchema, raw json.RawMessage) error {
	if action.ActionID == "" {
		return errors.New("missing action_id")
	}

	// Keep support for older details-only schemas as well as complete Actions.
	instance := action.Details
	if entry.schema.Properties["details"] != nil {
		instance = raw
	}

	// UnmarshalJSON preserves json.Number and unknown properties.
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(instance))
	if err != nil {
		return err
	}

	return entry.schema.Validate(value)
}

func validate(entry actionSchema, data []byte, limit int) Result {
	response, err := decodeActions(data, limit)
	result := Result{Type: entry.name, Status: "error", Count: len(response.Actions)}
	if err != nil {
		result.Error = err.Error()
		return result
	}

	result.Status = "empty"
	if result.Count == 0 {
		return result
	}

	result.Status = "ok"

	for i, raw := range response.Actions {
		var action actionPayload
		err := json.Unmarshal(raw, &action)
		if err == nil && action.Type != entry.name {
			err = fmt.Errorf("received type %q, expected %q", action.Type, entry.name)
		}

		if err == nil {
			err = action.validate(entry, raw)
		}

		if err != nil {
			result.Status = "invalid"
			result.Invalid++
			result.Failures = append(result.Failures, Failure{
				Index: i, ActionID: action.ActionID, TraceID: action.TraceID, Error: err.Error(),
			})
		} else {
			result.Valid++
		}
	}

	return result
}

func writeReport(path string, report any) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}

	return writeAtomic(path, append(data, '\n'))
}

func writeAtomic(path string, data []byte) error {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	temp := filepath.Join(dir, filepath.Base(path))
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return err
	}

	return os.Rename(temp, path)
}
