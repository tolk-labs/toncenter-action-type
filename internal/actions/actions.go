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

var ErrUnsupportedAction = errors.New("unsupported action type")

// List returns sorted, unique action names from all groups and versions.
func List() []string {
	shortcuts := slices.Collect(maps.Keys(models.ActionTypeShortcuts))
	actions := models.ExpandActionTypeShortcuts(shortcuts)

	slices.Sort(actions)

	return actions
}

// DetailsType returns the details type produced for an otherwise empty RawAction.
// Additional variants selected by other RawAction fields are not discovered.
func DetailsType(name string) (reflect.Type, error) {
	action, err := parse.ParseRawAction(&models.RawAction{Type: name})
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
