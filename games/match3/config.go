package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GameConfig is the standalone game config file shipped next to the exe (match3.json).
type GameConfig struct {
	Title  string `json:"title"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Addr is only used by the headless (!wails) debug entry; the Wails desktop app ignores it.
	Addr string `json:"addr,omitempty"`
}

func defaultConfig() GameConfig {
	return GameConfig{Title: "消消乐 · 三叶芽", Width: 860, Height: 920}
}

func normalizeConfig(c *GameConfig) error {
	d := defaultConfig()
	if strings.TrimSpace(c.Title) == "" {
		c.Title = d.Title
	}
	if c.Width == 0 {
		c.Width = d.Width
	}
	if c.Height == 0 {
		c.Height = d.Height
	}
	if c.Width < 360 || c.Height < 560 {
		return fmt.Errorf("window size too small")
	}
	return nil
}

// loadConfig reads the game config: -config <path> → exe directory → working directory → defaults.
func loadConfig(args []string) (GameConfig, error) {
	cfg := defaultConfig()
	fs := flag.NewFlagSet("match3", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "JSON 配置文件路径（默认取程序同目录或当前目录的 match3.json）")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	path := *cfgPath
	if path == "" {
		if exe, err := os.Executable(); err == nil {
			candidate := filepath.Join(filepath.Dir(exe), "match3.json")
			if _, err := os.Stat(candidate); err == nil {
				path = candidate
			}
		}
	}
	if path == "" {
		if _, err := os.Stat("match3.json"); err == nil {
			path = "match3.json"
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
