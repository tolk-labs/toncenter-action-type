package actions

import (
	"maps"
	"slices"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

// List returns sorted, unique action names from all groups and versions.
func List() []string {
	shortcuts := slices.Collect(maps.Keys(models.ActionTypeShortcuts))
	actions := models.ExpandActionTypeShortcuts(shortcuts)

	slices.Sort(actions)

	return actions
}
