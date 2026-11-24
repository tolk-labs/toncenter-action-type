package actions

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
	"github.com/toncenter/ton-indexer/ton-index-go/index/parse"
)

const actionTypeJettonSwap = "jetton_swap"

var ErrUnsupportedAction = errors.New("unsupported action type")

// Candidate inputs for ParseRawAction, which selects the actual details model.
var jettonSwapProbeDexes = [...]string{"tonco", "dedust_v2"}

// List returns sorted, unique action names from all groups and versions.
func List() []string {
	shortcuts := slices.Collect(maps.Keys(models.ActionTypeShortcuts))
	actions := models.ExpandActionTypeShortcuts(shortcuts)

	slices.Sort(actions)

	return actions
}

type detailsVariant struct {
	model reflect.Type
	dexes []any
}

func detailsVariants(name string) ([]detailsVariant, error) {
	base, err := detailsType(&models.RawAction{Type: name})
	if err != nil {
		return nil, err
	}

	variants := []detailsVariant{{model: base}}
	if name != actionTypeJettonSwap {
		return variants, nil
	}

	for _, dex := range jettonSwapProbeDexes {
		model, err := detailsType(&models.RawAction{Type: name, JettonSwapDex: &dex})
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

// detailsType returns the details model produced by the upstream parser.
func detailsType(raw *models.RawAction) (reflect.Type, error) {
	action, err := parse.ParseRawAction(raw)
	if err != nil {
		return nil, err
	}

	if action.RawAction != nil {
		return nil, ErrUnsupportedAction
	}

	details := reflect.TypeOf(action.Details)
	if details == nil {
		return nil, fmt.Errorf("missing details type")
	}

	if details.Kind() == reflect.Pointer {
		details = details.Elem()
	}

	return details, nil
}
