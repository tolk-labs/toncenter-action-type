package app

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/invopop/jsonschema"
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
	type actionSchema struct {
		name   string
		schema *jsonschema.Schema
	}

	generator, err := actions.NewGenerator()
	if err != nil {
		return err
	}

	names := generator.List()
	schemas := make([]actionSchema, 0, len(names))

	for _, name := range names {
		schema, err := generator.Schema(name)
		if errors.Is(err, actions.ErrUnsupportedAction) {
			fmt.Fprintf(os.Stderr, "Skipping %s: %v\n", name, err)

			continue
		}

		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		schemas = append(schemas, actionSchema{name, schema})
	}

	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}

	if err := writeSchema(filepath.Join(output, actions.CommonTypesSchemaFilename), generator.CommonTypesSchema()); err != nil {
		return err
	}

	if err := writeSchema(filepath.Join(output, actions.CommonSchemaFilename), generator.CommonSchema()); err != nil {
		return err
	}

	for _, entry := range schemas {
		filename := filepath.Join(output, entry.name+".schema.json")
		if err := writeSchema(filename, entry.schema); err != nil {
			return err
		}
	}

	fmt.Printf("Created %d action schemas, %s and %s in %s\n",
		len(schemas), actions.CommonSchemaFilename, actions.CommonTypesSchemaFilename, output)

	return nil
}

func writeSchema(filename string, schema any) error {
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: %w", filename, err)
	}

	return os.WriteFile(filename, append(data, '\n'), 0o644)
}
