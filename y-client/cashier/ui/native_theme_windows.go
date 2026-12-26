//go:build wails && windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// nativeTitleBarColours 是三套皮肤对应的原生标题栏配色（与 index.html 的顶栏及 portal-ui 配色一致）。
type nativeTitleBarColours struct {
	caption [3]byte
	text    [3]byte
	border  [3]byte
	dark    bool
}

var nativeTitleBarThemes = map[string]nativeTitleBarColours{
	"light": {caption: [3]byte{0xff, 0xff, 0xff}, text: [3]byte{0x0f, 0x17, 0x2a}, border: [3]byte{0xd8, 0xe1, 0xec}, dark: false},
	"eye":   {caption: [3]byte{0xff, 0xfd, 0xf7}, text: [3]byte{0x2c, 0x2a, 0x22}, border: [3]byte{0xdd, 0xd3, 0xbc}, dark: false},
	"dark":  {caption: [3]byte{0x12, 0x20, 0x3a}, text: [3]byte{0xe2, 0xe8, 0xf0}, border: [3]byte{0x1e, 0x29, 0x3b}, dark: true},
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
		// Windows 11：标题栏按皮肤顶栏配色绘制，深色皮肤用白色文字/窗口按钮，浅色皮肤用深色。
		w32.SetTitleBarDark(hwnd, colours.dark)
		w32.SetTitleBarColour(hwnd, w32.RGB(colours.caption[0], colours.caption[1], colours.caption[2]))
		w32.SetTitleTextColour(hwnd, w32.RGB(colours.text[0], colours.text[1], colours.text[2]))
		w32.SetBorderColour(hwnd, w32.RGB(colours.border[0], colours.border[1], colours.border[2]))
		return
	}
	// Windows 10 不支持自定义标题栏颜色，仅按皮肤切换深/浅色标题栏。
	w32.SetTitleBarDark(hwnd, colours.dark)
}
