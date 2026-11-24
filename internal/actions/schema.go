package actions

import (
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

// Schema describes the details type returned by DetailsType.
func Schema(name string) (*jsonschema.Schema, error) {
	details, err := DetailsType(name)
	if err != nil {
		return nil, err
	}
	reflector := jsonschema.Reflector{
		Anonymous:      true,
		ExpandedStruct: true,
		Mapper:         jsonTypeSchema,
	}
	schema := reflector.ReflectFromType(details)
	schema.Title = name + " details"
	addNullability(schema, details, schema.Definitions, make(map[*jsonschema.Schema]bool))
	return schema, nil
}

// These TON types use MarshalJSON to encode their values as strings.
func jsonTypeSchema(t reflect.Type) *jsonschema.Schema {
	switch t {
	case reflect.TypeFor[models.AccountAddress](), reflect.TypeFor[models.HashType](),
		reflect.TypeFor[models.BytesType](), reflect.TypeFor[models.OpcodeType](),
		reflect.TypeFor[models.HexInt](), reflect.TypeFor[models.ShardId]():
		return &jsonschema.Schema{Type: "string"}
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
