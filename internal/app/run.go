package app

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tolk-labs/toncenter-action-type/internal/actions"
)

func Run() error {
	output := flag.String("output", "schemas", "Directory for action JSON Schema files")
	flag.Parse()

	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}

	return generateSchemas(*output)
}

func generateSchemas(output string) error {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}

	if err := writeSchema(filepath.Join(output, actions.CommonSchemaFilename), actions.CommonSchema()); err != nil {
		return err
	}

	created := 0

	for _, name := range actions.List() {
		schema, err := actions.Schema(name)
		if errors.Is(err, actions.ErrUnsupportedAction) {
			fmt.Fprintf(os.Stderr, "Skipping %s: %v\n", name, err)

			continue
		}

		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		filename := filepath.Join(output, name+".schema.json")
		if err := writeSchema(filename, schema); err != nil {
			return err
		}

		created++
	}

	fmt.Printf("Created %d action schemas and %s in %s\n", created, actions.CommonSchemaFilename, output)

	return nil
}

func writeSchema(filename string, schema any) error {
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: %w", filename, err)
	}

	return os.WriteFile(filename, append(data, '\n'), 0o644)
}
