//go:build wails && windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// nativeTitleBarColours 是三套皮肤对应的原生标题栏配色（与 index.html 的 --header-bg / --primary-dark 一致）。
type nativeTitleBarColours struct {
	caption [3]byte
	text    [3]byte
	border  [3]byte
}

var nativeTitleBarThemes = map[string]nativeTitleBarColours{
	"light": {caption: [3]byte{0x9a, 0x5a, 0x08}, text: [3]byte{0xff, 0xff, 0xff}, border: [3]byte{0x7c, 0x47, 0x05}},
	"eye":   {caption: [3]byte{0x96, 0x60, 0x0a}, text: [3]byte{0xff, 0xff, 0xff}, border: [3]byte{0x85, 0x4d, 0x0e}},
	"dark":  {caption: [3]byte{0x78, 0x35, 0x0f}, text: [3]byte{0xff, 0xff, 0xff}, border: [3]byte{0x92, 0x40, 0x0e}},
}

// applyNativeWindowTheme 让收银窗口的非客户区（原生标题栏）跟随网页皮肤配色。
func applyNativeWindowTheme(win *application.WebviewWindow, theme string) {
	if win == nil {
		return
	}
	native := win.NativeWindow()
	if native == nil {
		return
	}
	colours, ok := nativeTitleBarThemes[theme]
	if !ok {
		colours = nativeTitleBarThemes["light"]
	}
	hwnd := uintptr(native)
	if w32.IsWindowsVersionAtLeast(10, 0, 22000) {
		// Windows 11：标题栏背景按皮肤主色绘制，文字与窗口按钮统一白色。
		w32.SetTitleBarDark(hwnd, true)
		w32.SetTitleBarColour(hwnd, w32.RGB(colours.caption[0], colours.caption[1], colours.caption[2]))
		w32.SetTitleTextColour(hwnd, w32.RGB(colours.text[0], colours.text[1], colours.text[2]))
		w32.SetBorderColour(hwnd, w32.RGB(colours.border[0], colours.border[1], colours.border[2]))
		return
	}
	// Windows 10 不支持自定义标题栏颜色，仅按皮肤切换深/浅色标题栏。
	w32.SetTitleBarDark(hwnd, theme == "dark")
}
