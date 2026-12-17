// Package gui is the Ebitengine UI of the server dashboard:
// four views: connection topology / client list / layer3 P2P / service status.
package gui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"netbar-server/internal/dashboard"
)

// Color palette (dark theme, consistent with the portald /status page).
var (
	cBg      = color.RGBA{0x0b, 0x11, 0x20, 0xff}
	cPanel   = color.RGBA{0x11, 0x1b, 0x2e, 0xff}
	cPanelHi = color.RGBA{0x1e, 0x29, 0x3b, 0xff}
	cBorder  = color.RGBA{0x1e, 0x29, 0x3b, 0xff}
	cText    = color.RGBA{0xe2, 0xe8, 0xf0, 0xff}
	cSub     = color.RGBA{0x94, 0xa3, 0xb8, 0xff}
	cGreen   = color.RGBA{0x22, 0xc5, 0x5e, 0xff}
	cRed     = color.RGBA{0xef, 0x44, 0x44, 0xff}
	cBlue    = color.RGBA{0x3b, 0x82, 0xf6, 0xff}
	cAmber   = color.RGBA{0xf5, 0x9e, 0x0b, 0xff}
)

// errSnapshotDone is the normal exit signal in snapshot mode.
var errSnapshotDone = errors.New("snapshot done")

// ErrSnapshotDone lets main tell whether RunGame exited normally in snapshot mode.
var ErrSnapshotDone = errSnapshotDone

// Game is the Ebitengine game object: polling data + view switching + screenshot.
type Game struct {
	poller *dashboard.Poller
	snap   dashboard.Snapshot

	src    *text.GoTextFaceSource
	faces  map[int]text.Face
	view   int // 0 topology 1 machines 2 layer3 3 services
	frames int

	snapshotPath    string
	snapshotFrame   int
	snapshotPending bool
	snapshotDone    bool

	width  int
	height int
}

// ViewNames are the view titles (in tab order).
var ViewNames = []string{"连接拓扑", "客户机列表", "layer3 P2P", "服务状态"}

// New creates the UI. fontData is TTF content (may be empty; falls back to built-in box glyphs).
func New(poller *dashboard.Poller, fontData []byte, width, height int) (*Game, error) {
	g := &Game{
		poller: poller,
		width:  width,
		height: height,
	}
	if len(fontData) > 0 {
		src, err := text.NewGoTextFaceSource(bytes.NewReader(fontData))
		if err == nil {
			g.src = src
		} else {
			log.Printf("字体解析失败: %v", err)
		}
	}
	g.faces = map[int]text.Face{}
	for _, s := range []int{11, 12, 13, 14, 16, 18, 22, 28} {
		g.faces[s] = g.face(s)
	}
	return g, nil
}

func (g *Game) face(size int) text.Face {
	if g.src == nil {
		return nil
	}
	return &text.GoTextFace{Source: g.src, Size: float64(size)}
}

// SetSnapshot enables screenshot mode: save a PNG after frame frames, then exit.
func (g *Game) SetSnapshot(path string, frame int) {
	g.snapshotPath = path
	g.snapshotFrame = frame
}

// SetView sets the initial view (0 topology 1 machines 2 layer3 3 services).
func (g *Game) SetView(v int) {
	if v >= 0 && v < len(ViewNames) {
		g.view = v
	}
}

// Layout implements the engine interface.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.width, g.height
}

// Update runs each frame: poll for data, switch views on keypress, check snapshot condition.
func (g *Game) Update() error {
	g.frames++
	g.snap = g.poller.Get()

	// Number keys 1-4 switch views.
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4} {
		if inpututil.IsKeyJustPressed(key) {
			g.view = i
		}
	}
	// Mouse click on a top tab.
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		mx, my := ebiten.CursorPosition()
		for i := range ViewNames {
			x, y, w, h := g.tabRect(i)
			if mx >= x && mx <= x+w && my >= y && my <= y+h {
				g.view = i
			}
		}
	}

	// Snapshot mode: Draw saves the PNG once the target frame is reached (the frame buffer is unavailable in Update);
	// the next frame returns the exit signal.
	if g.snapshotPath != "" && g.frames >= g.snapshotFrame {
		g.snapshotPending = true
	}
	if g.snapshotDone {
		return errSnapshotDone
	}
	return nil
}

// saveSnapshotPNG reads back the whole frame and saves a PNG (one GPU readback via ReadPixels; row order matches coordinates).
func (g *Game) saveSnapshotPNG(screen *ebiten.Image) error {
	bounds := screen.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	raw := make([]byte, 4*w*h)
	screen.ReadPixels(raw)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+w*4], raw[y*w*4:(y+1)*w*4])
	}
	f, err := os.Create(g.snapshotPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return err
	}
	log.Printf("看板截图已保存: %s (%dx%d)", g.snapshotPath, w, h)
	return nil
}

// Draw renders each frame.
func (g *Game) Draw(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 0, 0, float32(g.width), float32(g.height), cBg, false)
	g.drawHeader(screen)
	switch g.view {
	case 0:
		g.drawTopology(screen)
	case 1:
		g.drawMachines(screen)
	case 2:
		g.drawLayer3(screen)
	case 3:
		g.drawServices(screen)
	}
	g.drawFooter(screen)

	// Snapshot mode: save on a fully rendered frame.
	if g.snapshotPending {
		g.snapshotPending = false
		if err := g.saveSnapshotPNG(screen); err != nil {
			log.Printf("截图失败: %v", err)
		}
		g.snapshotPath = ""
		g.snapshotDone = true
	}
}

// ---------- Basic drawing helpers ----------

// T draws text at (x, y) (y is the top of the text). Skipped when the font is nil (no-font environment).
func (g *Game) T(dst *ebiten.Image, s string, x, y float32, size int, clr color.Color) {
	f, ok := g.faces[size]
	if !ok || f == nil {
		return
	}
	opts := &text.DrawOptions{}
	opts.GeoM.Translate(float64(x), float64(y))
	opts.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, s, f, opts)
}

// TW measures text width.
func (g *Game) TW(s string, size int) float32 {
	f, ok := g.faces[size]
	if !ok || f == nil {
		return float32(len(s)) * float32(size) * 0.9 // fallback estimate
	}
	w := text.Advance(s, f)
	return float32(w)
}

func rect(dst *ebiten.Image, x, y, w, h float32, fill, border color.Color) {
	if fill != nil {
		vector.DrawFilledRect(dst, x, y, w, h, fill, false)
	}
	if border != nil {
		vector.StrokeRect(dst, x, y, w, h, 1, border, false)
	}
}

// statusColor: up=green degraded=amber down=red, others gray.
func statusColor(s string) color.Color {
	switch normStatus(s) {
	case "up":
		return cGreen
	case "degraded":
		return cAmber
	case "down":
		return cRed
	}
	return cSub
}

// normStatus normalizes status words from various services to up/degraded/down.
// portald /api/connections uses online/offline; health probes use up/degraded/down.
func normStatus(s string) string {
	switch strings.ToLower(s) {
	case "up", "online", "ok", "connected":
		return "up"
	case "degraded", "slow":
		return "degraded"
	case "down", "offline", "failed", "error":
		return "down"
	}
	return strings.ToLower(s)
}

// ---------- Top tabs and bottom status bar ----------

func (g *Game) tabRect(i int) (int, int, int, int) {
	return 220 + i*150, 12, 140, 32
}

func (g *Game) drawHeader(screen *ebiten.Image) {
	g.T(screen, "3zy-server看板", 20, 18, 18, cText)
	for i, name := range ViewNames {
		x, y, w, h := g.tabRect(i)
		active := g.view == i
		fill := cPanel
		if active {
			fill = cPanelHi
		}
		rect(screen, float32(x), float32(y), float32(w), float32(h), fill, cBorder)
		clr := cSub
		if active {
			clr = cText
		}
		g.T(screen, fmt.Sprintf("%d %s", i+1, name), float32(x)+12, float32(y)+9, 14, clr)
	}
	if !g.snap.UpdatedAt.IsZero() {
		age := time.Since(g.snap.UpdatedAt).Round(time.Second)
		g.T(screen, "数据更新于 "+age.String()+" 前", float32(g.width)-220, 20, 13, cSub)
	}
}

func (g *Game) drawFooter(screen *ebiten.Image) {
	g.T(screen, "按 1-4 或点击标签切换视图 · 绿色在线 / 黄色降级 / 红色离线 · 每 2 秒自动刷新", 20, float32(g.height)-24, 12, cSub)
}

// ---------- Common: data-unavailable banner ----------

func (g *Game) errBanner(screen *ebiten.Image, title, msg string) {
	rect(screen, 20, 80, float32(g.width)-40, 70, color.RGBA{0x3b, 0x15, 0x18, 0xff}, cRed)
	g.T(screen, title, 36, 94, 16, cRed)
	g.T(screen, msg, 36, 120, 13, cSub)
}
