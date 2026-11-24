package actions

import (
	"reflect"
	"slices"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

const (
	CommonSchemaFilename      = "common.schema.json"
	CommonTypesSchemaFilename = "common_types.schema.json"
)

// Generator builds Action schemas with a shared set of definitions.
type Generator struct {
	common      *jsonschema.Schema
	commonTypes jsonschema.Definitions
}

// NewGenerator starts with the shared Action fields and their definitions.
func NewGenerator() *Generator {
	action := reflect.TypeFor[models.Action]()
	base := newReflector().ReflectFromType(action)
	definitions := base.Definitions

	base.Properties.Delete("type")
	base.Properties.Delete("details")

	base.Required = slices.DeleteFunc(base.Required, func(name string) bool {
		return name == "type" || name == "details"
	})

	// Concrete Action schemas add type and details and close the combined object
	// with unevaluatedProperties, so the base itself must allow those additions.
	base.AdditionalProperties = nil
	base.Version = ""
	base.Definitions = nil
	base.Title = "ActionBase"

	definitions[base.Title] = base

	common := &jsonschema.Schema{
		Version:     jsonschema.Version,
		Title:       "ActionCommon",
		Type:        "object",
		Ref:         "#/$defs/ActionBase",
		Definitions: definitions,
	}

	g := &Generator{
		common:      common,
		commonTypes: make(jsonschema.Definitions),
	}

	g.addNullability(base, action, definitions, make(map[*jsonschema.Schema]bool))

	return g
}

// Schema describes a complete Action with its specific type and details.
func (g *Generator) Schema(name string) (*jsonschema.Schema, error) {
	details, err := DetailsType(name)
	if err != nil {
		return nil, err
	}

	reflector := newReflector()
	data := reflector.ReflectFromType(details)
	definitions := data.Definitions

	g.addNullability(data, details, definitions, make(map[*jsonschema.Schema]bool))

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

// CommonSchema describes the shared Action fields.
func (g *Generator) CommonSchema() *jsonschema.Schema {
	return g.common
}

// CommonTypesSchema contains the shared types collected so far.
func (g *Generator) CommonTypesSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Version:     jsonschema.Version,
		Definitions: g.commonTypes,
	}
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
