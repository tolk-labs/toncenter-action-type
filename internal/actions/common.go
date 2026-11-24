package actions

import (
	"reflect"
	"slices"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

const CommonSchemaFilename = "common.schema.json"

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

// CommonSchema describes the shared Action fields.
func (g *Generator) CommonSchema() *jsonschema.Schema {
	return g.common
}
