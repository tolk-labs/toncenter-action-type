package actions

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

// invopop requires nullable tags, which the upstream models do not have.
// Use shared nullable scalars and add null for other pointers, slices and maps.
func (g *Generator) addNullability(schema *jsonschema.Schema, t reflect.Type, definitions jsonschema.Definitions, seen map[*jsonschema.Schema]bool) {
	if schema == nil || seen[schema] {
		return
	}

	seen[schema] = true

	nullable := t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if nullable {
		if ref := g.nullableScalarRef(t, schema); ref != "" {
			*schema = jsonschema.Schema{Ref: ref}

			return
		}

		value := *schema
		*schema = jsonschema.Schema{AnyOf: []*jsonschema.Schema{&value, {Type: "null"}}}
		schema = &value
	}

	if schema.Ref != "" {
		definition := definitions[strings.TrimPrefix(schema.Ref, "#/$defs/")]
		g.addNullability(definition, t, definitions, seen)

		return
	}

	switch t.Kind() {
	case reflect.Struct:
		g.addFieldNullability(schema, t, definitions, seen)

	case reflect.Slice, reflect.Array:
		g.addNullability(schema.Items, t.Elem(), definitions, seen)

	case reflect.Map:
		g.addNullability(schema.AdditionalProperties, t.Elem(), definitions, seen)
	}
}

func (g *Generator) addFieldNullability(schema *jsonschema.Schema, t reflect.Type, definitions jsonschema.Definitions, seen map[*jsonschema.Schema]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	for field := range t.Fields() {
		if !field.IsExported() {
			continue
		}

		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}

		if field.Anonymous && name == "" {
			g.addFieldNullability(schema, field.Type, definitions, seen)

			continue
		}

		if name == "" {
			name = field.Name
		}

		if schema.Properties != nil {
			property, _ := schema.Properties.Get(name)
			g.addNullability(property, field.Type, definitions, seen)
		}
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
