package actions

import (
	"reflect"
	"testing"

	"github.com/toncenter/ton-indexer/ton-index-go/index/models"
)

func TestDetailsType(t *testing.T) {
	tests := []struct {
		name string
		want reflect.Type
	}{
		{"ton_transfer", reflect.TypeFor[models.ActionDetailsTonTransfer]()},
		{"nft_transfer", reflect.TypeFor[models.ActionDetailsNftTransfer]()},
		{"nft_purchase", reflect.TypeFor[models.ActionDetailsNftTransfer]()},
		{actionTypeJettonSwap, reflect.TypeFor[models.ActionDetailsJettonSwap]()},
		{"multisig_approve", reflect.TypeFor[models.ActionDetailsMultisigApprove]()},
		{"unknown", reflect.TypeFor[struct{}]()},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			name, got, err := parseDetails(&models.RawAction{Type: test.name})
			if err != nil {
				t.Fatal(err)
			}

			if name != test.name || got != test.want {
				t.Fatalf("got %s with %v, want %s with %v", name, got, test.name, test.want)
			}
		})
	}
}

func TestDetailsTypeUnsupported(t *testing.T) {
	for _, name := range []string{"coffee_mev_protect_failed_swap", "nonexistent_action"} {
		t.Run(name, func(t *testing.T) {
			_, details, err := parseDetails(&models.RawAction{Type: name})
			if err == nil || details != nil {
				t.Fatalf("got %v, %v; want no type and an error", details, err)
			}
		})
	}
}
