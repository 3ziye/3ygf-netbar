//go:build !wails

package main

import "log"

func main() {
	log.Fatal("build the cashier UI with the wails build configuration")
}
