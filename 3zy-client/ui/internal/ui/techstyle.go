package ui

// Tech-style drawing helpers: clipped-corner panels, neon strokes, hover feedback, grid background.
// Ebitengine has no built-in widgets, so every shape is drawn with vector.Path / DrawFilledRect.

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Fallback tech colors (defaultLayout supplies these when IDC sends no theme; here they're just helper constants).
var (
	cNeonCyan   = color.RGBA{R: 0x22, G: 0xd3, B: 0xee, A: 0xff}
	cNeonBlue   = color.RGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0xff}
	cNeonPink   = color.RGBA{R: 0xf4, G: 0x72, B: 0xb8, A: 0xff}
	cDeepPanel  = color.RGBA{R: 0x0f, G: 0x17, B: 0x2a, A: 0xff}
	cDeepBase   = color.RGBA{R: 0x07, G: 0x0b, B: 0x16, A: 0xff}
	cMutedText  = color.RGBA{R: 0x8b, G: 0xa3, B: 0xc7, A: 0xff}
)

// isHover reports whether the cursor is inside a rectangle (in snapshot mode the cursor is at 0,0, which is harmless).
func (g *Game) isHover(r image.Rectangle) bool {
	x, y := ebiten.CursorPosition()
	return image.Pt(x, y).In(r)
}

// blend mixes c toward white (t>0 lightens) or black (t<0 darkens).
func blend(c color.RGBA, t float64) color.RGBA {
	r, g, b := float64(c.R), float64(c.G), float64(c.B)
	if t >= 0 {
		r += (255 - r) * t
		g += (255 - g) * t
		b += (255 - b) * t
	} else {
		r *= 1 + t
		g *= 1 + t
		b *= 1 + t
	}
	return color.RGBA{R: uint8(clampByte(r)), G: uint8(clampByte(g)), B: uint8(clampByte(b)), A: 0xff}
}

func clampByte(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// drawCutRect draws a tech panel with top-right and bottom-left corners cut.
func drawCutRect(screen *ebiten.Image, r image.Rectangle, cut float32, fill color.Color) {
	x0, y0 := float32(r.Min.X), float32(r.Min.Y)
	x1, y1 := float32(r.Max.X), float32(r.Max.Y)
	var p vector.Path
	p.MoveTo(x0+cut, y0)
	p.LineTo(x1, y0)
	p.LineTo(x1, y1-cut)
	p.LineTo(x1-cut, y1)
	p.LineTo(x0, y1)
	p.LineTo(x0, y0+cut)
	p.Close()
	var op vector.DrawPathOptions
	op.ColorScale.ScaleWithColor(fill)
	vector.FillPath(screen, &p, nil, &op)
}

// drawCutStroke strokes a clipped-corner panel (four edges + two diagonal cuts).
func drawCutStroke(screen *ebiten.Image, r image.Rectangle, cut float32, clr color.Color, width float32) {
	x0, y0 := float32(r.Min.X), float32(r.Min.Y)
	x1, y1 := float32(r.Max.X), float32(r.Max.Y)
	var p vector.Path
	p.MoveTo(x0+cut, y0)
	p.LineTo(x1, y0)
	p.LineTo(x1, y1-cut)
	p.LineTo(x1-cut, y1)
	p.LineTo(x0, y1)
	p.LineTo(x0, y0+cut)
	p.Close()
	var op vector.DrawPathOptions
	op.ColorScale.ScaleWithColor(clr)
	vector.StrokePath(screen, &p, &vector.StrokeOptions{Width: width}, &op)
}

// drawGrid draws a subtle tech grid inside a rectangle (semi-transparent lines).
func drawGrid(screen *ebiten.Image, r image.Rectangle, step int, clr color.Color) {
	c := color.RGBA{R: clr.(color.RGBA).R, G: clr.(color.RGBA).G, B: clr.(color.RGBA).B, A: 28}
	for x := r.Min.X + step; x < r.Max.X; x += step {
		vector.DrawFilledRect(screen, float32(x), float32(r.Min.Y), 1, float32(r.Dy()), c, false)
	}
	for y := r.Min.Y + step; y < r.Max.Y; y += step {
		vector.DrawFilledRect(screen, float32(r.Min.X), float32(y), float32(r.Dx()), 1, c, false)
	}
}

// drawGlowLine draws a neon line that fades at its ends (used as the selection indicator on the left).
func drawGlowLine(screen *ebiten.Image, x, y, h int, clr color.RGBA) {
	for i := 0; i < 3; i++ {
		a := uint8(0xff - i*70)
		c := color.RGBA{R: clr.R, G: clr.G, B: clr.B, A: a}
		vector.DrawFilledRect(screen, float32(x+i*2), float32(y), 2, float32(h), c, false)
	}
}

// drawCornerBrackets draws decorative HUD-style brackets at the four corners.
func drawCornerBrackets(screen *ebiten.Image, r image.Rectangle, len, th int, clr color.Color) {
	x0, y0, x1, y1 := float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y)
	l, t := float32(len), float32(th)
	// top-left
	vector.DrawFilledRect(screen, x0, y0, l, t, clr, false)
	vector.DrawFilledRect(screen, x0, y0, t, l, clr, false)
	// top-right
	vector.DrawFilledRect(screen, x1-l, y0, l, t, clr, false)
	vector.DrawFilledRect(screen, x1-t, y0, t, l, clr, false)
	// bottom-left
	vector.DrawFilledRect(screen, x0, y1-t, l, t, clr, false)
	vector.DrawFilledRect(screen, x0, y1-l, t, l, clr, false)
	// bottom-right
	vector.DrawFilledRect(screen, x1-l, y1-t, l, t, clr, false)
	vector.DrawFilledRect(screen, x1-t, y1-l, t, l, clr, false)
}
