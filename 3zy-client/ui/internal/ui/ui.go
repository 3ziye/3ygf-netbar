package ui

// Main UI: game menu + skins + i18n + OEM + session + call staff/orders + update progress.
// Built on Ebitengine with no built-in widgets; buttons and cards are self-drawn rectangles + text.
// All data comes from the local Go daemon (guardiand); see internal/client.

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"netbar-ui/internal/client"
)

const (
	screenW     = 1280
	screenH     = 720
	warnSeconds = 300 // warn when 5 minutes remain
	warnBalance = 5.0 // warn when balance drops below 5

	// Geometry of the five regions (see screenshot: top bar + left menu + content area + bottom ad)
	sidebarW   = 168 // left menu width
	headerH    = 64  // top bar height
	footerH    = 72  // bottom ad height
	contentX   = sidebarW + 16
	contentW   = screenW - contentX - 16
	contentTop = headerH + 12
)

var (
	cWarn  = color.RGBA{R: 0xf8, G: 0x71, B: 0x71, A: 0xff} // warning red
	cOk    = color.RGBA{R: 0x94, G: 0xa3, B: 0xb8, A: 0xff} // secondary text
	cWhite = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// errSnapshotDone is the normal exit signal in snapshot mode, returned by Update to stop the engine loop.
var errSnapshotDone = errors.New("snapshot done")

// ErrSnapshotDone lets main tell whether RunGame exited normally in snapshot mode.
var ErrSnapshotDone = errSnapshotDone

type clickable struct {
	rect image.Rectangle
	on   func()
}

type Game struct {
	cli    *client.Client
	events chan client.Event

	fontSrc *text.GoTextFaceSource
	faces   map[float64]*text.GoTextFace

	i18n  *I18n
	skins *SkinManager

	appName   string
	statusMsg string
	loaded    bool

	// layout is the IDC-delivered UI layout config (colors + five regions); built-in default if absent.
	layout *LayoutCfg
	// menuTree is the IDC-delivered menu tree; when non-empty it replaces layout.Sidebar/Categories for the sidebar and content structure.
	menuTree []MenuNode
	// activeSubLinks are the submenu items of the current group; activeSubID is the selected submenu ID (empty = all).
	activeSubLinks []MenuNode
	activeSubID    string
	// webTarget is the current web node URL (non-empty means the content area shows a web entry).
	webTarget string

	// menu is the unified entry list: internet-cafe games + common software + web entries.
	menu []map[string]any
	// activeCategory is the current category (empty = all), set by the sidebar, content tabs, or search keywords.
	activeCategory string
	// activeLinkID is the single selected sidebar ID, so multiple items in one category don't highlight together.
	activeLinkID string
	// activeFilters are the categories to show after clicking a sidebar item (multiple allowed); empty means filter by the single activeCategory.
	activeFilters []string
	// activeGameIDs, when non-empty, filters by an explicit ID list (takes priority over category filtering).
	activeGameIDs []string
	// activeSort is the current sort mode (featured/popular/new/top-rated).
	activeSort string
	// searchQuery is the current search input; searchFocus indicates whether the box has focus.
	searchQuery string
	searchFocus bool
	// activeKeyword is the search term pinned after clicking a recommended keyword.
	activeKeyword string
	// visible is the entry list after category + search filtering and sorting.
	visible []map[string]any

	// detailID is the entry whose detail page is open (empty = none).
	// Clicking a card opens the detail page first; only its launch button actually starts the program/opens the page.
	detailID string

	remaining     int
	balance       float64
	sessionStatus string

	updateText   string
	scrollY      float64
	second       float64
	alertMsg     string // billing alert banner (low balance / low time)
	bannerOffset int    // height taken by the banner; the content area shifts down to avoid overlap

	// Built-in screenshot support (for verifying rendering)
	snapshotPath  string
	snapshotFrame int
	frames        int
	onSnapshot    func()
	pendingSidebarID string // snapshot verification: sidebar ID to select after startup

	// Custom window-header state
	winDrag        dragState
	closeRequested bool
	snapshotDone  bool // screenshot saved, waiting to exit

	clickables []clickable
}

func NewGame(cli *client.Client, events chan client.Event) *Game {
	g := &Game{
		cli:       cli,
		events:    events,
		faces:     map[float64]*text.GoTextFace{},
		appName:   "NetBar Client",
		statusMsg: "连接守护服务中...",
		layout:    defaultLayout(),
	}
	g.fontSrc = loadFontSource()
	if g.fontSrc == nil {
		log.Println("未找到可用中文字体，界面文字将不显示（见 internal/ui/font.go）")
	}
	return g
}

// AppTitle returns the window title (default before bootstrap, server-configured name after OEM is applied).
func (g *Game) AppTitle() string { return g.appName }

func (g *Game) face(size float64) *text.GoTextFace {
	if g.fontSrc == nil {
		return nil
	}
	if f, ok := g.faces[size]; ok {
		return f
	}
	f := &text.GoTextFace{Source: g.fontSrc, Size: size}
	g.faces[size] = f
	return f
}

// SnapshotPath, when non-empty, makes the UI take a screenshot after the given frame count and exit, for verifying rendering.
// Passed via the -snapshot flag; empty disables it.
func (g *Game) SnapshotPath() string { return g.snapshotPath }

// SetSnapshot enables snapshot mode: save a PNG after frame frames and exit.
func (g *Game) SetSnapshot(path string, frame int) {
	g.snapshotPath = path
	g.snapshotFrame = frame
}

// OpenDetail makes the UI open an entry's detail page at startup (for snapshot verification).
func (g *Game) OpenDetail(id string) {
	g.detailID = id
}

// SelectSidebar makes the UI select a sidebar item at startup (for snapshot verification).
// If config hasn't loaded yet, it records the ID and selects it after applyLayout.
func (g *Game) SelectSidebar(id string) {
	g.pendingSidebarID = id
	g.trySelectPendingSidebar()
}

// trySelectPendingSidebar simulates a sidebar click once layout/menu are ready.
// The IDC menu tree takes priority (onMenuNode expands the submenu); otherwise it falls back to layout.sidebar.
func (g *Game) trySelectPendingSidebar() {
	// Don't consume the pending ID before boot is ready: once menu_tree arrives, expand the submenu from the IDC tree.
	if g.pendingSidebarID == "" || g.layout == nil || !g.loaded {
		return
	}
	if len(g.menuTree) > 0 {
		for _, node := range g.menuTree {
			if node.ID == g.pendingSidebarID {
				g.onMenuNode(node)
				g.pendingSidebarID = ""
				return
			}
		}
	}
	for _, link := range g.layout.Sidebar {
		linkID := link.ID
		if linkID == "" {
			linkID = link.Category
		}
		if linkID == g.pendingSidebarID {
			g.onSidebarLink(link)
			g.pendingSidebarID = ""
			return
		}
	}
}

// snapshot saves a PNG when the target frame is reached.
// It reads the whole frame with Image.ReadPixels: one GPU read, two orders of magnitude faster than
// per-pixel At() (each At triggers a readback; 1280x720 would need 920k reads).
// Tested with Ebitengine v2.10: ReadPixels row order matches image coordinates (row 0 at top), so no flip is needed.
func (g *Game) snapshot(screen *ebiten.Image) {
	if g.snapshotPath == "" {
		return
	}
	g.frames++
	if g.frames < g.snapshotFrame {
		return
	}
	bounds := screen.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		g.snapshotPath = ""
		return
	}

	raw := make([]byte, 4*w*h)
	screen.ReadPixels(raw)

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+w*4], raw[y*w*4:(y+1)*w*4])
	}

	f, err := os.Create(g.snapshotPath)
	if err != nil {
		log.Printf("截图保存失败: %v", err)
		g.snapshotPath = ""
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Printf("截图编码失败: %v", err)
	} else {
		log.Printf("界面截图已保存: %s (%dx%d)", g.snapshotPath, w, h)
	}
	g.snapshotPath = ""
	g.snapshotDone = true
	// Trigger exit; main reads the exit flag.
	if g.onSnapshot != nil {
		g.onSnapshot()
	}
}

func (g *Game) Update() error {
	g.second += 1.0 / float64(ebiten.TPS())

	// Custom window header: drag to move + close request.
	g.updateWindowDrag()
	if titleBarDragJustPressed() {
		g.onTitleBarPointerDown()
	}
	if g.closeRequested {
		return ErrWindowClosed
	}

	// Consume background events without blocking
loop:
	for {
		select {
		case ev := <-g.events:
			g.handleEvent(ev)
		default:
			break loop
		}
	}

	// Local countdown and warnings
	if g.second >= 1.0 {
		g.second -= 1.0
		if g.sessionStatus == "active" && g.remaining > 0 {
			g.remaining--
		}
		if g.remaining == warnSeconds {
			g.statusMsg = "剩余时间不足 5 分钟，请及时续费"
		}
		if g.remaining == 0 && g.sessionStatus == "active" {
			g.statusMsg = "时间已到，请下机或联系网管"
		}
		g.updateText = computeUpdates(g.cli.Updates())
	}

	// Mouse wheel scrolls the game list
	if _, dy := ebiten.Wheel(); dy != 0 {
		g.scrollY = clampScroll(g.scrollY-dy*40, g.maxScroll())
	}

	// Search box keyboard input: accept characters only when focused.
	if g.searchFocus {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.searchFocus = false
		} else if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && len(g.searchQuery) > 0 {
			runes := []rune(g.searchQuery)
			g.searchQuery = string(runes[:len(runes)-1])
			g.refreshVisible()
		} else if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			g.searchFocus = false
			g.activeKeyword = g.searchQuery
			g.refreshVisible()
		} else {
			for _, r := range ebiten.AppendInputChars(nil) {
				g.searchQuery += string(r)
			}
			g.refreshVisible()
		}
	}

	// ESC closes the detail page when open.
	if g.detailID != "" && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.detailID = ""
	}

	// Click handling (clickables were generated by the previous Draw)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		pt := image.Pt(x, y)
		hit := false
		for _, c := range g.clickables {
			if pt.In(c.rect) {
				c.on()
				hit = true
				break
			}
		}
		// Clicking empty space clears search focus.
		if !hit {
			g.searchFocus = false
		}
	}
	// Exit the game loop after the snapshot is saved (expected in snapshot mode, not an error).
	if g.snapshotDone {
		return errSnapshotDone
	}
	return nil
}

// Layout fixes the internal logical resolution at 1280x720; the engine scales it to the actual window.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenW, screenH
}

func (g *Game) handleEvent(ev client.Event) {
	switch ev.Kind {
	case "boot":
		g.applyBoot(g.cli.Boot())
	case "session":
		g.applySession(g.cli.Session())
	case "command":
		g.statusMsg = ev.Message
	case "launch":
		if ev.OK {
			switch {
			case ev.PID > 0:
				g.statusMsg = fmt.Sprintf("启动: %s (PID %d)", ev.Name, ev.PID)
			case ev.Message != "":
				g.statusMsg = ev.Message
			default:
				g.statusMsg = "启动: " + ev.Name
			}
		} else {
			g.statusMsg = "启动失败: " + ev.Message
		}
	case "action":
		if ev.Message != "" {
			g.statusMsg = ev.Message
		}
	case "alert":
		g.alertMsg = ev.Message
		g.statusMsg = ev.Message
	case "error":
		g.statusMsg = ev.Message
	}
}

func (g *Game) applyBoot(boot map[string]any) {
	if boot == nil {
		return
	}
	oem, _ := boot["oem"].(map[string]any)
	defLang := "zh-CN"
	if oem != nil {
		if v := str(oem, "default_lang"); v != "" {
			defLang = v
		}
		if name := str(oem, "app_name"); name != "" {
			g.appName = name
			ebiten.SetWindowTitle(name)
		}
		if splash := str(oem, "splash_text"); splash != "" {
			g.statusMsg = splash
		}
	}
	g.i18n = LoadI18n(boot, defLang)
	g.skins = LoadSkins(boot)
	g.layout = parseLayout(boot)
	g.menuTree = parseMenuTree(boot)
	g.applyMenu(boot)
	g.scrollY = 0
	g.loaded = true
	g.trySelectPendingSidebar()
	if n := len(g.visible); n > 0 {
		g.statusMsg = fmt.Sprintf("%s · 菜单 %d 个", g.i18n.T("ready", "就绪"), n)
	} else {
		g.statusMsg = g.i18n.T("ready", "就绪")
	}
}

// applyMenu parses the unified menu entries and rebuilds category tabs.
// Supports two shapes: a menu array (with category/launch_type/target fields),
// and older servers that only send a games array.
func (g *Game) applyMenu(boot map[string]any) {
	if boot == nil {
		return
	}
	entries := []map[string]any{}
	if raw, ok := boot["menu"].([]any); ok {
		for _, item := range raw {
			if m, ok2 := item.(map[string]any); ok2 {
				entries = append(entries, m)
			}
		}
	}
	if len(entries) == 0 {
		// Older servers only send the games field.
		if raw, ok := boot["games"].([]any); ok {
			for _, item := range raw {
				if m, ok2 := item.(map[string]any); ok2 {
					m["category"] = "网吧游戏"
					m["launch_type"] = "file"
					entries = append(entries, m)
				}
			}
		}
	}
	g.menu = entries
	g.refreshVisible()
}

// refreshVisible filters entries by "category + search term" and reorders them by the active sort.
// Empty category = all; the search term comes from the input box or a clicked keyword; sort affects display order only.
func (g *Game) refreshVisible() {
	query := g.searchQuery
	if query == "" {
		query = g.activeKeyword
	}
	out := make([]map[string]any, 0, len(g.menu))
	for _, e := range g.menu {
		cat := str(e, "category")
		if cat == "" {
			cat = "网吧游戏"
		}
		// Explicit GameIDs take priority: show only the specified resources.
		if len(g.activeGameIDs) > 0 {
			found := false
			for _, id := range g.activeGameIDs {
				if str(e, "id") == id {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		} else if len(g.activeFilters) > 0 {
			matched := false
			for _, f := range g.activeFilters {
				if cat == f {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		} else if g.activeCategory != "" && cat != g.activeCategory {
			continue
		}
		if !hitKeyword(str(e, "name"), query) {
			continue
		}
		out = append(out, e)
	}
	// Sorting: popular by name, new by version descending, top-rated by name descending; featured keeps IDC's original order.
	switch g.activeSort {
	case "热门":
		sort.SliceStable(out, func(i, j int) bool { return str(out[i], "name") < str(out[j], "name") })
	case "最新":
		sort.SliceStable(out, func(i, j int) bool { return str(out[i], "version") > str(out[j], "version") })
	case "好评":
		sort.SliceStable(out, func(i, j int) bool { return str(out[i], "name") > str(out[j], "name") })
	}
	g.visible = out
	g.scrollY = clampScroll(g.scrollY, g.maxScroll())
}

func (g *Game) applySession(sess map[string]any) {
	if sess == nil {
		return
	}
	if v, ok := sess["remaining_seconds"].(float64); ok {
		g.remaining = int(v)
	}
	if v, ok := sess["balance"].(float64); ok {
		g.balance = v
	}
	if v, ok := sess["status"].(string); ok {
		g.sessionStatus = v
	}
}

// gridCols is the number of cards per row; card size follows the fixed logical resolution.
const gridCols = 6

func (g *Game) maxScroll() float64 {
	return g.maxScrollForPage()
}

func clampScroll(v, max float64) float64 {
	if v < 0 {
		return 0
	}
	if v > max {
		return max
	}
	return v
}

// Draw renders in the tech theme: custom title bar + top bar (with search) + sidebar + varying content page + bottom ad.
func (g *Game) Draw(screen *ebiten.Image) {
	g.clickables = g.clickables[:0]
	L := g.layout
	th := L.Theme
	fg := th.Text
	sub := th.SubText

	// ===== Canvas background + tech grid =====
	vector.DrawFilledRect(screen, 0, 0, screenW, screenH, th.Background, false)
	drawGrid(screen, image.Rect(sidebarW, titleBarH+headerH, screenW, screenH-footerH), 40, th.Border)

	// Billing alerts aren't shown as a content-area banner: the top session area turns red and the status bar shows the message.
	// The content area keeps only navigation and the game list to avoid occlusion.
	g.alertMsg = g.cli.Alert()
	g.bannerOffset = 0

	// ===== ⓪ Custom game-style window header =====
	g.drawTitleBar(screen, th)

	// ===== ① Top bar (logo + welcome + session + search + language/skin) =====
	hy := titleBarH
	vector.DrawFilledRect(screen, 0, float32(hy), screenW, headerH, th.Header, false)
	vector.DrawFilledRect(screen, 0, float32(hy+headerH-2), screenW, 2, th.Primary, false)

	g.drawText(screen, L.Header.Logo, 20, hy+10, 24, th.Primary)
	g.drawText(screen, L.Header.Welcome, 150, hy+18, 14, sub)
	// Session info
	warn := g.remaining > 0 && g.remaining < warnSeconds || (g.balance > 0.0 && g.balance < warnBalance)
	sc := fg
	if warn {
		sc = cWarn
	}
	h, m := g.remaining/60, g.remaining%60
	sess := fmt.Sprintf("余额 ￥%.2f · 剩余 %d:%02d", g.balance, h, m)
	if g.sessionStatus == "" {
		sess = "未上机"
		sc = sub
	}
	g.drawText(screen, sess, 330, hy+18, 14, sc)

	// Search moved to the top bar, next to the language/skin switch.
	searchW := 300
	searchX := screenW - 3*titleBtnW - searchW - 210
	searchRect := image.Rect(searchX, hy+6, searchX+searchW, hy+34)
	drawCutRect(screen, searchRect, 6, blend(th.Surface, -0.1))
	drawCutStroke(screen, searchRect, 6, th.Border, 1)
	g.drawSearchIcon(screen, searchRect.Min.X+10, searchRect.Min.Y+9, th.Primary)
	query := g.searchQuery
	if query == "" {
		query = g.activeKeyword
	}
	if query == "" {
		g.drawText(screen, L.Search.Placeholder, searchRect.Min.X+30, searchRect.Min.Y+8, 13, sub)
	} else {
		g.drawText(screen, query, searchRect.Min.X+30, searchRect.Min.Y+8, 13, fg)
	}
	// Draw a blinking text caret when focused (Ebitengine has no native input box; the caret must be self-drawn).
	if g.searchFocus && int(g.second*2)%2 == 0 {
		caretX := searchRect.Min.X + 30
		if query != "" {
			caretX += int(text.Advance(query, g.face(13)))
		}
		vector.DrawFilledRect(screen, float32(caretX+2), float32(searchRect.Min.Y+7), 2, 18, th.Primary, false)
	}
	searchHover := g.isHover(searchRect)
	if searchHover {
		drawCutStroke(screen, searchRect, 6, th.Primary, 2)
	}
	g.clickables = append(g.clickables, clickable{rect: searchRect, on: func() { g.searchFocus = true }})
	// Search button (config-driven label, clear hover/pressed feedback)
	btnRect := image.Rect(searchRect.Max.X+8, hy+6, searchRect.Max.X+76, hy+34)
	g.drawTechButton(screen, btnRect, L.Search.Button, 13, th.Primary, cDeepBase, th.Primary, func() {
		g.activeKeyword = g.searchQuery
		g.searchFocus = false
		g.refreshVisible()
	})
	// Language / skin (top-right, below the title bar buttons)
	skin := g.skins.Current()
	skinRect := image.Rect(screenW-150, hy+6, screenW-16, hy+34)
	g.drawTechButton(screen, skinRect, skin.Name, 13, th.Surface, fg, th.Border, func() { g.skins.Next() })
	langRect := image.Rect(screenW-250, hy+6, screenW-158, hy+34)
	g.drawTechButton(screen, langRect, "语言:"+g.i18n.Current(), 13, th.Surface, fg, th.Border, func() { g.i18n.Next() })

	// ===== ② Left top-level menu (tech-style nav items) =====
	navY := titleBarH + headerH
	vector.DrawFilledRect(screen, 0, float32(navY), sidebarW, float32(screenH-navY-footerH), th.Sidebar, false)
	vector.DrawFilledRect(screen, sidebarW-2, float32(navY), 2, float32(screenH-navY-footerH), th.Primary, false)
	sideTop := navY + 12
	sideItemH := 46
	// The IDC menu tree takes priority; fall back to layout.sidebar when absent (legacy config compatibility).
	if len(g.menuTree) > 0 {
		shown := 0
		for _, node := range g.menuTree {
			if !node.Enabled {
				continue
			}
			y := sideTop + shown*sideItemH
			if y+sideItemH > screenH-footerH {
				break
			}
			active := g.activeLinkID != "" && g.activeLinkID == node.ID
			r := image.Rect(8, y, sidebarW-8, y+sideItemH-6)
			if active {
				drawCutRect(screen, r, 8, blend(th.Primary, -0.55))
				drawCutStroke(screen, r, 8, th.Primary, 1)
				drawGlowLine(screen, r.Min.X, r.Min.Y+4, r.Dy()-8, th.Primary)
			} else if g.isHover(r) {
				drawCutRect(screen, r, 8, blend(th.Surface, 0.05))
			}
			g.drawMenuIcon(screen, node.Icon, 20, y+14, active, th)
			labelColor := fg
			if active {
				labelColor = th.Primary
			}
			g.drawText(screen, node.Label, 48, y+14, 15, labelColor)
			// Type badge: group shows child count, list shows game count, web shows W.
			if node.Type == "group" && len(node.Children) > 0 {
				g.drawText(screen, fmt.Sprintf("▾%d", len(node.Children)), sidebarW-34, y+14, 11, th.SubText)
			} else if node.Type == "web" {
				g.drawText(screen, "W", sidebarW-24, y+14, 11, th.Accent)
			}
			n := node
			g.clickables = append(g.clickables, clickable{rect: r, on: func() { g.onMenuNode(n) }})
			shown++
		}
	} else {
		for i, link := range L.Sidebar {
			y := sideTop + i*sideItemH
			if y+sideItemH > screenH-footerH {
				break
			}
			linkID := link.ID
			if linkID == "" {
				linkID = link.Category
			}
			active := g.activeLinkID != "" && g.activeLinkID == linkID
			r := image.Rect(8, y, sidebarW-8, y+sideItemH-6)
			if active {
				drawCutRect(screen, r, 8, blend(th.Primary, -0.55))
				drawCutStroke(screen, r, 8, th.Primary, 1)
				drawGlowLine(screen, r.Min.X, r.Min.Y+4, r.Dy()-8, th.Primary)
			} else if g.isHover(r) {
				drawCutRect(screen, r, 8, blend(th.Surface, 0.05))
			}
			g.drawMenuIcon(screen, link.Icon, 20, y+14, active, th)
			labelColor := fg
			if active {
				labelColor = th.Primary
			}
			g.drawText(screen, link.Label, 48, y+14, 15, labelColor)
			item := link
			g.clickables = append(g.clickables, clickable{rect: r, on: func() { g.onSidebarLink(item) }})
		}
	}

	// ===== ③ Varying content page =====
	areaTop := contentTop + g.bannerOffset + titleBarH
	g.contentPage(screen, L, th, areaTop)

	// ===== ④ Bottom ad area =====
	if L.Footer.Enabled {
		adY := screenH - footerH
		vector.DrawFilledRect(screen, 0, float32(adY), screenW, footerH, blend(th.Surface, -0.15), false)
		vector.DrawFilledRect(screen, 0, float32(adY), screenW, 2, th.Primary, false)
		adTag := image.Rect(16, adY+18, 76, adY+54)
		g.drawTechButton(screen, adTag, "广告", 13, th.Hot, cWhite, th.Hot, func() {})
		g.drawText(screen, L.Footer.Text, 96, adY+26, 19, th.Accent)
		adRect := image.Rect(96, adY+6, screenW-16, adY+footerH-6)
		target := L.Footer.Target
		g.clickables = append(g.clickables, clickable{rect: adRect, on: func() { g.onFooter(target) }})
	}

	// Status bar
	statusColor := sub
	if !g.cli.IsConnected() {
		statusColor = cWarn
	}
	if g.updateText != "" {
		g.drawText(screen, g.updateText, contentX, screenH-footerH-22, 12, th.Accent)
	}
	// Billing alerts (low balance, etc.) already turn the top balance area red; don't repeat them at the bottom of the content area.
	statusText := g.statusMsg
	if g.alertMsg != "" && statusText == g.alertMsg {
		statusText = ""
	}
	g.drawText(screen, statusText, contentX, screenH-footerH-22, 12, statusColor)

	// Detail overlay (drawn last; takes over clicks)
	if g.detailID != "" {
		g.drawDetail(screen, th)
	}

	g.snapshot(screen)
}

// drawTechButton draws a tech-style button: clipped panel + hover brightening + stroke, with click registration built in.
func (g *Game) drawTechButton(screen *ebiten.Image, r image.Rectangle, label string, size float64, bg, fg color.Color, border color.Color, fn func()) {
	bgRGBA, ok := bg.(color.RGBA)
	if !ok {
		bgRGBA = thToRGBA(bg)
	}
	fill := bgRGBA
	hover := g.isHover(r)
	pressed := hover && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	textY := r.Min.Y + r.Dy()/2 - int(size/2) - 1
	if pressed {
		fill = blend(bgRGBA, -0.22)
		textY++ // nudge text down slightly when pressed for a tactile feel
	} else if hover {
		fill = blend(bgRGBA, 0.18)
	}
	drawCutRect(screen, r, 6, fill)
	strokeClr := border
	if pressed {
		strokeClr = cWhite
	}
	drawCutStroke(screen, r, 6, strokeClr, 1)
	g.drawText(screen, label, r.Min.X+r.Dx()/2, textY, size, fg, true)
	g.clickables = append(g.clickables, clickable{rect: r, on: fn})
}

func thToRGBA(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

// drawDetail draws the game/software detail overlay: a translucent mask + detail card.
// While open it clears clickables; clicking the mask or pressing ESC closes it, and only the launch button starts anything.
func (g *Game) drawDetail(screen *ebiten.Image, th ThemeColors) {
	entry := g.findMenuEntry(g.detailID)
	if entry == nil {
		g.detailID = ""
		return
	}
	sub := th.SubText
	// The overlay takes over clicks: clear the underlying cards'/tabs' hit areas.
	g.clickables = nil

	// Translucent mask
	vector.DrawFilledRect(screen, 0, 0, screenW, screenH, color.RGBA{0x00, 0x00, 0x00, 0xa0}, false)

	// Detail card (tech clipped panel + neon stroke + HUD corners)
	const cardW, cardH = 720, 620
	cardX := (screenW - cardW) / 2
	cardY := (screenH - cardH) / 2
	cardRect := image.Rect(cardX, cardY, cardX+cardW, cardY+cardH)
	drawCutRect(screen, cardRect, 22, blend(th.Surface, -0.1))
	drawCutStroke(screen, cardRect, 22, th.Primary, 2)
	drawCornerBrackets(screen, cardRect, 26, 2, th.Accent)

	// Large icon block on the left (160x160, color block + first character)
	name := str(entry, "name")
	iconX, iconY, iconSize := cardX+30, cardY+30, 160
	drawCutRect(screen, image.Rect(iconX, iconY, iconX+iconSize, iconY+iconSize), 14, th.Primary)
	initial := "游"
	if rr := []rune(name); len(rr) > 0 {
		initial = string(rr[0])
	}
	g.drawText(screen, initial, iconX+iconSize/2, iconY+iconSize/2-24, 56, cWhite, true)

	// Info area on the right
	infoX := cardX + 30 + iconSize + 24
	g.drawText(screen, name, infoX, cardY+36, 26, th.Text)
	lineY := cardY + 74
	if dev := str(entry, "developer"); dev != "" {
		g.drawText(screen, "开发商: "+dev, infoX, lineY, 14, sub)
		lineY += 24
	}
	if cat := str(entry, "category"); cat != "" {
		g.drawText(screen, "分类: "+cat, infoX, lineY, 14, sub)
		lineY += 24
	}
	// "Hot" badge and resource code
	if entry["hot"] == true {
		g.drawText(screen, "HOT", infoX, lineY, 14, th.Hot, true)
		lineY += 24
	}
	if code := str(entry, "code"); code != "" {
		g.drawText(screen, "编号: "+code, infoX, lineY, 13, sub)
	}

	// Intro area (auto-wrapped)
	introTop := cardY + 30 + iconSize + 22
	g.drawText(screen, "简介", cardX+30, introTop, 16, th.Primary)
	lineY = introTop + 26
	if desc := str(entry, "description"); desc != "" {
		for _, ln := range wrapText(desc, g.face(14), float64(cardW-60)) {
			g.drawText(screen, ln, cardX+30, lineY, 14, th.Text)
			lineY += 22
			if lineY > cardY+cardH-330 {
				break
			}
		}
	} else {
		g.drawText(screen, "暂无简介", cardX+30, lineY, 14, sub)
		lineY += 22
	}

	// System requirements
	if req := str(entry, "requirements"); req != "" {
		lineY += 8
		g.drawText(screen, "配置要求", cardX+30, lineY, 16, th.Primary)
		lineY += 26
		for _, ln := range wrapText(req, g.face(14), float64(cardW-60)) {
			g.drawText(screen, ln, cardX+30, lineY, 14, sub)
			lineY += 22
			if lineY > cardY+cardH-285 {
				break
			}
		}
	}

	// Game URLs (detail target + direct-play game_url), shown after system requirements.
	g.drawText(screen, "游戏地址", cardX+30, lineY, 16, th.Primary)
	lineY += 24
	if u := str(entry, "game_url"); u != "" {
		for _, ln := range wrapText("直玩: "+u, g.face(13), float64(cardW-60)) {
			g.drawText(screen, ln, cardX+30, lineY, 13, sub)
			lineY += 19
			if lineY > cardY+cardH-245 {
				break
			}
		}
	}
	if u := str(entry, "target"); u != "" {
		for _, ln := range wrapText("详情: "+u, g.face(13), float64(cardW-60)) {
			g.drawText(screen, ln, cardX+30, lineY, 13, sub)
			lineY += 19
			if lineY > cardY+cardH-245 {
				break
			}
		}
	}

	// Tag chips (category/format/size, from IDC config) — placed below the code in the right info area to avoid overlapping developer/category text.
	if tags, ok := entry["tags"].([]any); ok && len(tags) > 0 {
		tx := infoX
		ty := cardY + 168
		drawn := 0
		for _, t := range tags {
			ts, _ := t.(string)
			if ts == "" {
				continue
			}
			w := 20 + len([]rune(ts))*15
			if tx+w > cardX+cardW-40 {
				tx = cardX + 30
				ty += 34
			}
			if drawn >= 4 {
				break
			}
			r := image.Rect(tx, ty, tx+w, ty+26)
			drawCutRect(screen, r, 6, blend(th.Primary, -0.6))
			drawCutStroke(screen, r, 6, th.Primary, 1)
			g.drawText(screen, ts, r.Min.X+r.Dx()/2, r.Min.Y+5, 13, th.Primary, true)
			tx += w + 8
			drawn++
		}
	}

	// Screenshot placeholders (blocks drawn when URLs exist; production loads images via /api/files)
	if shots, ok := entry["screenshots"].([]any); ok && len(shots) > 0 {
		thumbW, thumbH, gap := float32(150), float32(88), float32(12)
		tx := float32(cardX + 30)
		for i := 0; i < len(shots) && i < 4; i++ {
			shotR := image.Rect(int(tx), cardY+cardH-210, int(tx+thumbW), cardY+cardH-210+int(thumbH))
			drawCutRect(screen, shotR, 10, blend(th.Surface, -0.2))
			drawCutStroke(screen, shotR, 10, th.Border, 1)
			g.drawText(screen, "截图", shotR.Min.X+shotR.Dx()/2, shotR.Min.Y+int(thumbH)/2-8, 14, sub, true)
			tx += thumbW + gap
		}
	}

	// Bottom buttons: launch (file) / open web page (url), close on the right.
	btnY := cardY + cardH - 56
	if launchType := str(entry, "launch_type"); launchType == "url" {
		r := image.Rect(cardX+30, btnY, cardX+190, btnY+40)
		g.drawTechButton(screen, r, "打开网页", 16, th.Primary, cDeepBase, th.Primary, func() {
			g.statusMsg = "打开: " + name
			g.cli.LaunchMenu(g.events, str(entry, "id"), name)
			g.detailID = ""
		})
	} else {
		r := image.Rect(cardX+30, btnY, cardX+190, btnY+40)
		g.drawTechButton(screen, r, "启动", 16, th.Primary, cDeepBase, th.Primary, func() {
			if !g.cli.IsConnected() {
				g.statusMsg = "守护服务未连接，暂时无法启动"
				return
			}
			g.statusMsg = g.i18n.T("launching", "启动: ") + name
			g.cli.LaunchMenu(g.events, str(entry, "id"), name)
			g.detailID = ""
		})
	}
	closeR := image.Rect(cardX+cardW-130, btnY, cardX+cardW-30, btnY+40)
	g.drawTechButton(screen, closeR, "关闭", 16, th.Surface, th.Text, th.Border, func() { g.detailID = "" })

	// X at the card's top-right corner
	xR := image.Rect(cardX+cardW-44, cardY+10, cardX+cardW-14, cardY+40)
	g.drawTechButton(screen, xR, "X", 16, th.Surface, th.Text, th.Border, func() { g.detailID = "" })
}

// findMenuEntry looks up an entry by ID in the menu.
func (g *Game) findMenuEntry(id string) map[string]any {
	for _, e := range g.menu {
		if str(e, "id") == id {
			return e
		}
	}
	return nil
}

// categoryTabs builds content-area category tabs: categories from the layout config that have real resources come first,
// followed by categories that exist in the data but not in the config (deduped, name-sorted).
// This way every tab has content, avoiding "click does nothing" when config and data categories diverge.
func (g *Game) categoryTabs(L *LayoutCfg) []LinkCfg {
	// Count the actual categories.
	exist := map[string]bool{}
	for _, e := range g.menu {
		cat := str(e, "category")
		if cat == "" {
			cat = "网吧游戏"
		}
		exist[cat] = true
	}
	out := make([]LinkCfg, 0, len(exist)+1)
	seen := map[string]bool{}
	// 1) Layout-config order first, but keep only categories with resources.
	for _, c := range L.Categories {
		if c.Category != "" && exist[c.Category] && !seen[c.Category] {
			out = append(out, c)
			seen[c.Category] = true
		}
	}
	// 2) Remaining actual categories, name-sorted, are appended.
	rest := make([]string, 0, len(exist))
	for cat := range exist {
		if !seen[cat] {
			rest = append(rest, cat)
		}
	}
	sort.Strings(rest)
	for _, cat := range rest {
		out = append(out, LinkCfg{Label: cat, Category: cat})
	}
	return out
}

// wrapText wraps text by pixel width (accumulating Advance rune by rune).
func wrapText(s string, f *text.GoTextFace, maxWidth float64) []string {
	if f == nil {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	var w float64
	for _, r := range s {
		rw := text.Advance(string(r), f)
		if w+rw > maxWidth && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
			w = 0
		}
		cur.WriteRune(r)
		w += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// onSidebarLink handles a sidebar click: set the single selected state and the category filter set.
// Empty FilterCats falls back to the single Category; a target opens a web page without changing selection.
func (g *Game) onSidebarLink(link LinkCfg) {
	if link.Target != "" {
		g.openTarget(link.Target)
		return
	}
	id := link.ID
	if id == "" {
		id = link.Category
	}
	g.activeLinkID = id
	g.activeCategory = link.Category
	g.activeFilters = append([]string(nil), link.FilterCats...)
	g.activeGameIDs = nil
	g.activeSubLinks = nil
	g.activeSubID = ""
	g.webTarget = ""
	g.scrollY = 0
	g.refreshVisible()
}

// onMenuNode handles clicks on IDC menu-tree nodes, in three forms:
//   - group: sets the submenu and selects the first item by default (its content is a game list)
//   - list : shows the game list directly, filtered by FilterCats / GameIDs
//   - web  : opens the browser, or sets the content-area URL (iframe mode)
func (g *Game) onMenuNode(n MenuNode) {
	g.activeLinkID = n.ID
	g.activeCategory = ""
	g.activeFilters = nil
	g.activeGameIDs = nil
	g.activeSubLinks = nil
	g.activeSubID = ""
	g.webTarget = ""
	g.scrollY = 0
	switch n.Type {
	case "web":
		if n.DisplayMode == "browser" || n.Target == "" {
			g.openTarget(n.Target)
			return
		}
		g.webTarget = n.Target
	case "group":
		g.activeSubLinks = n.Children
		if len(n.Children) > 0 {
			g.onSubNode(n.Children[0])
			return
		}
	default: // list / legacy empty value
		g.activeFilters = append([]string(nil), n.FilterCats...)
		g.activeGameIDs = append([]string(nil), n.GameIDs...)
	}
	g.refreshVisible()
}

// onSubNode handles a submenu click: only the game filter changes; the top-level selection stays.
func (g *Game) onSubNode(n MenuNode) {
	g.activeSubID = n.ID
	g.activeFilters = append([]string(nil), n.FilterCats...)
	g.activeGameIDs = append([]string(nil), n.GameIDs...)
	g.scrollY = 0
	g.refreshVisible()
}

// onLink handles a content-area category tab click: clear the sidebar selection and filter by a single category.
func (g *Game) onLink(category, target string) {
	if target != "" {
		g.openTarget(target)
		return
	}
	g.activeLinkID = ""
	g.activeFilters = nil
	g.activeGameIDs = nil
	g.activeSubLinks = nil
	g.activeSubID = ""
	g.webTarget = ""
	g.activeCategory = category
	g.scrollY = 0
	g.refreshVisible()
}

// onFooter handles a bottom-ad click: a URL opens a web page; an entry ID launches it.
func (g *Game) onFooter(target string) {
	if target == "" {
		return
	}
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		g.openTarget(target)
		return
	}
	// Non-URL targets are treated as menu entry IDs.
	if g.cli.IsConnected() {
		g.cli.LaunchMenu(g.events, target, "广告")
	} else {
		g.statusMsg = "守护服务未连接，暂时无法打开广告"
	}
}

// openTarget opens a web page through the daemon (registered as a URL whitelist entry, then opened in the browser).
func (g *Game) openTarget(target string) {
	g.statusMsg = "打开: " + target
	g.cli.OpenURL(g.events, target)
}

// drawBanner draws a red alert banner.
func (g *Game) drawBanner(screen *ebiten.Image, top int, msg string) {
	bg := color.RGBA{R: 0x7f, G: 0x1d, B: 0x2e, A: 0xff} // semi-transparent dark red to fit the dark tech theme
	drawCutRect(screen, image.Rect(contentX, top, contentX+contentW, top+26), 6, bg)
	drawCutStroke(screen, image.Rect(contentX, top, contentX+contentW, top+26), 6, cWarn, 1)
	g.drawWarnIcon(screen, contentX+8, top+5, 16, cWhite)
	g.drawText(screen, msg, contentX+32, top+5, 14, cWhite)
}

// drawPill draws a category pill, highlighted with the primary color when active.
func (g *Game) drawPill(screen *ebiten.Image, x, y int, label string, active bool, th ThemeColors, fn func()) {
	w := 20 + len([]rune(label))*16
	r := image.Rect(x, y, x+w, y+30)
	bg, fg := th.Surface, th.Text
	if active {
		bg, fg = th.Primary, cWhite
	}
	g.drawButton(screen, r, label, 15, bg, fg, th.Border, fn)
}

// drawMenuIcon draws custom sidebar icons (no reliance on special font glyphs).
func (g *Game) drawMenuIcon(screen *ebiten.Image, kind string, x, y int, active bool, th ThemeColors) {
	c := th.SubText
	if active {
		c = cWhite
	}
	switch kind {
	case "globe":
		g.drawGlobeIcon(screen, x, y, 18, c)
	case "fire":
		// Fire: a triangle approximation, narrow at top and wide at bottom
		for i := 0; i < 16; i++ {
			w := i + 2
			vector.DrawFilledRect(screen, float32(x+9-w/2), float32(y+i), float32(w), 1, c, false)
		}
	case "tool":
		// Tool: a diagonal wrench approximation (rectangle + end blocks)
		vector.DrawFilledRect(screen, float32(x+4), float32(y+8), 12, 4, c, false)
		vector.DrawFilledRect(screen, float32(x+2), float32(y+3), 5, 6, c, false)
		vector.DrawFilledRect(screen, float32(x+13), float32(y+11), 4, 5, c, false)
	default: // game: a gamepad approximation
		vector.DrawFilledRect(screen, float32(x+2), float32(y+6), 16, 9, c, false)
		vector.DrawFilledRect(screen, float32(x+5), float32(y+9), 3, 3, th.Surface, false)
		vector.DrawFilledRect(screen, float32(x+12), float32(y+9), 3, 3, th.Surface, false)
	}
}

// drawSearchIcon draws a magnifying-glass icon.
func (g *Game) drawSearchIcon(screen *ebiten.Image, x, y int, c color.Color) {
	for i := 0; i < 12; i++ {
		ang := 2 * 3.14159265358979 * float64(i) / 12
		px := float32(x+6) + 6*float32(math.Cos(ang))
		py := float32(y+6) + 6*float32(math.Sin(ang))
		vector.DrawFilledRect(screen, px, py, 2, 2, c, false)
	}
	vector.DrawFilledRect(screen, float32(x+10), float32(y+10), 7, 2, c, false)
}

// onEntryClick handles a menu-entry click: open the detail page first (name/intro/requirements/screenshots);
// the detail page's launch button triggers the real start (the daemon decides process vs web page).
func (g *Game) onEntryClick(id, name string) {
	g.detailID = id
}

// computeUpdates summarizes the update task list, e.g. "Updating: name progress% (N pending)".
func computeUpdates(tasks []map[string]any) string {
	pending := 0
	downloading := ""
	for _, t := range tasks {
		status := str(t, "status")
		if status == "ready" {
			continue
		}
		pending++
		if downloading == "" {
			downloading = fmt.Sprintf("%s %d%%", str(t, "name"), intOf(t, "progress"))
		}
	}
	if pending == 0 {
		return ""
	}
	return fmt.Sprintf("更新中: %s（待完成 %d）", downloading, pending)
}

func intOf(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	v, _ := m[key].(float64)
	return int(v)
}

// drawButton draws a button: bg fill, optional border stroke (pass nil for none).
func (g *Game) drawButton(screen *ebiten.Image, r image.Rectangle, label string, size float64, bg, fg color.Color, border color.Color, fn func()) {
	vector.DrawFilledRect(screen, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), bg, false)
	if border != nil {
		vector.DrawFilledRect(screen, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), 1, border, false)
		vector.DrawFilledRect(screen, float32(r.Min.X), float32(r.Max.Y-1), float32(r.Dx()), 1, border, false)
	}
	g.drawText(screen, label, r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-int(size/4), size, fg, true)
	g.clickables = append(g.clickables, clickable{rect: r, on: fn})
}

// drawWarnIcon draws a custom warning triangle.
// It avoids the "⚠" glyph: SimHei (simhei.ttf) lacks U+26A0 and would render it as a box.
func (g *Game) drawWarnIcon(screen *ebiten.Image, x, y, size int, fg color.Color) {
	cx := float32(x + size/2)
	top := float32(y)
	half := float32(size) / 2
	// Stack widening row by row to approximate a triangle: narrow at top, wide at bottom.
	for i := 0; i < size; i++ {
		w := int(float32(i) * half / float32(size))
		if w <= 0 {
			continue
		}
		vector.DrawFilledRect(screen, cx-float32(w)/2, top+float32(i),
			float32(w), 1, fg, false)
	}
	// Exclamation mark
	g.drawText(screen, "!", x+size/2-3, y+size/3, float64(size)*0.55, fg, true)
}

// drawGlobeIcon draws a custom globe icon (circle outline + horizontal and vertical lines) to mark web entries.
// It uses no special glyphs, avoiding tofu boxes from missing font characters.
func (g *Game) drawGlobeIcon(screen *ebiten.Image, x, y, size int, c color.Color) {
	cx := float32(x + size/2)
	cy := float32(y + size/2)
	r := float32(size) / 2

	// Outline: small blocks along the circumference
	steps := 48
	for i := 0; i < steps; i++ {
		ang := 2 * 3.14159265358979 * float64(i) / float64(steps)
		px := cx + r*float32(math.Cos(ang)) - 1
		py := cy + r*float32(math.Sin(ang)) - 1
		vector.DrawFilledRect(screen, px, py, 2, 2, c, false)
	}
	// Equator
	vector.DrawFilledRect(screen, cx-r, cy-0.5, r*2, 1, c, false)
	// Central meridian
	vector.DrawFilledRect(screen, cx-0.5, cy-r, 1, r*2, c, false)
}

// drawText draws with (x, y) as the text box's top-left; center=true centers horizontally on x.
func (g *Game) drawText(screen *ebiten.Image, s string, x, y int, size float64, clr color.Color, center ...bool) {
	f := g.face(size)
	if f == nil || s == "" {
		return
	}
	px := float64(x)
	if len(center) > 0 && center[0] {
		adv := text.Advance(s, f)
		px = float64(x) - adv/2
	}
	opts := &text.DrawOptions{}
	opts.GeoM.Translate(px, float64(y))
	opts.ColorScale.ScaleWithColor(clr)
	text.Draw(screen, s, f, opts)
}

func str(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

// ellipsis truncates text by rune and appends an ellipsis to avoid card overflow.
func ellipsis(s string, max int) string {
	rr := []rune(s)
	if len(rr) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(rr[:max-1]) + "…"
}

func parseHex(s string, fallback color.Color) color.RGBA {
	if fb, ok := fallback.(color.RGBA); ok && s == "" {
		return fb
	}
	if len(s) >= 7 && s[0] == '#' {
		var r, g, b uint8
		if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err == nil {
			return color.RGBA{R: r, G: g, B: b, A: 0xff}
		}
	}
	if fb, ok := fallback.(color.RGBA); ok {
		return fb
	}
	return color.RGBA{A: 0xff}
}
