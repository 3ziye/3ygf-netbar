package ui

// Content-area rendering: only "optional submenu + game list".
// The top-level menu form is decided by IDC menu_tree:
//   - group -> submenu bar on top + game grid
//   - list  -> game grid directly
//   - web   -> web entry card (click opens the browser)
// Extra content such as "N games total", the "featured/popular/new/top-rated" sort row,
// recommendations and rankings is no longer shown.

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// contentPage draws the content area (no banner; the banner is drawn first in Draw).
func (g *Game) contentPage(screen *ebiten.Image, L *LayoutCfg, th ThemeColors, areaTop int) {
	if g.webTarget != "" {
		g.drawWebPage(screen, th, areaTop)
		return
	}
	if len(g.activeSubLinks) > 0 {
		g.drawGroupPage(screen, th, areaTop)
		return
	}
	g.drawGridPage(screen, th, areaTop)
}

// ─────────────────────────── Submenu + Game Grid ───────────────────────────

func (g *Game) drawGroupPage(screen *ebiten.Image, th ThemeColors, areaTop int) {
	// Submenu bar (single selection: activeSubID)
	subTop := areaTop
	x := contentX
	for _, sub := range g.activeSubLinks {
		if !sub.Enabled {
			continue
		}
		label := sub.Label
		w := 28 + len([]rune(label))*16
		r := image.Rect(x, subTop, x+w, subTop+34)
		active := g.activeSubID == sub.ID
		hover := g.isHover(r)
		bg := th.Surface
		if active {
			bg = th.Primary
		} else if hover {
			bg = blend(th.Surface, 0.12)
		}
		drawCutRect(screen, r, 7, bg)
		stroke := th.Border
		if active || hover {
			stroke = th.Primary
		}
		drawCutStroke(screen, r, 7, stroke, 1)
		fg := th.Text
		if active {
			fg = cDeepBase
		}
		g.drawText(screen, label, r.Min.X+r.Dx()/2, r.Min.Y+8, 14, fg, true)
		n := sub
		g.clickables = append(g.clickables, clickable{rect: r, on: func() { g.onSubNode(n) }})
		x += w + 10
	}

	gridTop := subTop + 48
	g.drawGameGrid(screen, th, gridTop)
}

// ─────────────────────────── Direct Game Grid ───────────────────────────

func (g *Game) drawGridPage(screen *ebiten.Image, th ThemeColors, areaTop int) {
	g.drawGameGrid(screen, th, areaTop)
}

// drawGameGrid draws the game-card grid plus the scrollbar on the right.
// The scrollbar position is derived from scrollY / maxScroll and moves with the content.
func (g *Game) drawGameGrid(screen *ebiten.Image, th ThemeColors, gridTop int) {
	if len(g.visible) == 0 {
		g.drawEmptyState(screen, th, gridTop)
		return
	}
	cols := gridCols
	cw := (contentW - (cols-1)*12) / cols
	ch := 112
	bottom := screenH - footerH - 8
	for i, item := range g.visible {
		row, col := i/cols, i%cols
		x := contentX + col*(cw+12)
		y := gridTop + row*(ch+12) - int(g.scrollY)
		if y >= bottom || y+ch <= gridTop {
			continue
		}
		g.drawGameCard(screen, item, image.Rect(x, y, x+cw, y+ch), th, i)
	}
	g.drawScrollbar(screen, th, gridTop, bottom)
}

// drawScrollbar draws a tech-style scrollbar on the right of the content area.
// It appears only when content exceeds the visible area; thumb position = scrollY / maxScroll.
func (g *Game) drawScrollbar(screen *ebiten.Image, th ThemeColors, top, bottom int) {
	max := g.maxScroll()
	if max <= 0 {
		return
	}
	const barW = 6
	barX := contentX + contentW - barW + 2
	trackH := bottom - top
	vector.DrawFilledRect(screen, float32(barX), float32(top), barW, float32(trackH), blend(th.Surface, -0.2), false)

	// Thumb height is proportional to the visible fraction; min 40px keeps it clickable.
	total := trackH + int(max)
	thumbH := trackH * trackH / total
	if thumbH < 40 {
		thumbH = 40
	}
	if thumbH > trackH {
		thumbH = trackH
	}
	thumbY := top + int(float64(trackH-thumbH)*g.scrollY/max)
	vector.DrawFilledRect(screen, float32(barX), float32(thumbY), barW, float32(thumbH), th.Primary, false)
}

// ─────────────────────────── Web Node ───────────────────────────

func (g *Game) drawWebPage(screen *ebiten.Image, th ThemeColors, areaTop int) {
	card := image.Rect(contentX, areaTop, contentX+contentW, screenH-footerH-28)
	drawCutRect(screen, card, 18, blend(th.Surface, -0.1))
	drawCutStroke(screen, card, 18, th.Primary, 2)
	drawCornerBrackets(screen, card, 22, 2, th.Accent)

	// Browser-style address bar
	bar := image.Rect(card.Min.X+20, card.Min.Y+20, card.Max.X-20, card.Min.Y+58)
	drawCutRect(screen, bar, 8, blend(th.Surface, 0.05))
	g.drawText(screen, "WEB  "+g.webTarget, bar.Min.X+16, bar.Min.Y+12, 15, th.SubText)
	g.drawText(screen, "网页游戏", card.Min.X+24, card.Min.Y+82, 24, th.Text)
	g.drawText(screen, "点击下方按钮在浏览器中打开", card.Min.X+24, card.Min.Y+120, 14, th.SubText)

	target := g.webTarget
	btn := image.Rect(card.Min.X+24, card.Min.Y+156, card.Min.X+184, card.Min.Y+196)
	g.drawTechButton(screen, btn, "打开网页", 16, th.Primary, cDeepBase, th.Primary, func() { g.openTarget(target) })
}

// ─────────────────────────── Game Card ───────────────────────────

func (g *Game) drawGameCard(screen *ebiten.Image, item map[string]any, r image.Rectangle, th ThemeColors, idx int) {
	hover := g.isHover(r)
	bg := blend(th.Surface, -0.08)
	if hover {
		bg = blend(th.Surface, 0.06)
	}
	drawCutRect(screen, r, 12, bg)
	strokeClr := th.Border
	if hover {
		strokeClr = th.Primary
	}
	drawCutStroke(screen, r, 12, strokeClr, 1)

	name := str(item, "name")
	iconSize := 56
	iconR := image.Rect(r.Min.X+(r.Dx()-iconSize)/2, r.Min.Y+10, r.Min.X+(r.Dx()+iconSize)/2, r.Min.Y+10+iconSize)
	iconClr := th.Primary
	if idx%3 == 1 {
		iconClr = th.Accent
	} else if idx%3 == 2 {
		iconClr = th.Hot
	}
	drawCutRect(screen, iconR, 8, iconClr)
	initial := "游"
	if rr := []rune(name); len(rr) > 0 {
		initial = string(rr[0])
	}
	g.drawText(screen, initial, iconR.Min.X+iconR.Dx()/2, iconR.Min.Y+14, 26, cWhite, true)

	// Web-entry badge
	if str(item, "launch_type") == "url" {
		g.drawGlobeIcon(screen, iconR.Max.X-16, iconR.Min.Y-6, 16, th.Primary)
	}
	// Name
	nameY := iconR.Max.Y + 6
	g.drawText(screen, ellipsis(name, 10), r.Min.X+r.Dx()/2, nameY, 14, th.Text, true)
	// Subtitle: prefer developer
	sub2 := str(item, "developer")
	if sub2 == "" {
		sub2 = str(item, "category")
	}
	if sub2 == "" {
		sub2 = str(item, "code")
	}
	if sub2 != "" {
		g.drawText(screen, sub2, r.Min.X+r.Dx()/2, nameY+19, 11, th.SubText, true)
	}
	id, nm := str(item, "id"), name
	g.clickables = append(g.clickables, clickable{rect: r, on: func() { g.onEntryClick(id, nm) }})
}

// drawEmptyState draws the empty-result hint (HUD-style frame + text).
func (g *Game) drawEmptyState(screen *ebiten.Image, th ThemeColors, top int) {
	r := image.Rect(contentX, top+40, contentX+contentW, top+220)
	drawCutRect(screen, r, 20, blend(th.Surface, -0.12))
	drawCutStroke(screen, r, 20, th.Border, 1)
	drawCornerBrackets(screen, r, 24, 2, th.Primary)
	cx := r.Min.X + r.Dx()/2
	g.drawText(screen, "◇", cx, r.Min.Y+34, 40, th.Primary, true)
	g.drawText(screen, "该分类暂无内容", cx, r.Min.Y+92, 20, th.Text, true)
	g.drawText(screen, "可在 IDC 后台配置资源，或点击左侧其它菜单", cx, r.Min.Y+126, 14, th.SubText, true)
}

// maxScrollForPage computes the scroll limit for the current page (used by Update's wheel handling).
func (g *Game) maxScrollForPage() float64 {
	n := len(g.visible)
	if n == 0 {
		return 0
	}
	top := contentTop + titleBarH + g.bannerOffset
	if len(g.activeSubLinks) > 0 {
		top += 48 // submenu bar height
	}
	bottom := screenH - footerH - 8
	rows := (n + gridCols - 1) / gridCols
	total := float64(rows*(112 + 12))
	visible := float64(bottom - top)
	if total <= visible {
		return 0
	}
	return total - visible
}

// Helpers reused across pages for theme colors (avoid redefining them in each file).
var _ = fmt.Sprintf
var _ = color.RGBA{}
var _ = vector.DrawFilledRect
