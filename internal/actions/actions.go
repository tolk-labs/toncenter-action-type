package actions

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
	"github.com/toncenter/ton-indexer/ton-index-go/index/parse"
)

var ErrUnsupportedAction = errors.New("unsupported action type")

var jettonSwapProbeDexes = [...]string{"tonco", "dedust_v2"}

// Action-specific probes for additional details models.
var actionVariantProbes = map[string]func(reflect.Type) ([]detailsVariant, error){
	"jetton_swap": jettonSwapVariants,
}

func baseActionTypes() []string {
	shortcuts := slices.Collect(maps.Keys(models.ActionTypeShortcuts))
	actions := models.ExpandActionTypeShortcuts(shortcuts)

	slices.Sort(actions)

	return actions
}

type detailsVariant struct {
	model       reflect.Type
	dexes       []any
	currencyMap string
}

type currencyTransfers struct {
	derived   map[string][]detailsVariant
	emptyMaps map[string]string
}

// DerivedActionTypes returns response types emitted from other raw action types.
func DerivedActionTypes() ([]string, error) {
	transfers, err := discoverCurrencyTransfers()
	if err != nil {
		return nil, err
	}

	return slices.Sorted(maps.Keys(transfers.derived)), nil
}

func extraCurrencyInputs() []models.RawAction {
	currencies := map[string]string{"100": "1"}

	return []models.RawAction{
		{Type: "call_contract", ExtraCurrencies: currencies},
		{Type: "ton_transfer", ExtraCurrencies: currencies},
	}
}

func discoverCurrencyTransfers() (currencyTransfers, error) {
	transfers := currencyTransfers{
		derived:   make(map[string][]detailsVariant),
		emptyMaps: make(map[string]string),
	}

	for _, raw := range extraCurrencyInputs() {
		name, model, err := parseDetails(&raw)
		if err != nil {
			return currencyTransfers{}, fmt.Errorf("extra currencies for %s: %w", raw.Type, err)
		}

		if name == raw.Type {
			continue
		}

		field, ok := model.FieldByName("ExtraCurrencies")
		if !ok {
			return currencyTransfers{}, fmt.Errorf("%s: missing ExtraCurrencies field", model)
		}

		property, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if property == "" {
			property = field.Name
		}

		transfers.derived[name] = append(transfers.derived[name], detailsVariant{model: model, currencyMap: property})
		transfers.emptyMaps[raw.Type] = property
	}

	return transfers, nil
}

func detailsVariants(name string) ([]detailsVariant, error) {
	_, base, err := parseDetails(&models.RawAction{Type: name})
	if err != nil {
		return nil, err
	}

	if probe := actionVariantProbes[name]; probe != nil {
		return probe(base)
	}

	return []detailsVariant{{model: base}}, nil
}

func jettonSwapVariants(base reflect.Type) ([]detailsVariant, error) {
	variants := []detailsVariant{{model: base}}
	for _, dex := range jettonSwapProbeDexes {
		_, model, err := parseDetails(&models.RawAction{Type: "jetton_swap", JettonSwapDex: &dex})
		if err != nil {
			return nil, fmt.Errorf("dex %s: %w", dex, err)
		}

		if model == base {
			continue
		}

		i := slices.IndexFunc(variants, func(variant detailsVariant) bool {
			return variant.model == model
		})
		if i >= 0 {
			variants[i].dexes = append(variants[i].dexes, dex)
		} else {
			variants = append(variants, detailsVariant{model: model, dexes: []any{dex}})
		}
	}

	return variants, nil
}

// parseDetails returns the response name and details model produced by the upstream parser.
func parseDetails(raw *models.RawAction) (string, reflect.Type, error) {
	action, err := parse.ParseRawAction(raw)
	if err != nil {
		return "", nil, err
	}

	if action.RawAction != nil {
		return "", nil, ErrUnsupportedAction
	}

	details := reflect.TypeOf(action.Details)
	if details == nil {
		return "", nil, fmt.Errorf("missing details type")
	}

	if details.Kind() == reflect.Pointer {
		details = details.Elem()
	}

	return action.Type, details, nil
}
