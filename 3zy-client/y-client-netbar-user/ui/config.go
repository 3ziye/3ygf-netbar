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

const (
	defaultGuardianURL = "http://127.0.0.1:19100"
	defaultPortalURL   = "http://127.0.0.1:19001"
	clientConfigName   = "y-client-netbar-user-ui.json"
)

type clientConfig struct {
	Base       string `json:"base"`
	Portal     string `json:"portal"`
	TokenFile  string `json:"token-file"`
	LogFile    string `json:"log-file"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Lang       string `json:"lang"`
	Debug      bool   `json:"debug"`
	Snapshot   string `json:"-"`
	Sidebar    string `json:"-"`
	Detail     string `json:"-"`
	RemotePort string `json:"-"`
}

func loadClientConfig(args []string, getenv func(string) string, executable, workingDir string) (clientConfig, error) {
	flags, configArg, err := parseClientArgs(args)
	if err != nil {
		return clientConfig{}, err
	}
	configPath, err := findClientConfig(configArg, executable, workingDir, getenv("APPIMAGE"))
	if err != nil {
		return clientConfig{}, err
	}
	var cfg clientConfig
	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return clientConfig{}, fmt.Errorf("read %s: %w", configPath, err)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return clientConfig{}, fmt.Errorf("parse %s: %w", configPath, err)
		}
	}

	cfg.Base = stringFlag(flags, "base", cfg.Base, defaultGuardianURL)
	cfg.Portal = stringFlag(flags, "portal", cfg.Portal, defaultPortalURL)
	cfg.TokenFile = stringFlag(flags, "token-file", cfg.TokenFile, "")
	cfg.LogFile = stringFlag(flags, "log-file", cfg.LogFile, "")
	cfg.Width = intFlag(flags, "width", cfg.Width, 1280)
	cfg.Height = intFlag(flags, "height", cfg.Height, 760)
	cfg.Lang = stringFlag(flags, "lang", cfg.Lang, "zh-CN")
	cfg.Debug = boolFlag(flags, "debug", cfg.Debug)
	cfg.Snapshot = stringFlag(flags, "snapshot", "", "")
	cfg.Sidebar = stringFlag(flags, "sidebar", "", "")
	cfg.Detail = stringFlag(flags, "detail", "", "")
	cfg.RemotePort = stringFlag(flags, "remote-debugging-port", "", "")

	for key, value := range map[string]string{"base": cfg.Base, "portal": cfg.Portal} {
		if err := validateHTTPURL(value); err != nil {
			return clientConfig{}, fmt.Errorf("invalid %s URL: %w", key, err)
		}
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return clientConfig{}, fmt.Errorf("window width and height must be positive")
	}
	return cfg, nil
}

func parseClientArgs(args []string) (map[string]string, string, error) {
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
			if key == "config" || key == "base" || key == "portal" || key == "token-file" ||
				key == "log-file" || key == "width" || key == "height" || key == "lang" ||
				key == "snapshot" || key == "sidebar" || key == "detail" || key == "remote-debugging-port" {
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

func findClientConfig(configArg, executable, workingDir, appImage string) (string, error) {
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
	candidates := make([]string, 0, 5)
	if executable != "" {
		executableDir := filepath.Dir(executable)
		candidates = append(candidates, filepath.Join(executableDir, clientConfigName))
		if filepath.Base(executableDir) == "MacOS" {
			candidates = append(candidates, filepath.Join(filepath.Dir(executableDir), clientConfigName))
		}
	}
	if appImage != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(appImage), clientConfigName))
	}
	if workingDir != "" {
		candidates = append(candidates,
			filepath.Join(workingDir, clientConfigName),
			filepath.Join(workingDir, "ui", clientConfigName),
		)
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
