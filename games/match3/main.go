//go:build wails

// Match-3 desktop game (三叶芽 · 消消乐) built with Go + Wails v3: the game
// engine and HTTP API run in Go, the renderer is embedded and shown in a native WebView window.
package main

import (
	"log"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	cfg, err := loadConfig(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	game, err := NewGame(1, time.Now().UnixNano())
	if err != nil {
		log.Fatal(err)
	}
	handler := newHandler(game, cfg)
	app := application.New(application.Options{
		Name:        "match3",
		Description: cfg.Title,
		Assets:      application.AssetOptions{Handler: handler},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "match3",
		Title:            cfg.Title,
		Width:            cfg.Width,
		Height:           cfg.Height,
		MinWidth:         360,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(245, 250, 246),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatalf("match3 运行失败: %v", err)
	}
}
