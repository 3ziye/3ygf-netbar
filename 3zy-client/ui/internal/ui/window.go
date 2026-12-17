package ui

// Custom game-style window header replacing the system title bar.
// main.go calls SetWindowDecorated(false); this file handles drag-to-move, minimize/close buttons, and tech-style drawing.

import (
	"errors"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// ErrWindowClosed is returned by Update when the user clicks the custom title bar's close button; main exits cleanly on it.
var ErrWindowClosed = errors.New("window closed by titlebar")

const titleBarH = 40

// Window drag state
type dragState struct {
	dragging bool
	offsetX  int
	offsetY  int
}

// onTitleBarPointerDown records the window position and cursor offset on title-bar press.
// When maximized, restore the window first (a maximized window on Windows can't be repositioned directly).
func (g *Game) onTitleBarPointerDown() {
	x, y := ebiten.CursorPosition()
	if y < 0 || y >= titleBarH || x < 0 || x >= screenW {
		return
	}
	// Don't start a drag from the button area.
	if x >= screenW-3*titleBtnW {
		return
	}
	if ebiten.IsWindowMaximized() {
		// After restore, the cursor's logical position changes; recompute the offset from the restored window position.
		ebiten.RestoreWindow()
	}
	wx, wy := ebiten.WindowPosition()
	// CursorPosition returns logical coords (0..screenW); WindowPosition is in physical pixels.
	// When the window is scaled/maximized, convert proportionally or dragging will "jump".
	px, py := g.cursorPhysical()
	g.winDrag.dragging = true
	g.winDrag.offsetX = px - wx
	g.winDrag.offsetY = py - wy
}

// cursorPhysical converts the cursor's logical coordinates to window physical-pixel coordinates.
func (g *Game) cursorPhysical() (int, int) {
	lw, lh := ebiten.CursorPosition()
	w, h := ebiten.WindowSize()
	if w <= 0 || h <= 0 {
		return lw, lh
	}
	return int(float64(lw) * float64(w) / float64(screenW)),
		int(float64(lh) * float64(h) / float64(screenH))
}

// updateWindowDrag handles drag-to-move and button clicks.
func (g *Game) updateWindowDrag() {
	if g.winDrag.dragging {
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			px, py := g.cursorPhysical()
			ebiten.SetWindowPosition(px-g.winDrag.offsetX, py-g.winDrag.offsetY)
		} else {
			g.winDrag.dragging = false
		}
	}
}

// setWindowButtons registers the title-bar right-side button hit areas (called by Draw; coords in logical resolution).
func (g *Game) registerTitleBarButtons(th ThemeColors) {
	// Close button
	closeR := image.Rect(screenW-titleBtnW, 0, screenW, titleBarH)
	g.clickables = append(g.clickables, clickable{rect: closeR, on: func() { g.closeRequested = true }})
	// Minimize: Ebitengine v2.10 provides a native API (main.go enables window resizing mode).
	minR := image.Rect(screenW-2*titleBtnW, 0, screenW-titleBtnW, titleBarH)
	g.clickables = append(g.clickables, clickable{rect: minR, on: func() { ebiten.MinimizeWindow() }})
	// Maximize/restore: trust the engine's real state to keep custom and system state in sync.
	maxR := image.Rect(screenW-3*titleBtnW, 0, screenW-2*titleBtnW, titleBarH)
	g.clickables = append(g.clickables, clickable{rect: maxR, on: func() {
		if ebiten.IsWindowMaximized() {
			ebiten.RestoreWindow()
		} else {
			ebiten.MaximizeWindow()
		}
	}})
}

const titleBtnW = 46

// drawTitleBar draws the custom title bar: tech logo + app name + drag area on the left, minimize/maximize/close on the right.
func (g *Game) drawTitleBar(screen *ebiten.Image, th ThemeColors) {
	// Background: a tech shade darker than the top bar
	bg := blend(cDeepBase, -0.1)
	vector.DrawFilledRect(screen, 0, 0, screenW, titleBarH, bg, false)
	// Neon separator line at the bottom
	vector.DrawFilledRect(screen, 0, titleBarH-2, screenW, 2, th.Primary, false)
	// Left decoration: clipped-corner block + vertical line
	drawCutRect(screen, image.Rect(10, 8, 30, 32), 4, th.Primary)
	vector.DrawFilledRect(screen, 18, 14, 4, 12, cWhite, false)
	g.drawText(screen, g.appName, 42, 11, 16, th.Text)
	// Center tech decoration: double lines + diamond nodes (drag area)
	vector.DrawFilledRect(screen, float32(screenW/2-150), float32(titleBarH/2-1), 300, 1, th.Border, false)
	for i := 0; i < 5; i++ {
		x := screenW/2 - 100 + i*50
		vector.DrawFilledRect(screen, float32(x), float32(titleBarH/2-3), 6, 6, th.Primary, false)
	}

	// Three buttons on the right (change color on hover)
	buttons := []struct {
		x    int
		kind string
	}{
		{screenW - 3*titleBtnW, "min"},
		{screenW - 2*titleBtnW, "max"},
		{screenW - titleBtnW, "close"},
	}
	for _, b := range buttons {
		r := image.Rect(b.x, 0, b.x+titleBtnW, titleBarH)
		hover := g.isHover(r)
		btnBg := th.Surface
		if hover {
			if b.kind == "close" {
				btnBg = cWarn
			} else {
				btnBg = th.Primary
			}
		}
		vector.DrawFilledRect(screen, float32(r.Min.X), 0, titleBtnW, titleBarH, btnBg, false)
		// Icons (self-drawn geometry, no font glyph dependency)
		cx, cy := b.x+titleBtnW/2, titleBarH/2
		iconClr := th.Text
		if hover {
			iconClr = cWhite
		}
		switch b.kind {
		case "min":
			vector.DrawFilledRect(screen, float32(cx-7), float32(cy+3), 14, 2, iconClr, false)
		case "max":
			if ebiten.IsWindowMaximized() {
				// Restore icon: two overlapping small squares.
				vector.DrawFilledRect(screen, float32(cx-8), float32(cy-6), 10, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-8), float32(cy-6), 2, 10, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-8), float32(cy+4), 10, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx+2), float32(cy-6), 2, 10, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-4), float32(cy-9), 11, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx+5), float32(cy-9), 2, 11, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-4), float32(cy+1), 11, 2, iconClr, false)
			} else {
				vector.DrawFilledRect(screen, float32(cx-7), float32(cy-7), 14, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-7), float32(cy+5), 14, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx-7), float32(cy-7), 2, 14, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx+5), float32(cy-7), 2, 14, iconClr, false)
			}
		case "close":
			vector.DrawFilledRect(screen, float32(cx-6), float32(cy-1), 12, 2, iconClr, false)
			// X shape: two diagonals approximated with small blocks
			for i := 0; i < 6; i++ {
				vector.DrawFilledRect(screen, float32(cx-6+i), float32(cy-6+i), 2, 2, iconClr, false)
				vector.DrawFilledRect(screen, float32(cx+5-i), float32(cy-6+i), 2, 2, iconClr, false)
			}
		}
	}
	g.registerTitleBarButtons(th)
}

// titleBarDragJustPressed is called by Update to start dragging on a title-bar press.
func titleBarDragJustPressed() bool {
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return false
	}
	_, y := ebiten.CursorPosition()
	return y >= 0 && y < titleBarH
}
