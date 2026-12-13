package actions

import (
	"fmt"
	"maps"
	"math/big"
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
	currencies  currencyTransfers
}

// NewGenerator starts with the shared Action fields and their definitions.
func NewGenerator() (*Generator, error) {
	currencies, err := discoverCurrencyTransfers()
	if err != nil {
		return nil, err
	}

	action := reflect.TypeFor[models.Action]()
	reflector := newReflector()
	// The parser attaches RawAction only to unsupported responses.
	reflector.IgnoredTypes = []any{models.RawAction{}}
	base := reflector.ReflectFromType(action)
	definitions := base.Definitions

	excluded := []string{"type", "details", "raw_action"}
	for _, name := range excluded {
		base.Properties.Delete(name)
	}
	delete(definitions, reflect.TypeFor[models.RawAction]().Name())

	base.Required = slices.DeleteFunc(base.Required, func(name string) bool {
		return slices.Contains(excluded, name)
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
		currencies:  currencies,
	}

	g.addNullability(base, action, definitions, make(map[*jsonschema.Schema]bool), false)

	return g, nil
}

// List returns the action types to generate, including derived response types.
func (g *Generator) List() []string {
	names := baseActionTypes()
	for name := range g.currencies.derived {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// Schema describes a complete Action with its specific type and details.
func (g *Generator) Schema(name string) (*jsonschema.Schema, error) {
	variants := g.currencies.derived[name]
	if variants == nil {
		var err error
		variants, err = detailsVariants(name)
		if err != nil {
			return nil, err
		}
	}

	reflector := newReflector()
	definitions := make(jsonschema.Definitions)
	refs := make([]*jsonschema.Schema, 0, len(variants))
	var alternateDexes []any

	for _, variant := range variants {
		alternateDexes = append(alternateDexes, variant.dexes...)
	}

	for _, variant := range variants {
		data := reflector.ReflectFromType(variant.model)
		g.addNullability(data, variant.model, data.Definitions, make(map[*jsonschema.Schema]bool), false)
		maps.Copy(definitions, data.Definitions)

		data.Definitions = nil
		data.Version = ""
		data.Title = variant.model.Name()

		if data.Title == "" {
			data.Title = "ActionDetailsUnknown"
		}

		if len(alternateDexes) > 0 {
			dex, ok := data.Properties.Get("dex")
			if !ok {
				return nil, fmt.Errorf("missing dex property for %s", data.Title)
			}

			if len(variant.dexes) > 0 {
				dex.Enum = variant.dexes
			} else {
				dex.Not = &jsonschema.Schema{Enum: alternateDexes}
			}
		}

		if err := g.constrainCurrencies(data, name, variant); err != nil {
			return nil, err
		}

		definitions[data.Title] = data
		refs = append(refs, &jsonschema.Schema{Ref: "#/$defs/" + data.Title})
	}

	details := refs[0]
	if len(refs) > 1 {
		details = &jsonschema.Schema{OneOf: refs}
	}

	properties := jsonschema.NewProperties()
	properties.Set("type", &jsonschema.Schema{
		Type:  "string",
		Const: name,
	})

	properties.Set("details", details)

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

func (g *Generator) constrainCurrencies(schema *jsonschema.Schema, actionType string, variant detailsVariant) error {
	property := variant.currencyMap
	requiresCurrencies := property != ""
	if !requiresCurrencies {
		property = g.currencies.emptyMaps[actionType]
	}
	if property == "" {
		return nil
	}

	currencies, ok := schema.Properties.Get(property)
	if !ok || len(currencies.AnyOf) != 2 || currencies.AnyOf[0].Type != "object" {
		return fmt.Errorf("expected nullable map %s in %s", property, schema.Title)
	}

	nonNullMap := currencies.AnyOf[0]
	if !requiresCurrencies {
		nonNullMap.MaxProperties = new(uint64(0))

		return nil
	}

	nonNullMap.MinProperties = new(uint64(1))
	schema.Properties.Set(property, nonNullMap)
	if !slices.Contains(schema.Required, property) {
		schema.Required = append(schema.Required, property)
	}

	return nil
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

// Match the JSON representation of types with custom marshaling.
func jsonTypeSchema(t reflect.Type) *jsonschema.Schema {
	switch t {
	case reflect.TypeFor[big.Int]():
		return &jsonschema.Schema{Type: "integer"}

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
