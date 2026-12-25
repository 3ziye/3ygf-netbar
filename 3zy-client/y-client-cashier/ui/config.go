package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultCashierBase = "http://127.0.0.1:19300"
	uiConfigName       = "y-client-cashier-ui.json"
)

type uiConfig struct {
	Base string `json:"base"`
}

func resolveBase(args []string, getenv func(string) string, executable, workingDir string) (string, error) {
	argBase, configArg, err := parseUIArgs(args)
	if err != nil {
		return "", err
	}

	base := argBase
	if base == "" {
		base = getenv("NETBAR_CASHIER_URL")
	}

	if base == "" {
		configPath, err := findUIConfig(configArg, executable, workingDir, getenv("APPIMAGE"))
		if err != nil {
			return "", err
		}
		if configPath != "" {
			data, err := os.ReadFile(configPath)
			if err != nil {
				return "", fmt.Errorf("read %s: %w", configPath, err)
			}
			var config uiConfig
			if err := json.Unmarshal(data, &config); err != nil {
				return "", fmt.Errorf("parse %s: %w", configPath, err)
			}
			base = config.Base
		}
	}
	if base == "" {
		base = defaultCashierBase
	}

	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid cashier base URL %q: expected an http or https URL with a host", base)
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func parseUIArgs(args []string) (base, configPath string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		key, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if !hasValue && (key == "base" || key == "config") {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return "", "", fmt.Errorf("--%s requires a value", key)
			}
			i++
			value = args[i]
		}
		switch key {
		case "base":
			base = value
		case "config":
			configPath = value
		}
	}
	return base, configPath, nil
}

func findUIConfig(configArg, executable, workingDir, appImage string) (string, error) {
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
		candidates = append(candidates, filepath.Join(executableDir, uiConfigName))
		if filepath.Base(executableDir) == "MacOS" {
			candidates = append(candidates, filepath.Join(filepath.Dir(executableDir), uiConfigName))
		}
	}
	if appImage != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(appImage), uiConfigName))
	}
	candidates = append(candidates,
		filepath.Join(workingDir, uiConfigName),
		filepath.Join(workingDir, "ui", uiConfigName),
	)
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("access config file %s: %w", candidate, err)
		}
	}
	return "", nil
}
