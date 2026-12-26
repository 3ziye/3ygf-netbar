//go:build wails && !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyNativeWindowTheme 在非 Windows 平台由系统标题栏自行配色，无需处理。
func applyNativeWindowTheme(*application.WebviewWindow, string) {}
