package actions

import (
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

// invopop requires nullable tags, which the upstream models do not have.
// Add null where the Go value can encode it and collect shared scalar schemas.
func (g *Generator) addNullability(schema *jsonschema.Schema, t reflect.Type, definitions jsonschema.Definitions, seen map[*jsonschema.Schema]bool, nullable bool) {
	if schema == nil || seen[schema] {
		return
	}

	seen[schema] = true

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if ref := g.sharedScalarRef(t, schema, nullable); ref != "" {
		*schema = jsonschema.Schema{Ref: ref}

		return
	}

	if nullable {
		value := *schema
		*schema = jsonschema.Schema{AnyOf: []*jsonschema.Schema{&value, {Type: "null"}}}
		schema = &value
	}

	if schema.Ref != "" {
		definition := definitions[strings.TrimPrefix(schema.Ref, "#/$defs/")]
		// Nullability belongs to the field or item using the definition.
		g.addNullability(definition, t, definitions, seen, false)

		return
	}

	switch t.Kind() {
	case reflect.Struct:
		g.addFieldNullability(schema, t, definitions, seen)

	case reflect.Slice, reflect.Array:
		element := t.Elem()
		g.addNullability(schema.Items, element, definitions, seen, encodesNilAsNull(element))

	case reflect.Map:
		element := t.Elem()
		g.addNullability(schema.AdditionalProperties, element, definitions, seen, encodesNilAsNull(element))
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

		name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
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
			nullable := encodesNilAsNull(field.Type)
			if slices.Contains(strings.Split(options, ","), "omitempty") {
				// A nil outer value is omitted. A non-nil pointer can still
				// point to a nil map, slice, or pointer.
				nullable = field.Type.Kind() == reflect.Pointer && encodesNilAsNull(field.Type.Elem())
			}

			g.addNullability(property, field.Type, definitions, seen, nullable)
		}
	}
}

func encodesNilAsNull(t reflect.Type) bool {
	return t.Kind() == reflect.Pointer || t.Kind() == reflect.Map || t.Kind() == reflect.Slice
}

func (g *Generator) sharedScalarRef(t reflect.Type, schema *jsonschema.Schema, nullable bool) string {
	kind := schema.Type
	// Acton accepts numeric opcodes in action details and messages.
	opcode := t == reflect.TypeFor[models.OpcodeType]() && kind == "string"
	if !nullable && !opcode {
		return ""
	}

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
	// big.Int has the same JSON representation as built-in integers.
	if t.PkgPath() != "" && t != reflect.TypeFor[big.Int]() {
		label = t.Name()
	}

	values := []*jsonschema.Schema{{Type: kind}}
	if opcode {
		values = append(values, &jsonschema.Schema{Type: "integer"})
	}

	if nullable {
		label = "Nullable" + label
		values = append(values, &jsonschema.Schema{Type: "null"})
	}

	definition := &jsonschema.Schema{AnyOf: values}
	name := label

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

		name = label + strconv.Itoa(i)
	}

	return CommonTypesSchemaFilename + "#/$defs/" + name
}
