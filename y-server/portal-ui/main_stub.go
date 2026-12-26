//go:build !wails

package main

import (
	"log"

	"portal-ui/internal/backend"
)

func main() {
	if err := backend.Start(Version); err != nil {
		log.Fatal(err)
	}
}
