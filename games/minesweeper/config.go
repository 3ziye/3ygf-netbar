package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GameConfig is the standalone game config file shipped next to the exe (minesweeper.json).
type GameConfig struct {
	Title  string `json:"title"`
	Rows   int    `json:"rows"`
	Cols   int    `json:"cols"`
	Mines  int    `json:"mines"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Addr is only used by the headless (!wails) debug entry; the Wails desktop app ignores it.
	Addr string `json:"addr,omitempty"`
}

func defaultConfig() GameConfig {
	return GameConfig{
		Title: "扫雷 · Minesweeper", Rows: 9, Cols: 9, Mines: 10,
		Width: 520, Height: 660,
	}
}

func normalizeConfig(c *GameConfig) error {
	d := defaultConfig()
	if strings.TrimSpace(c.Title) == "" {
		c.Title = d.Title
	}
	if c.Rows == 0 {
		c.Rows = d.Rows
	}
	if c.Cols == 0 {
		c.Cols = d.Cols
	}
	if c.Mines == 0 {
		c.Mines = d.Mines
	}
	if c.Width == 0 {
		c.Width = d.Width
	}
	if c.Height == 0 {
		c.Height = d.Height
	}
	if c.Rows < 5 || c.Rows > 30 || c.Cols < 5 || c.Cols > 30 {
		return fmt.Errorf("rows/cols must be between 5 and 30")
	}
	if c.Mines < 1 || c.Mines > c.Rows*c.Cols-1 {
		return fmt.Errorf("mines must be between 1 and rows*cols-1")
	}
	if c.Width < 320 || c.Height < 420 {
		return fmt.Errorf("window size too small")
	}
	return nil
}

// loadConfig reads the game config: -config <path> → exe directory → working directory → defaults.
func loadConfig(args []string) (GameConfig, error) {
	cfg := defaultConfig()
	fs := flag.NewFlagSet("minesweeper", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 minesweeper.json）")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	path := *cfgPath
	if path == "" {
		if exe, err := os.Executable(); err == nil {
			candidate := filepath.Join(filepath.Dir(exe), "minesweeper.json")
			if _, err := os.Stat(candidate); err == nil {
				path = candidate
			}
		}
	}
	if path == "" {
		if _, err := os.Stat("minesweeper.json"); err == nil {
			path = "minesweeper.json"
		}
	}
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return cfg, fmt.Errorf("读取配置 %s 失败: %w", path, err)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("解析配置 %s 失败: %w", path, err)
		}
	}
	if err := normalizeConfig(&cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}
