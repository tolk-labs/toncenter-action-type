package actions

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/invopop/jsonschema"
)

func testGenerator(t *testing.T) *Generator {
	t.Helper()

	generator, err := NewGenerator()
	if err != nil {
		t.Fatal(err)
	}

	return generator
}

func TestSchemaTonTransfer(t *testing.T) {
	schema, err := testGenerator(t).Schema("ton_transfer")
	if err != nil {
		t.Fatal(err)
	}

	details := detailsSchema(t, schema)

	for _, name := range []string{"source", "destination", "value", "comment", "encrypted"} {
		if !slices.Contains(details.Required, name) {
			t.Errorf("%s must be required, even though it allows null", name)
		}
	}

	if slices.Contains(details.Required, "value_extra_currencies") {
		t.Error("omitempty field must not be required")
	}

	for name, sharedType := range map[string]string{
		"source":      "NullableAccountAddress",
		"destination": "NullableAccountAddress",
		"comment":     "NullableString",
		"value":       "NullableString",
		"encrypted":   "NullableBoolean",
	} {
		property, _ := details.Properties.Get(name)
		assertSharedType(t, property, sharedType)
	}

	extra, _ := details.Properties.Get("value_extra_currencies")
	assertNullable(t, extra, "object")
}

func TestSchemaCallContract(t *testing.T) {
	schema, err := testGenerator(t).Schema("call_contract")
	if err != nil {
		t.Fatal(err)
	}

	details := detailsSchema(t, schema)
	if len(details.Required) != 0 {
		t.Fatalf("all details fields have omitempty, got required %v", details.Required)
	}

	opcode, _ := details.Properties.Get("opcode")
	assertSharedType(t, opcode, "OpcodeType")
}

func TestSchemaNestedDetails(t *testing.T) {
	schema, err := testGenerator(t).Schema(actionTypeJettonSwap)
	if err != nil {
		t.Fatal(err)
	}

	transfer := schema.Definitions["ActionDetailsJettonSwapTransfer"]
	if transfer == nil {
		t.Fatal("missing nested transfer definition")
	}

	amount, _ := transfer.Properties.Get("amount")
	assertSharedType(t, amount, "NullableString")

	details, _ := schema.Properties.Get("details")
	if details == nil || len(details.OneOf) != 2 {
		t.Fatal("expected two jetton_swap details variants")
	}

	for _, variant := range details.OneOf {
		definition := schema.Definitions[strings.TrimPrefix(variant.Ref, "#/$defs/")]
		if definition == nil {
			t.Fatalf("unresolved details reference %q", variant.Ref)
		}

		peers, _ := definition.Properties.Get("peer_swaps")
		assertNullable(t, peers, "array")

		if ref := peers.AnyOf[0].Items.Ref; schema.Definitions[strings.TrimPrefix(ref, "#/$defs/")] == nil {
			t.Fatalf("unresolved peer swap reference %q", ref)
		}
	}
}

func TestSchemaAllActions(t *testing.T) {
	const unsupported = "coffee_mev_protect_failed_swap"
	generator := testGenerator(t)
	names := generator.List()
	if !slices.Contains(names, unsupported) {
		t.Fatalf("%s should still be listed by ton-indexer v1.3", unsupported)
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			schema, err := generator.Schema(name)
			if name == unsupported {
				if !errors.Is(err, ErrUnsupportedAction) || schema != nil {
					t.Fatalf("got schema %v and error %v, want no schema and ErrUnsupportedAction", schema, err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if schema.Type != "object" {
				t.Fatalf("expected an object schema, got %q", schema.Type)
			}

			typeProperty, _ := schema.Properties.Get("type")
			if typeProperty == nil || typeProperty.Const != name {
				t.Fatalf("expected type const %q, got %+v", name, typeProperty)
			}

			if len(schema.AllOf) != 1 || schema.AllOf[0].Ref != CommonSchemaFilename+"#/$defs/ActionBase" {
				t.Fatal("missing reference to shared Action base")
			}

			if _, err := json.Marshal(schema); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCommonSchema(t *testing.T) {
	schema := testGenerator(t).CommonSchema()
	base := schema.Definitions["ActionBase"]
	if base == nil {
		t.Fatal("missing ActionBase")
	}

	for _, name := range []string{"action_id", "trace_id", "start_lt", "end_lt", "transactions", "success", "finality"} {
		if _, ok := base.Properties.Get(name); !ok || !slices.Contains(base.Required, name) {
			t.Errorf("missing required common field %s", name)
		}
	}

	for _, name := range []string{"type", "details", "ancestor_type"} {
		if _, ok := base.Properties.Get(name); ok {
			t.Errorf("%s must not appear in the base", name)
		}
	}

	for _, name := range []string{"start_lt", "end_lt", "trace_end_lt", "finality"} {
		property, _ := base.Properties.Get(name)
		if property.Type != "string" {
			t.Errorf("%s must be encoded as a string", name)
		}
	}
}

func detailsSchema(t *testing.T, schema *jsonschema.Schema) *jsonschema.Schema {
	t.Helper()
	property, ok := schema.Properties.Get("details")
	if !ok {
		t.Fatal("missing details property")
	}

	details := schema.Definitions[strings.TrimPrefix(property.Ref, "#/$defs/")]
	if details == nil {
		t.Fatalf("missing details definition %q", property.Ref)
	}

	return details
}

func assertNullable(t *testing.T, schema *jsonschema.Schema, kind string) {
	t.Helper()
	if schema == nil || len(schema.AnyOf) != 2 || schema.AnyOf[0].Type != kind || schema.AnyOf[1].Type != "null" {
		t.Fatalf("expected %s or null, got %+v", kind, schema)
	}
}

func assertSharedType(t *testing.T, schema *jsonschema.Schema, name string) {
	t.Helper()
	ref := CommonTypesSchemaFilename + "#/$defs/" + name

	if schema == nil || schema.Ref != ref || schema.Type != "" || len(schema.AnyOf) != 0 {
		t.Fatalf("expected a reference to %s, got %+v", name, schema)
	}
}
