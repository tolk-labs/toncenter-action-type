package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tolk-labs/toncenter-action-type/internal/actions"
)

func TestGenerateSchemas(t *testing.T) {
	output := filepath.Join(t.TempDir(), "schemas")
	if err := generateSchemas(output); err != nil {
		t.Fatal(err)
	}

	files, err := os.ReadDir(output)
	if err != nil {
		t.Fatal(err)
	}

	if len(files) != 98 {
		t.Fatalf("got %d files, want 96 action schemas and two common schemas", len(files))
	}

	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(output, file.Name()))
		if err != nil {
			t.Fatal(err)
		}

		var schema struct {
			Version     string                     `json:"$schema"`
			Type        string                     `json:"type"`
			Definitions map[string]json.RawMessage `json:"$defs"`
		}

		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatalf("%s: %v", file.Name(), err)
		}

		if schema.Version == "" {
			t.Errorf("%s: missing JSON Schema version", file.Name())
		}

		_, definesOpcode := schema.Definitions["NullableOpcodeType"]
		if file.Name() == actions.CommonTypesSchemaFilename {
			if schema.Type != "" || !definesOpcode {
				t.Errorf("%s: expected shared type definitions", file.Name())
			}

			continue
		}

		if schema.Type != "object" || definesOpcode {
			t.Errorf("%s: expected an object schema with references to shared types", file.Name())
		}
	}

	for _, name := range []string{"extra_currency_transfer.schema.json", "ton_transfer.schema.json", "unknown.schema.json", actions.CommonSchemaFilename, actions.CommonTypesSchemaFilename} {
		if _, err := os.Stat(filepath.Join(output, name)); err != nil {
			t.Error(err)
		}
	}

	if _, err := os.Stat(filepath.Join(output, "coffee_mev_protect_failed_swap.schema.json")); !os.IsNotExist(err) {
		t.Errorf("unsupported action must not produce a schema, got %v", err)
	}
}

func TestGenerateSchemasOutputIsFile(t *testing.T) {
	output := filepath.Join(t.TempDir(), "schemas")
	if err := os.WriteFile(output, []byte("existing file"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := generateSchemas(output); err == nil {
		t.Fatal("expected an error when output is a file")
	}
}
