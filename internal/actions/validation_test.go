package actions

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/big"
	"testing"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
	"github.com/toncenter/ton-indexer/ton-index-go/index/parse"
)

const schemaURL = "https://schemas.example.test/"

func TestValidateAllActions(t *testing.T) {
	generator := testGenerator(t)
	compiler := validator.NewCompiler()
	var names []string

	for _, name := range baseActionTypes() {
		schema, err := generator.Schema(name)
		if errors.Is(err, ErrUnsupportedAction) {
			continue
		}

		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		url := schemaURL + name + ".schema.json"
		if err := compiler.AddResource(url, jsonValue(t, schema)); err != nil {
			t.Fatal(err)
		}

		names = append(names, name)
	}

	addCommonResources(t, compiler, generator)

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			compiled, err := compiler.Compile(schemaURL + name + ".schema.json")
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
		{"missing nullable trace ID", func(v map[string]any) { delete(v, "trace_id") }},
		{"non-null ID", func(v map[string]any) { v["action_id"] = nil }},
		{"null parent gasless action", func(v map[string]any) { v["parent_gasless_action"] = nil }},
		{"null accounts", func(v map[string]any) { v["accounts"] = nil }},
		{"wrong action type", func(v map[string]any) { v["type"] = "jetton_transfer" }},
		{"numeric lt", func(v map[string]any) { v["start_lt"] = 42 }},
		{"numeric finality", func(v map[string]any) { v["finality"] = 1 }},
		{"extra field", func(v map[string]any) { v["unexpected"] = true }},
		{"raw_action on a supported type", func(v map[string]any) {
			v["raw_action"] = jsonValue(t, &models.RawAction{Type: "unsupported"})
		}},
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
	for _, name := range []string{"call_contract", "contract_deploy"} {
		t.Run(name, func(t *testing.T) {
			compiled := compileAction(t, name)
			action, err := parse.ParseRawAction(&models.RawAction{Type: name, Opcode: new(models.OpcodeType(42))})
			if err != nil {
				t.Fatal(err)
			}

			value := jsonValue(t, action).(map[string]any)
			details := value["details"].(map[string]any)
			if details["opcode"] != "0x0000002a" {
				t.Fatalf("unexpected API opcode: %v", details["opcode"])
			}

			for _, opcode := range []any{details["opcode"], 42, -1} {
				details["opcode"] = opcode
				if err := compiled.Validate(value); err != nil {
					t.Errorf("opcode %v was rejected: %v", opcode, err)
				}
			}

			for _, opcode := range []any{nil, 1.5, true} {
				details["opcode"] = opcode
				if err := compiled.Validate(value); err == nil {
					t.Errorf("invalid opcode %v was accepted", opcode)
				}
			}

			delete(details, "opcode")
			if err := compiled.Validate(value); err != nil {
				t.Fatalf("omitted opcode was rejected: %v", err)
			}
		})
	}
}

func TestValidateLayerZeroFees(t *testing.T) {
	fee := new(big.Int).Lsh(big.NewInt(1), 64)
	fee.Add(fee, big.NewInt(1))

	for _, name := range []string{"layerzero_send", "layerzero_send_tokens"} {
		t.Run(name, func(t *testing.T) {
			compiled := compileAction(t, name)
			action, err := parse.ParseRawAction(&models.RawAction{
				Type:                   name,
				LayerzeroSendNativeFee: fee,
				LayerzeroSendZroFee:    big.NewInt(0),
			})
			if err != nil {
				t.Fatal(err)
			}

			value := jsonValue(t, action).(map[string]any)
			if err := compiled.Validate(value); err != nil {
				t.Fatalf("serialized LayerZero fees were rejected: %v", err)
			}
			send := value["details"].(map[string]any)["layerzero_send_data"].(map[string]any)
			for _, field := range []string{"native_fee", "zro_fee"} {
				for _, invalid := range []any{fee.String(), 1.5, map[string]any{}} {
					send[field] = invalid
					if err := compiled.Validate(value); err == nil {
						t.Errorf("accepted invalid %s: %v", field, invalid)
					}
				}
				send[field] = nil
			}
			if err := compiled.Validate(value); err != nil {
				t.Fatalf("null fees were rejected: %v", err)
			}
		})
	}
}

func TestValidateJettonSwapVariants(t *testing.T) {
	compiled := compileAction(t, "jetton_swap")

	type swapCase struct {
		dex    string
		hasMin bool
	}

	tests := []swapCase{
		{dex: "stonfi_v2"},
		{dex: "tonco", hasMin: true},
		{dex: "dedust_v2", hasMin: true},
	}

	for _, test := range tests {
		t.Run(test.dex, func(t *testing.T) {
			action, err := parse.ParseRawAction(&models.RawAction{
				Type:                   "jetton_swap",
				JettonSwapDex:          &test.dex,
				JettonSwapMinOutAmount: new("123"),
			})
			if err != nil {
				t.Fatal(err)
			}

			value := jsonValue(t, action).(map[string]any)
			if err := compiled.Validate(value); err != nil {
				t.Fatalf("serialized swap was rejected: %v", err)
			}

			details := value["details"].(map[string]any)
			if test.hasMin {
				details["min_out_amount"] = nil
				if err := compiled.Validate(value); err != nil {
					t.Fatalf("null min_out_amount was rejected: %v", err)
				}

				delete(details, "min_out_amount")
			} else {
				details["min_out_amount"] = "123"
			}

			if err := compiled.Validate(value); err == nil {
				t.Fatal("min_out_amount presence did not match dex")
			}
		})
	}
}

func TestValidateExtraCurrencyTransferVariants(t *testing.T) {
	const name = "extra_currency_transfer"
	compiled := compileAction(t, name)

	for _, raw := range extraCurrencyInputs() {
		t.Run(raw.Type, func(t *testing.T) {
			action, err := parse.ParseRawAction(&raw)
			if err != nil {
				t.Fatal(err)
			}

			if action.Type != name {
				t.Fatalf("got type %q, want %q", action.Type, name)
			}

			value := jsonValue(t, action).(map[string]any)
			if err := compiled.Validate(value); err != nil {
				t.Fatalf("parsed extra currency transfer was rejected: %v", err)
			}

			base := compileAction(t, raw.Type)
			value["type"] = raw.Type
			if err := base.Validate(value); err == nil {
				t.Errorf("accepted nonempty extra currencies with type %q", raw.Type)
			}
			value["type"] = name

			for _, currencies := range []map[string]string{nil, {}} {
				plain, err := parse.ParseRawAction(&models.RawAction{Type: raw.Type, ExtraCurrencies: currencies})
				if err != nil {
					t.Fatal(err)
				}

				if err := base.Validate(jsonValue(t, plain)); err != nil {
					t.Fatalf("parsed action without extra currencies was rejected: %v", err)
				}
			}

			details := value["details"].(map[string]any)
			property := "extra_currencies"
			if raw.Type == "ton_transfer" {
				property = "value_extra_currencies"
			}

			for _, invalid := range []any{nil, map[string]any{}, map[string]any{"100": 1}} {
				details[property] = invalid
				if err := compiled.Validate(value); err == nil {
					t.Errorf("accepted invalid %s: %v", property, invalid)
				}
			}

			delete(details, property)
			if err := compiled.Validate(value); err == nil {
				t.Errorf("accepted missing %s", property)
			}
		})
	}
}

func addCommonResources(t *testing.T, compiler *validator.Compiler, generator *Generator) {
	t.Helper()

	if err := compiler.AddResource(schemaURL+CommonTypesSchemaFilename, jsonValue(t, generator.CommonTypesSchema())); err != nil {
		t.Fatal(err)
	}

	if err := compiler.AddResource(schemaURL+CommonSchemaFilename, jsonValue(t, generator.CommonSchema())); err != nil {
		t.Fatal(err)
	}
}

func compileAction(t *testing.T, name string) *validator.Schema {
	t.Helper()
	generator := testGenerator(t)
	schema, err := generator.Schema(name)
	if err != nil {
		t.Fatal(err)
	}

	compiler := validator.NewCompiler()
	addCommonResources(t, compiler, generator)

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

	decoded, err := validator.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return decoded
}
