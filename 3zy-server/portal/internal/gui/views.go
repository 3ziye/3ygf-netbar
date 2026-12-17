package gui

// Rendering for the four views: connection topology / client list / layer3 P2P / service status.

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"netbar-server/internal/dashboard"
)

// epMap turns connection data into a lookup table indexed by name.
func epMap(snap *dashboard.Snapshot) map[string]dashboard.Endpoint {
	m := map[string]dashboard.Endpoint{}
	if snap.Conns != nil {
		for _, e := range snap.Conns.Endpoints {
			m[e.Name] = e
		}
	}
	return m
}

// card is a single stat card.
type card struct {
	label string
	value string
	clr   *colorKind
}

// colorKind uses semantic colors (mapped to concrete values at render time for a consistent theme).
type colorKind int

const (
	kNeutral colorKind = iota
	kGood
	kWarn
	kBad
)

func kindColor(k colorKind) (r, g, b, a uint8) {
	switch k {
	case kGood:
		return 0x22, 0xc5, 0x5e, 0xff
	case kWarn:
		return 0xf5, 0x9e, 0x0b, 0xff
	case kBad:
		return 0xef, 0x44, 0x44, 0xff
	}
	return 0xe2, 0xe8, 0xf0, 0xff
}

func kindOf(c *colorKind, fallback colorKind) colorKind {
	if c == nil {
		return fallback
	}
	return *c
}

// drawCards draws a row of n cards at y.
func (g *Game) drawCards(screen *ebiten.Image, y float32, cards []card) {
	cw := (float32(g.width) - 40 - 12*float32(len(cards)-1)) / float32(len(cards))
	for i, c := range cards {
		x := 20 + float32(i)*(cw+12)
		rect(screen, x, y, cw, 58, cPanel, cBorder)
		g.T(screen, c.label, x+14, y+8, 12, cSub)
		r, gg, b, a := kindColor(kindOf(c.clr, kNeutral))
		g.T(screen, c.value, x+14, y+26, 22, rgba(r, gg, b, a))
	}
}

func rgba(r, g, b, a uint8) color.RGBA { return color.RGBA{r, g, b, a} }

func shortTime(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("15:04:05")
	}
	if s == "" {
		return "-"
	}
	return s
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// ---------- View 1: Connection topology ----------

type topoNode struct {
	name  string  // endpoint name (for status lookup)
	label string  // display name
	x, y  float32 // box top-left corner
	w, h  float32
	sub   string // subtitle
}

func (g *Game) drawTopology(screen *ebiten.Image) {
	snap := &g.snap
	if snap.Conns == nil {
		g.errBanner(screen, "连接状态不可用（portald 未响应）", snap.ConnsErr)
		return
	}
	eps := epMap(snap)
	onlineM, totalM := snap.OnlineMachines()
	off := snap.Conns.Summary.Offline
	g.drawCards(screen, 58, []card{
		{"在线连接", fmt.Sprintf("%d / %d", snap.Conns.Summary.Online, snap.Conns.Summary.Total), ptrK(tern(off > 0, kWarn, kGood))},
		{"累计 HTTP 请求", fmt.Sprintf("%d", snap.Conns.Summary.Requests), ptrK(kNeutral)},
		{"失败请求", fmt.Sprintf("%d", snap.Conns.Summary.Failures), ptrK(tern(snap.Conns.Summary.Failures > 0, kBad, kGood))},
		{"客户机在线", fmt.Sprintf("%d / %d", onlineM, totalM), ptrK(tern(onlineM < totalM, kWarn, kGood))},
	})

	// Node layout.
	idc := topoNode{"idc", "IDC", 60, 165, 160, 44, "上游 · HTTP"}
	diskless := topoNode{"disklessd", "disklessd", 60, 240, 160, 44, "C++ · 反向调用"}
	guard := topoNode{"guardiand", "guardiand", 60, 400, 160, 44, "顾客机守护 · 入站"}
	uiNode := topoNode{"", "NetBarUI", 60, 470, 160, 44, "本机 19100"}
	center := topoNode{"", "portald", 470, 315, 180, 56, "portal :19001"}
	rights := []topoNode{
		{"billingd", "billingd", 950, 165, 150, 40, "计费 9101"},
		{"shopd", "shopd", 950, 225, 150, 40, "shop 9102"},
		{"clientmgrd", "clientmgrd", 950, 285, 150, 40, "客户机 9103"},
		{"gamed", "gamed", 950, 345, 150, 40, "游戏 9104"},
		{"opsd", "opsd", 950, 405, 150, 40, "运维 9106"},
		{"auditd", "auditd", 950, 465, 150, 40, "审计 9107"},
	}

	cx, cy := center.x, center.y+center.h/2 // midpoint of the center node's left edge
	cxr, cyr := center.x+center.w, center.y // center node's right edge

	// Draw edges first, then nodes.
	line := func(x0, y0, x1, y1 float32, name string, dashed bool) {
		st, ok := eps[name]
		clr := cSub
		w := float32(1.5)
		if ok {
			switch normStatus(st.Status) {
			case "up":
				clr = cGreen
				w = 2.5
			case "degraded":
				clr = cAmber
				w = 2
			case "down":
				clr = cRed
				w = 1.5
			}
		}
		if dashed {
			g.dashedLine(screen, x0, y0, x1, y1, clr)
		} else {
			vector.StrokeLine(screen, x0, y0, x1, y1, w, clr, false)
		}
		if ok && st.Status != "" {
			mx, my := (x0+x1)/2, (y0+y1)/2
			g.T(screen, fmt.Sprintf("%dms", st.LatencyMS), mx-14, my-14, 11, clr)
		}
	}
	line(idc.x+idc.w, idc.y+idc.h/2, cx, cy-10, "idc", false)
	line(diskless.x+diskless.w, diskless.y+diskless.h/2, cx, cy, "disklessd", false)
	line(guard.x+guard.w, guard.y+guard.h/2, cx, cy+8, "guardiand", false)
	line(uiNode.x+uiNode.w, uiNode.y+uiNode.h/2, cx, cy+16, "", true)
	for _, n := range rights {
		line(cxr, cyr+8, n.x, n.y+n.h/2, n.name, false)
	}

	// Node boxes.
	drawNode := func(n topoNode, centerNode bool) {
		st, ok := eps[n.name]
		fill, border := cPanel, cBorder
		if ok {
			switch normStatus(st.Status) {
			case "up":
				fill, border = rgba(0x05, 0x2e, 0x2b, 0xff), cGreen
			case "degraded":
				fill, border = rgba(0x3b, 0x2e, 0x05, 0xff), cAmber
			case "down":
				fill, border = rgba(0x3b, 0x15, 0x18, 0xff), cRed
			}
		}
		if centerNode {
			fill, border = rgba(0x1e, 0x3a, 0x8a, 0xff), rgba(0x60, 0xa5, 0xfa, 0xff)
		}
		rect(screen, n.x, n.y, n.w, n.h, fill, border)
		g.T(screen, n.label, n.x+12, n.y+7, 14, cText)
		g.T(screen, n.sub, n.x+12, n.y+n.h-18, 11, cSub)
		// Truncate the error message when a node is offline.
		if ok && st.Status == "down" && st.Error != "" {
			msg := st.Error
			for g.TW(msg, 11) > 230 && len([]rune(msg)) > 8 {
				msg = string([]rune(msg)[:len([]rune(msg))-2])
			}
			g.T(screen, msg, 60, n.y+n.h+4, 11, cRed)
		}
	}
	drawNode(idc, false)
	drawNode(diskless, false)
	drawNode(guard, false)
	drawNode(uiNode, false)
	drawNode(center, true)
	for _, n := range rights {
		drawNode(n, false)
	}

	g.T(screen, fmt.Sprintf("主动探测 %d 条连接（IDC + 6 个 Go 模块 + 无盘），入站：顾客机守护与本机界面", snap.Conns.Summary.Total),
		20, float32(g.height)-46, 12, cSub)
}

func ptrK(k colorKind) *colorKind { return &k }
func tern(cond bool, a, b colorKind) colorKind {
	if cond {
		return a
	}
	return b
}

// dashedLine draws a dashed line: 8px on, 6px off.
func (g *Game) dashedLine(screen *ebiten.Image, x0, y0, x1, y1 float32, clr interface{}) {
	c, _ := clr.(color.RGBA)
	const on, off = 8.0, 6.0
	dx, dy := x1-x0, y1-y0
	dist := float32(len2(dx, dy))
	if dist < 1 {
		return
	}
	ux, uy := dx/dist, dy/dist
	for d := float32(0); d < dist; {
		end := d + on
		if end > dist {
			end = dist
		}
		vector.StrokeLine(screen, x0+ux*d, y0+uy*d, x0+ux*end, y0+uy*end, 1.5, c, false)
		d = end + off
	}
}

func len2(dx, dy float32) float64 {
	return float64(dx*dx + dy*dy)
}

// ---------- View 2: Client list ----------

func (g *Game) drawMachines(screen *ebiten.Image) {
	snap := &g.snap
	online, total := snap.OnlineMachines()
	g.drawCards(screen, 58, []card{
		{"客户机总数", fmt.Sprintf("%d", total), ptrK(kNeutral)},
		{"在线", fmt.Sprintf("%d", online), ptrK(tern(online == total && total > 0, kGood, kWarn))},
		{"离线", fmt.Sprintf("%d", total-online), ptrK(tern(total-online > 0, kWarn, kGood))},
	})

	if snap.MachinesErr != "" && len(snap.Machines) == 0 {
		g.errBanner(screen, "客户机列表不可用（clientmgrd 未响应）", snap.MachinesErr)
		return
	}
	if len(snap.Machines) == 0 {
		g.T(screen, "暂无客户机记录（客户机心跳到达 clientmgrd 后显示）", 40, 160, 14, cSub)
		return
	}

	// Online first, then sort by seat ID.
	list := append([]dashboard.Machine(nil), snap.Machines...)
	sort.Slice(list, func(i, j int) bool {
		if (list[i].Status == "online") != (list[j].Status == "online") {
			return list[i].Status == "online"
		}
		return list[i].ID < list[j].ID
	})

	// Table header.
	xID, xIP, xSt, xHB := float32(40), float32(200), float32(420), float32(560)
	g.T(screen, "机位", xID, 145, 13, cSub)
	g.T(screen, "IP", xIP, 145, 13, cSub)
	g.T(screen, "状态", xSt, 145, 13, cSub)
	g.T(screen, "最后心跳", xHB, 145, 13, cSub)

	y := float32(170)
	rowH := float32(32)
	for i, m := range list {
		if y > float32(g.height)-70 {
			g.T(screen, fmt.Sprintf("… 其余 %d 台未显示", len(list)-i), xID, y+4, 12, cSub)
			break
		}
		if i%2 == 1 {
			vector.DrawFilledRect(screen, 30, y, float32(g.width)-60, rowH, cPanel, false)
		}
		g.T(screen, m.ID, xID, y+8, 14, cText)
		g.T(screen, m.IP, xIP, y+8, 14, cText)
		stone := statusColor(m.Status)
		vector.DrawFilledRect(screen, xSt, y+9, 52, 16, cPanelHi, false)
		g.T(screen, m.Status, xSt+10, y+10, 12, stone)
		g.T(screen, shortTime(m.LastHeartbeat), xHB, y+8, 14, cSub)
		y += rowH
	}
}

// ---------- View 3: layer3 P2P ----------

func (g *Game) drawLayer3(screen *ebiten.Image) {
	snap := &g.snap
	if snap.Layer == nil {
		g.errBanner(screen, "layer3状态不可用（layer3d 未响应）", snap.LayerErr)
		return
	}
	l := snap.Layer

	// Node info panel.
	rect(screen, 20, 58, float32(g.width)-40, 158, cPanel, cBorder)
	left := [][2]string{
		{"服务端编号", l.ServerID},
		{"节点编号", l.NodeID},
		{"P2P 监听", l.PeerAddr},
		{"对端节点", strings.Join(l.Peers, ", ")},
		{"IDC 地址", l.IDCURL},
	}
	right := [][2]string{
		{"分块大小", fmt.Sprintf("%.0f MB", float64(l.ChunkSize)/(1<<20))},
		{"最近拉取清单", shortTime(l.LastPoll)},
		{"最近上报进度", shortTime(l.LastReport)},
		{"分块来源统计", fmt.Sprintf("IDC %d 块 / P2P %d 块", l.DownloadsFrom["idc"], l.DownloadsFrom["peer"])},
		{"最近错误", l.LastError},
	}
	for i, kv := range left {
		g.T(screen, kv[0], 40, 74+float32(i)*26, 12, cSub)
		clr := cText
		if kv[0] == "最近错误" && kv[1] != "" {
			clr = cRed
		}
		g.T(screen, orDash(kv[1]), 150, 72+float32(i)*26, 13, clr)
	}
	for i, kv := range right {
		g.T(screen, kv[0], 560, 74+float32(i)*26, 12, cSub)
		clr := cText
		if kv[0] == "最近错误" && kv[1] != "" {
			clr = cRed
		}
		g.T(screen, orDash(truncate(kv[1], 60)), 670, 72+float32(i)*26, 13, clr)
	}

	// Progress summary row.
	done, syncing, failed, pending := 0, 0, 0, 0
	for _, p := range l.Progress {
		switch p.Status {
		case "done":
			done++
		case "syncing":
			syncing++
		case "failed":
			failed++
		default:
			pending++
		}
	}
	g.T(screen, fmt.Sprintf("游戏包：完成 %d · 同步中 %d · 失败 %d · 待同步 %d", done, syncing, failed, pending),
		20, 230, 14, cText)

	if len(l.Progress) == 0 {
		g.T(screen, "暂无游戏包进度（IDC 下发清单后显示）", 40, 262, 13, cSub)
		return
	}

	// Table header.
	xName, xBar, xSrc, xChunk, xTime := float32(40), float32(400), float32(720), float32(830), float32(990)
	g.T(screen, "游戏包", xName, 260, 12, cSub)
	g.T(screen, "进度", xBar, 260, 12, cSub)
	g.T(screen, "来源", xSrc, 260, 12, cSub)
	g.T(screen, "分块", xChunk, 260, 12, cSub)
	g.T(screen, "更新时间", xTime, 260, 12, cSub)

	// sort order: syncing > failed > pending > done.
	rank := map[string]int{"syncing": 0, "failed": 1, "pending": 2, "done": 3}
	list := append([]dashboard.UpdateProgress(nil), l.Progress...)
	sort.Slice(list, func(i, j int) bool {
		if rank[list[i].Status] != rank[list[j].Status] {
			return rank[list[i].Status] < rank[list[j].Status]
		}
		return list[i].GameName < list[j].GameName
	})

	y := float32(286)
	rowH := float32(44)
	for i, p := range list {
		if y > float32(g.height)-70 {
			g.T(screen, fmt.Sprintf("… 其余 %d 个未显示", len(list)-i), xName, y+6, 12, cSub)
			break
		}
		if i%2 == 1 {
			vector.DrawFilledRect(screen, 30, y, float32(g.width)-60, rowH, cPanel, false)
		}
		g.T(screen, p.GameName, xName, y+5, 14, cText)
		g.T(screen, fmt.Sprintf("%s · %s", p.GameCode, p.Version), xName, y+25, 11, cSub)

		// Progress bar.
		barW, barH := float32(280), float32(14)
		vector.DrawFilledRect(screen, xBar, y+12, barW, barH, cPanelHi, false)
		pct := p.Percent
		if p.Status == "done" {
			pct = 100
		}
		fw := barW * float32(pct) / 100
		vector.DrawFilledRect(screen, xBar, y+12, fw, barH, statusColor(p.Status), false)
		g.T(screen, fmt.Sprintf("%.1f%%", pct), xBar+barW+10, y+11, 12, cSub)

		src := p.Source
		if src == "peer" {
			src = "P2P"
		} else if src == "idc" {
			src = "IDC"
		}
		g.T(screen, orDash(strings.ToUpper(src)), xSrc, y+14, 13, statusColor(p.Status))
		g.T(screen, fmt.Sprintf("%d/%d", p.ChunkDone, p.ChunkTotal), xChunk, y+14, 13, cSub)
		g.T(screen, shortTime(p.UpdatedAt), xTime, y+14, 13, cSub)
		if p.Error != "" {
			g.T(screen, truncate(p.Error, 40), xName, y+40, 11, cRed)
		}
		y += rowH
	}
}

// ---------- View 4: Service status ----------

func (g *Game) drawServices(screen *ebiten.Image) {
	snap := &g.snap
	if snap.Conns == nil {
		g.errBanner(screen, "服务状态不可用（portald 未响应）", snap.ConnsErr)
		return
	}
	if snap.ConnsErr != "" {
		g.T(screen, "上次拉取失败: "+snap.ConnsErr, 20, 130, 12, cRed)
	}

	eps := snap.Conns.Endpoints
	g.T(screen, fmt.Sprintf("共 %d 条连接 · 在线 %d · 离线 %d", len(eps), snap.Conns.Summary.Online, snap.Conns.Summary.Offline),
		20, 58, 14, cText)

	xs := []float32{40, 170, 470, 560, 660, 830, 950}
	headers := []string{"名称", "地址", "状态", "延迟", "最后成功", "请求/失败", "错误"}
	for i, h := range headers {
		g.T(screen, h, xs[i], 92, 12, cSub)
	}

	y := float32(118)
	rowH := float32(34)
	for i, e := range eps {
		if y > float32(g.height)-70 {
			g.T(screen, fmt.Sprintf("… 其余 %d 条未显示", len(eps)-i), xs[0], y+4, 12, cSub)
			break
		}
		if i%2 == 1 {
			vector.DrawFilledRect(screen, 30, y, float32(g.width)-60, rowH, cPanel, false)
		}
		g.T(screen, e.Name, xs[0], y+9, 14, cText)
		g.T(screen, truncate(e.URL, 40), xs[1], y+9, 12, cSub)
		vector.DrawFilledRect(screen, xs[2], y+8, 56, 18, cPanelHi, false)
		g.T(screen, e.Status, xs[2]+10, y+10, 12, statusColor(e.Status))
		g.T(screen, fmt.Sprintf("%d ms", e.LatencyMS), xs[3], y+9, 13, cText)
		g.T(screen, shortTime(e.LastOK), xs[4], y+9, 13, cSub)
		g.T(screen, fmt.Sprintf("%d / %d", e.Requests, e.Failures), xs[5], y+9, 13, cText)
		errClr := cSub
		if e.Error != "" {
			errClr = cRed
		}
		g.T(screen, truncate(e.Error, 34), xs[6], y+9, 12, errClr)
		y += rowH
	}
}

// ---------- Utilities ----------

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
