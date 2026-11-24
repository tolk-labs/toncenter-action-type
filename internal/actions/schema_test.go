package actions

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/invopop/jsonschema"
)

func TestSchemaTonTransfer(t *testing.T) {
	schema, err := Schema("ton_transfer")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"source", "destination", "value", "comment", "encrypted"} {
		if !slices.Contains(schema.Required, name) {
			t.Errorf("%s must be required, even though it allows null", name)
		}
	}

	if slices.Contains(schema.Required, "value_extra_currencies") {
		t.Error("omitempty field must not be required")
	}

	comment, _ := schema.Properties.Get("comment")
	assertNullable(t, comment, "string")

	encrypted, _ := schema.Properties.Get("encrypted")
	assertNullable(t, encrypted, "boolean")

	extra, _ := schema.Properties.Get("value_extra_currencies")
	assertNullable(t, extra, "object")
}

func TestSchemaCallContract(t *testing.T) {
	schema, err := Schema("call_contract")
	if err != nil {
		t.Fatal(err)
	}

	if len(schema.Required) != 0 {
		t.Fatalf("all fields have omitempty, got required %v", schema.Required)
	}

	opcode, _ := schema.Properties.Get("opcode")
	assertNullable(t, opcode, "string") // OpcodeType is int64 in Go, but a string in JSON.
}

func TestSchemaNestedDetails(t *testing.T) {
	schema, err := Schema("jetton_swap")
	if err != nil {
		t.Fatal(err)
	}

	transfer := schema.Definitions["ActionDetailsJettonSwapTransfer"]
	if transfer == nil {
		t.Fatal("missing nested transfer definition")
	}

	amount, _ := transfer.Properties.Get("amount")
	assertNullable(t, amount, "string")

	peers, _ := schema.Properties.Get("peer_swaps")
	assertNullable(t, peers, "array")

	if ref := peers.AnyOf[0].Items.Ref; schema.Definitions[ref[len("#/$defs/"):]] == nil {
		t.Fatalf("unresolved peer swap reference %q", ref)
	}
}

func TestSchemaAllActions(t *testing.T) {
	for _, name := range List() {
		t.Run(name, func(t *testing.T) {
			schema, err := Schema(name)
			if name == "coffee_mev_protect_failed_swap" {
				if err == nil || schema != nil {
					t.Fatal("unsupported action must return an error and no schema")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if schema.Type != "object" {
				t.Fatalf("expected an object schema, got %q", schema.Type)
			}
			if _, err := json.Marshal(schema); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func assertNullable(t *testing.T, schema *jsonschema.Schema, kind string) {
	t.Helper()
	if schema == nil || len(schema.AnyOf) != 2 || schema.AnyOf[0].Type != kind || schema.AnyOf[1].Type != "null" {
		t.Fatalf("expected %s or null, got %+v", kind, schema)
	}
}
