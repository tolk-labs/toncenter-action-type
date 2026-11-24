package actions

import (
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

// Schema describes a complete Action with its specific type and details.
func Schema(name string) (*jsonschema.Schema, error) {
	details, err := DetailsType(name)
	if err != nil {
		return nil, err
	}

	reflector := newReflector()
	data := reflector.ReflectFromType(details)
	definitions := data.Definitions

	addNullability(data, details, definitions, make(map[*jsonschema.Schema]bool))

	data.Definitions = nil
	data.Version = ""
	data.Title = details.Name()

	if data.Title == "" {
		data.Title = "ActionDetailsUnknown"
	}

	definitions[data.Title] = data

	properties := jsonschema.NewProperties()
	properties.Set("type", &jsonschema.Schema{
		Type:  "string",
		Const: name,
	})

	properties.Set("details", &jsonschema.Schema{
		Ref: "#/$defs/" + data.Title,
	})

	return &jsonschema.Schema{
		Version:     jsonschema.Version,
		Title:       name + " action",
		Type:        "object",
		AllOf:       []*jsonschema.Schema{{Ref: CommonSchemaFilename + "#/$defs/ActionBase"}},
		Properties:  properties,
		Required:    []string{"type", "details"},
		Definitions: definitions,
		Extras:      map[string]any{"unevaluatedProperties": false},
	}, nil
}

func newReflector() *jsonschema.Reflector {
	return &jsonschema.Reflector{
		Anonymous:      true,
		ExpandedStruct: true,
		Mapper:         jsonTypeSchema,
	}
}

// These TON types use MarshalJSON to encode their values as strings.
func jsonTypeSchema(t reflect.Type) *jsonschema.Schema {
	switch t {
	case reflect.TypeFor[models.AccountAddress](),
		reflect.TypeFor[models.HashType](),
		reflect.TypeFor[models.BytesType](),
		reflect.TypeFor[models.OpcodeType](),
		reflect.TypeFor[models.HexInt](),
		reflect.TypeFor[models.ShardId]():
		return &jsonschema.Schema{
			Type: "string",
		}

	case reflect.TypeFor[models.FinalityState]():
		return &jsonschema.Schema{
			Type:    "string",
			Pattern: "^(pending|confirmed|finalized|unknown_[0-9]+)$",
		}

	default:
		return nil
	}
}

// invopop requires nullable tags, which the upstream models do not have.
// Keep its generated structure and add null for Go pointers, slices and maps.
func addNullability(schema *jsonschema.Schema, t reflect.Type, definitions jsonschema.Definitions, seen map[*jsonschema.Schema]bool) {
	if schema == nil || seen[schema] {
		return
	}

	seen[schema] = true

	nullable := t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if nullable {
		value := *schema
		*schema = jsonschema.Schema{AnyOf: []*jsonschema.Schema{&value, {Type: "null"}}}
		schema = &value
	}

	if schema.Ref != "" {
		definition := definitions[strings.TrimPrefix(schema.Ref, "#/$defs/")]
		addNullability(definition, t, definitions, seen)

		return
	}

	switch t.Kind() {
	case reflect.Struct:
		addFieldNullability(schema, t, definitions, seen)

	case reflect.Slice, reflect.Array:
		addNullability(schema.Items, t.Elem(), definitions, seen)

	case reflect.Map:
		addNullability(schema.AdditionalProperties, t.Elem(), definitions, seen)
	}
}

func addFieldNullability(schema *jsonschema.Schema, t reflect.Type, definitions jsonschema.Definitions, seen map[*jsonschema.Schema]bool) {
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
			addFieldNullability(schema, field.Type, definitions, seen)

			continue
		}

		if name == "" {
			name = field.Name
		}

		if schema.Properties != nil {
			property, _ := schema.Properties.Get(name)
			addNullability(property, field.Type, definitions, seen)
		}
	}
}
