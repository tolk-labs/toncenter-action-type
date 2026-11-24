package actions

import (
	"encoding/json"
	"errors"
	"testing"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
	"github.com/toncenter/ton-indexer/ton-index-go/index/parse"
)

const schemaURL = "https://schemas.example.test/"

func TestValidateAllActions(t *testing.T) {
	compiler := newSchemaCompiler(t)

	for _, name := range List() {
		t.Run(name, func(t *testing.T) {
			schema, err := Schema(name)
			if errors.Is(err, ErrUnsupportedAction) {
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			url := schemaURL + name + ".schema.json"
			if err := compiler.AddResource(url, jsonValue(t, schema)); err != nil {
				t.Fatal(err)
			}

			compiled, err := compiler.Compile(url)
			if err != nil {
				t.Fatal(err)
			}

			action, err := parse.ParseRawAction(&models.RawAction{Type: name})
			if err != nil {
				t.Fatal(err)
			}

			if err := compiled.Validate(jsonValue(t, action)); err != nil {
				t.Fatalf("serialized Action does not match its schema: %v", err)
			}
		})
	}
}

func TestValidateActionFields(t *testing.T) {
	compiled := compileAction(t, "ton_transfer")
	address := models.AccountAddress("0:0000000000000000000000000000000000000000000000000000000000000000")
	value := "12345678901234567890"
	action := &models.Action{
		Type: "ton_transfer", ActionId: "hash", StartLt: 1234567890123456789,
		Finality: models.FinalityStateConfirmed,
		Details:  &models.ActionDetailsTonTransfer{Source: &address, Value: &value},
		Accounts: []models.AccountAddress{address},
		Transactions: []*models.Transaction{{
			Account: address, Lt: 1234567890123456789, Finality: models.FinalityStateFinalized,
			InMsg: &models.Message{Source: &address, Value: new(int64(42))},
		}},
	}

	if err := compiled.Validate(jsonValue(t, action)); err != nil {
		t.Fatal(err)
	}

	action.Finality = models.FinalityState(42)
	if err := compiled.Validate(jsonValue(t, action)); err != nil {
		t.Fatalf("MarshalJSON's unknown finality must remain a string: %v", err)
	}

	tests := []struct {
		name string
		edit func(map[string]any)
	}{
		{"missing common field", func(v map[string]any) { delete(v, "action_id") }},
		{"non-null ID", func(v map[string]any) { v["action_id"] = nil }},
		{"wrong action type", func(v map[string]any) { v["type"] = "jetton_transfer" }},
		{"numeric lt", func(v map[string]any) { v["start_lt"] = 42 }},
		{"numeric finality", func(v map[string]any) { v["finality"] = 1 }},
		{"extra field", func(v map[string]any) { v["unexpected"] = true }},
		{"wrong details type", func(v map[string]any) { v["details"].(map[string]any)["comment"] = true }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := jsonValue(t, action).(map[string]any)
			test.edit(value)
			if err := compiled.Validate(value); err == nil {
				t.Fatal("invalid Action unexpectedly passed validation")
			}
		})
	}
}

func TestValidateOpcode(t *testing.T) {
	compiled := compileAction(t, "call_contract")
	action, err := parse.ParseRawAction(&models.RawAction{Type: "call_contract", Opcode: new(models.OpcodeType(42))})
	if err != nil {
		t.Fatal(err)
	}

	value := jsonValue(t, action).(map[string]any)
	if err := compiled.Validate(value); err != nil {
		t.Fatalf("serialized string opcode was rejected: %v", err)
	}

	for _, opcode := range []any{nil, "0x0000002a"} {
		value["details"].(map[string]any)["opcode"] = opcode
		if err := compiled.Validate(value); err != nil {
			t.Errorf("opcode %v was rejected: %v", opcode, err)
		}
	}

	for _, opcode := range []any{42, true} {
		value["details"].(map[string]any)["opcode"] = opcode
		if err := compiled.Validate(value); err == nil {
			t.Errorf("non-string opcode %v must be rejected", opcode)
		}
	}
}

func newSchemaCompiler(t *testing.T) *validator.Compiler {
	t.Helper()
	compiler := validator.NewCompiler()
	if err := compiler.AddResource(schemaURL+CommonSchemaFilename, jsonValue(t, CommonSchema())); err != nil {
		t.Fatal(err)
	}

	return compiler
}

func compileAction(t *testing.T, name string) *validator.Schema {
	t.Helper()
	compiler := newSchemaCompiler(t)
	schema, err := Schema(name)
	if err != nil {
		t.Fatal(err)
	}

	url := schemaURL + name + ".schema.json"
	if err := compiler.AddResource(url, jsonValue(t, schema)); err != nil {
		t.Fatal(err)
	}

	compiled, err := compiler.Compile(url)
	if err != nil {
		t.Fatal(err)
	}

	return compiled
}

func jsonValue(t *testing.T, value any) any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	return decoded
}
