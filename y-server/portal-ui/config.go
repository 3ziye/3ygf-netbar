package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const dashboardConfigName = "portal-ui.json"

type dashboardConfig struct {
	Portald    string `json:"portald"`
	Clientmgr  string `json:"clientmgr"`
	Layer3d    string `json:"layer3d"`
	Interval   int    `json:"interval"`
	Timeout    int    `json:"timeout"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	View       int    `json:"view"`
	Bigscreen  bool   `json:"bigscreen"`
	GamesAll   bool   `json:"gamesAll"`
	Debug      bool   `json:"debug"`
	Snapshot   string `json:"-"`
	ExportGIF  string `json:"-"`
	GifFrames  int    `json:"-"`
	GifEvery   int    `json:"-"`
	GifWidth   int    `json:"-"`
	GifColors  int    `json:"-"`
	RemotePort string `json:"-"`
}

var dashboardDefaults = dashboardConfig{
	Portald:   "http://127.0.0.1:22000",
	Clientmgr: "http://127.0.0.1:22002",
	Layer3d:   "http://127.0.0.1:22004",
	Interval:  2000,
	Timeout:   2000,
	Width:     1200,
	Height:    760,
	GifFrames: 36,
	GifEvery:  70,
	GifWidth:  800,
	GifColors: 256,
}

func loadDashboardConfig(args []string, executable, workingDir string) (dashboardConfig, error) {
	flags, configArg, err := parseDashboardArgs(args)
	if err != nil {
		return dashboardConfig{}, err
	}
	configPath, err := findDashboardConfig(configArg, executable, workingDir, os.Getenv("APPIMAGE"))
	if err != nil {
		return dashboardConfig{}, err
	}
	cfg := dashboardDefaults
	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return dashboardConfig{}, fmt.Errorf("read %s: %w", configPath, err)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return dashboardConfig{}, fmt.Errorf("parse %s: %w", configPath, err)
		}
	}
	cfg.Portald = stringFlag(flags, "portald", cfg.Portald, dashboardDefaults.Portald)
	cfg.Clientmgr = stringFlag(flags, "clientmgr", cfg.Clientmgr, dashboardDefaults.Clientmgr)
	cfg.Layer3d = stringFlag(flags, "layer3d", cfg.Layer3d, dashboardDefaults.Layer3d)
	cfg.Interval = intFlag(flags, "interval", cfg.Interval, dashboardDefaults.Interval)
	cfg.Timeout = intFlag(flags, "timeout", cfg.Timeout, dashboardDefaults.Timeout)
	cfg.Width = intFlag(flags, "width", cfg.Width, dashboardDefaults.Width)
	cfg.Height = intFlag(flags, "height", cfg.Height, dashboardDefaults.Height)
	cfg.View = intFlag(flags, "view", cfg.View, dashboardDefaults.View)
	cfg.Bigscreen = boolFlag(flags, "bigscreen", cfg.Bigscreen)
	cfg.GamesAll = boolFlag(flags, "games-all", cfg.GamesAll)
	cfg.Debug = boolFlag(flags, "debug", cfg.Debug)
	cfg.Snapshot = stringFlag(flags, "snapshot", "", "")
	cfg.ExportGIF = stringFlag(flags, "export-gif", "", "")
	cfg.GifFrames = intFlag(flags, "gif-frames", cfg.GifFrames, dashboardDefaults.GifFrames)
	cfg.GifEvery = intFlag(flags, "gif-interval", cfg.GifEvery, dashboardDefaults.GifEvery)
	cfg.GifWidth = intFlag(flags, "gif-width", cfg.GifWidth, dashboardDefaults.GifWidth)
	cfg.GifColors = intFlag(flags, "gif-colors", cfg.GifColors, dashboardDefaults.GifColors)
	cfg.RemotePort = stringFlag(flags, "remote-debugging-port", "", "")

	for key, value := range map[string]string{"portald": cfg.Portald, "clientmgr": cfg.Clientmgr, "layer3d": cfg.Layer3d} {
		if err := validateHTTPURL(value); err != nil {
			return dashboardConfig{}, fmt.Errorf("invalid %s URL: %w", key, err)
		}
	}
	if cfg.Interval < 1 || cfg.Timeout < 1 || cfg.Width < 1 || cfg.Height < 1 {
		return dashboardConfig{}, fmt.Errorf("interval, timeout, width, and height must be positive")
	}
	if cfg.View < 0 || cfg.View > 6 {
		return dashboardConfig{}, fmt.Errorf("view must be between 0 and 6")
	}
	return cfg, nil
}

func parseDashboardArgs(args []string) (map[string]string, string, error) {
	flags := make(map[string]string)
	configPath := ""
	for i := 0; i < len(args); i++ {
		arg := strings.TrimPrefix(args[i], "--")
		if arg == args[i] {
			continue
		}
		key, value, hasValue := strings.Cut(arg, "=")
		if !hasValue {
			value = "true"
			if key != "bigscreen" && key != "games-all" && key != "debug" {
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
					return nil, "", fmt.Errorf("--%s requires a value", key)
				}
				i++
				value = args[i]
			}
		}
		if key == "config" {
			configPath = value
		} else {
			flags[key] = value
		}
	}
	return flags, configPath, nil
}

func findDashboardConfig(configArg, executable, workingDir, appImage string) (string, error) {
	if configArg != "" {
		path := configArg
		if !filepath.IsAbs(path) {
			path = filepath.Join(workingDir, path)
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("config file %s: %w", path, err)
		}
		return path, nil
	}
	candidates := make([]string, 0, 4)
	if executable != "" {
		executableDir := filepath.Dir(executable)
		candidates = append(candidates, filepath.Join(executableDir, dashboardConfigName))
		if filepath.Base(executableDir) == "MacOS" {
			candidates = append(candidates, filepath.Join(filepath.Dir(executableDir), dashboardConfigName))
		}
	}
	if appImage != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(appImage), dashboardConfigName))
	}
	if workingDir != "" {
		candidates = append(candidates, filepath.Join(workingDir, dashboardConfigName))
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("access config file %s: %w", candidate, err)
		}
	}
	return "", nil
}

func stringFlag(flags map[string]string, key, configured, fallback string) string {
	if value, ok := flags[key]; ok {
		return value
	}
	if configured != "" {
		return configured
	}
	return fallback
}

func intFlag(flags map[string]string, key string, configured, fallback int) int {
	if value, ok := flags[key]; ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return 0
		}
		return parsed
	}
	if configured != 0 {
		return configured
	}
	return fallback
}

func boolFlag(flags map[string]string, key string, configured bool) bool {
	value, ok := flags[key]
	if !ok {
		return configured
	}
	parsed, err := strconv.ParseBool(value)
	return err == nil && parsed
}

func validateHTTPURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%q is not an HTTP(S) URL with a host", value)
	}
	return nil
}
