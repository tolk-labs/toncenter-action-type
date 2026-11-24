package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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

	if len(files) != 95 {
		t.Fatalf("got %d files, want 94 action schemas and one common schema", len(files))
	}

	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(output, file.Name()))
		if err != nil {
			t.Fatal(err)
		}

		var schema struct {
			Version string `json:"$schema"`
			Type    string `json:"type"`
		}

		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatalf("%s: %v", file.Name(), err)
		}

		if schema.Type != "object" || schema.Version == "" {
			t.Errorf("%s: expected an object JSON Schema", file.Name())
		}
	}

	for _, name := range []string{"ton_transfer", "unknown", "common"} {
		if _, err := os.Stat(filepath.Join(output, name+".schema.json")); err != nil {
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
