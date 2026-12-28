//go:build wails

// Minesweeper desktop game built with Go + Wails v3: the game engine and HTTP
// API run in Go, the renderer is embedded and shown in a native WebView window.
package main

import (
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	cfg, err := loadConfig(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	game := NewGame(cfg.Rows, cfg.Cols, cfg.Mines)
	handler := newHandler(game, cfg)
	app := application.New(application.Options{
		Name:        "minesweeper",
		Description: cfg.Title,
		Assets:      application.AssetOptions{Handler: handler},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "minesweeper",
		Title:            cfg.Title,
		Width:            cfg.Width,
		Height:           cfg.Height,
		MinWidth:         340,
		MinHeight:        460,
		BackgroundColour: application.NewRGB(15, 23, 42),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatalf("minesweeper 运行失败: %v", err)
	}
}
