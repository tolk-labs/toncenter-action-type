package actions

import (
	"reflect"
	"slices"

	"github.com/invopop/jsonschema"
	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

const CommonSchemaFilename = "common.schema.json"

// CommonSchema defines the shared Action fields.
func CommonSchema() *jsonschema.Schema {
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

	addNullability(base, action, definitions, make(map[*jsonschema.Schema]bool))

	definitions[base.Title] = base

	return &jsonschema.Schema{
		Version:     jsonschema.Version,
		Title:       "ActionCommon",
		Type:        "object",
		Ref:         "#/$defs/ActionBase",
		Definitions: definitions,
	}
}
