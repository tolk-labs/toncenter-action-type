package main

import (
	"fmt"

	"github.com/tolk-labs/toncenter-action-type/internal/actions"
)

func main() {
	for _, action := range actions.List() {
		fmt.Println(action)
	}
}
