package actions

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

const CommonTypesSchemaFilename = "common_types.schema.json"

// CommonTypesSchema contains the shared types collected so far.
func (g *Generator) CommonTypesSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Version:     jsonschema.Version,
		Definitions: g.commonTypes,
	}
}

func (g *Generator) nullableScalarRef(t reflect.Type, schema *jsonschema.Schema) string {
	kind := schema.Type
	switch kind {
	case "string", "boolean", "integer", "number":
	default:
		return ""
	}

	// Fields with their own constraints or annotations retain their schemas.
	if !reflect.DeepEqual(schema, &jsonschema.Schema{Type: kind}) {
		return ""
	}

	label := strings.ToUpper(kind[:1]) + kind[1:]
	if t.PkgPath() != "" {
		label = t.Name()
	}

	values := []*jsonschema.Schema{{Type: kind}}

	// Acton accepts numeric opcodes in action details and messages.
	if t == reflect.TypeFor[models.OpcodeType]() && kind == "string" {
		values = append(values, &jsonschema.Schema{Type: "integer"})
	}

	definition := &jsonschema.Schema{AnyOf: append(values, &jsonschema.Schema{Type: "null"})}

	base := "Nullable" + label
	name := base

	// A Go type name can match another definition with a different JSON shape.
	for i := 2; ; i++ {
		existing := g.commonTypes[name]
		if existing == nil {
			g.commonTypes[name] = definition

			break
		}

		if reflect.DeepEqual(existing, definition) {
			break
		}

		name = base + strconv.Itoa(i)
	}

	return CommonTypesSchemaFilename + "#/$defs/" + name
}
