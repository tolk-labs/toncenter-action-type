package actions

import (
	"reflect"
	"testing"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

func TestSharedTypesPreserveEncodingAndConstraints(t *testing.T) {
	type SampleRate float64
	type fields struct {
		Integer *int64                 `json:"integer"`
		Number  *float64               `json:"number"`
		Rate    *SampleRate            `json:"rate"`
		LT      *int64                 `json:"lt,string"`
		Address *models.AccountAddress `json:"address"`
		Opcode  *models.OpcodeType     `json:"opcode"`
		Hash    *models.HashType       `json:"hash"`
		ID      models.HashType        `json:"id"`
		Comment *string                `json:"comment" jsonschema:"pattern=^text$"`
	}

	generator := testGenerator(t)
	definitions := generator.CommonTypesSchema().Definitions
	if definitions["NullableSampleRate"] != nil {
		t.Fatal("unused type must not be defined")
	}

	model := reflect.TypeFor[fields]()
	schema := newReflector().ReflectFromType(model)
	generator.addNullability(schema, model, schema.Definitions, make(map[*jsonschema.Schema]bool), false)

	for field, expected := range map[string]struct{ name, kind string }{
		"integer": {"NullableInteger", "integer"},
		"number":  {"NullableNumber", "number"},
		"rate":    {"NullableSampleRate", "number"},
		"lt":      {"NullableString", "string"},
		"address": {"NullableAccountAddress", "string"},
		"hash":    {"NullableHashType", "string"},
	} {
		t.Run(field, func(t *testing.T) {
			property, _ := schema.Properties.Get(field)
			assertSharedType(t, property, expected.name)
			assertNullable(t, definitions[expected.name], expected.kind)
		})
	}

	opcode, _ := schema.Properties.Get("opcode")
	assertSharedType(t, opcode, "NullableOpcodeType")

	id, _ := schema.Properties.Get("id")
	if id.Type != "string" || id.Ref != "" || len(id.AnyOf) != 0 {
		t.Fatalf("non-nullable ID must remain a plain string, got %+v", id)
	}

	comment, _ := schema.Properties.Get("comment")
	assertNullable(t, comment, "string")

	if comment.AnyOf[0].Pattern != "^text$" {
		t.Fatal("a shared type must not discard the field's constraints")
	}
}
