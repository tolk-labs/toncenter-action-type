package actioncheck

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
	"go.yaml.in/yaml/v4"
)

type traceFixture struct {
	ID    string   `json:"trace_id"`
	Cases []string `json:"cases"`
}

var base64Replacer = strings.NewReplacer("-", "+", "_", "/")

func loadTraceFixtures(indexerDir, group string) ([]traceFixture, error) {
	cases := map[string][]string{}
	add := func(traceID, group, name string) error {
		id, err := normalizeTraceID(traceID)
		if err != nil {
			return fmt.Errorf("%s / %s: %w", group, name, err)
		}

		label := group + " / " + name
		if !slices.Contains(cases[id], label) {
			cases[id] = append(cases[id], label)
		}
		return nil
	}

	// Older ton-indexer checkouts also provide classifier cases in YAML.
	casesDir := filepath.Join(indexerDir, "indexer", "tests", "test_cases")
	files, err := os.ReadDir(casesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read classifier cases: %w", err)
	}

	for _, file := range files {
		caseGroup, isYAML := strings.CutSuffix(file.Name(), ".yaml")
		if file.IsDir() || !isYAML || (group != "" && group != caseGroup) {
			continue
		}

		path := filepath.Join(casesDir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		var suite struct {
			Cases map[string]struct {
				TraceID string `yaml:"trace-id"`
			} `yaml:"cases"`
		}
		if err := yaml.Unmarshal(data, &suite); err != nil {
			return nil, fmt.Errorf("decode classifier cases %s: %w", path, err)
		}
		if len(suite.Cases) == 0 {
			return nil, fmt.Errorf("no cases in %s", path)
		}
		for name, fixture := range suite.Cases {
			if err := add(fixture.TraceID, caseGroup, name); err != nil {
				return nil, err
			}
		}
	}

	manifestPath := filepath.Join(indexerDir, "ton-index-worker", "ton-mch-engine", "goldens", "fixtures.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read golden fixtures: %w", err)
	}

	var manifest struct {
		Fixtures map[string]struct {
			Group string `json:"group"`
			Name  string `json:"name"`
			Note  string `json:"note"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("decode golden fixtures %s: %w", manifestPath, err)
	}
	if manifest.Fixtures == nil {
		return nil, fmt.Errorf("missing fixtures in %s", manifestPath)
	}
	for traceID, fixture := range manifest.Fixtures {
		if group != "" && group != fixture.Group {
			continue
		}
		// Generated and locally executed traces cannot be queried on either network.
		if strings.HasPrefix(fixture.Note, "synthetic:") || strings.HasPrefix(fixture.Note, "Local W5R1 execution") {
			continue
		}
		if err := add(traceID, fixture.Group, fixture.Name); err != nil {
			return nil, err
		}
	}

	if len(cases) == 0 {
		return nil, fmt.Errorf("no trace fixtures in %s for group %q", indexerDir, group)
	}

	fixtures := make([]traceFixture, 0, len(cases))
	for _, id := range slices.Sorted(maps.Keys(cases)) {
		slices.Sort(cases[id])
		fixtures = append(fixtures, traceFixture{ID: id, Cases: cases[id]})
	}
	return fixtures, nil
}

func normalizeTraceID(id string) (string, error) {
	// Some upstream fixtures mix the standard and URL-safe Base64 alphabets.
	hash, err := models.ParseHashBytes(base64Replacer.Replace(id))
	if err != nil {
		return "", fmt.Errorf("invalid trace ID %q: %w", id, err)
	}
	return base64.RawURLEncoding.EncodeToString(hash), nil
}
