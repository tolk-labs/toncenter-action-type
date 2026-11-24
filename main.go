package main

import (
	"fmt"

	"github.com/tolk-labs/toncenter-action-type/internal/actions"
)

func main() {
	for _, action := range actions.List() {
		details, err := actions.DetailsType(action)
		if err != nil {
			fmt.Printf("%s → %v\n", action, err)
			continue
		}
		fmt.Printf("%s → %s\n", action, details)
	}
}
