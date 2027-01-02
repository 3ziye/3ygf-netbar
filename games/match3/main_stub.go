//go:build !wails

// Headless build (used by tests/packaging without the Wails tag): serves the same
// embedded renderer and Go game API over local HTTP.
package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	cfg, err := loadConfig(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	addr := cfg.Addr
	if addr == "" {
		addr = "127.0.0.1:23004"
	}
	game, err := NewGame(1, time.Now().UnixNano())
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Addr: addr, Handler: newHandler(game, cfg), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("[match3] %s 无界面调试模式监听 http://%s", Version, addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
