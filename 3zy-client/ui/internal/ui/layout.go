package ui

// UI layout config: mirrors the IDC kind=layout JSON resource.
// Missing boot["layout"] fields fall back to the built-in default layout (same as IDC's DEFAULT_LAYOUT).
// Five regions: top menu/user area, left sidebar, search & recommendations, content area, bottom ad;
// Theme holds the overall color scheme.

import (
	"image/color"
	"sort"
	"strings"
)

type ThemeColors struct {
	Primary    color.RGBA
	Accent     color.RGBA
	Background color.RGBA
	Surface    color.RGBA
	Header     color.RGBA
	Sidebar    color.RGBA
	Text       color.RGBA
	SubText    color.RGBA
	Border     color.RGBA
	Hot        color.RGBA
}

type HeaderCfg struct {
	Logo      string
	Welcome   string
	Login     string
	Register  string
	UserLabel string
}

type LinkCfg struct {
	Label    string
	Category string
	Target   string
	Icon     string
	// ID uniquely identifies an entry: the sidebar uses it for the selected state so multiple
	// menus sharing a Category don't highlight together. Falls back to Category when empty.
	ID string
	// FilterCats are resource categories to show on click (multiple allowed); empty means filter by the single Category.
	FilterCats []string
}

type SearchCfg struct {
	Placeholder string
	Button      string
	Keywords    []string
}

type FooterCfg struct {
	Enabled bool
	Text    string
	Target  string
}

// MenuNode mirrors an IDC menu-tree node (three forms: group/list/web).
// Fields map one-to-one to IDC protocol.MenuNode; guardiand passes the boot JSON through unchanged.
type MenuNode struct {
	ID        string     `json:"id"`
	ParentID  string     `json:"parent_id,omitempty"`
	Type      string     `json:"type"`
	Label     string     `json:"label"`
	Icon      string     `json:"icon,omitempty"`
	SortOrder int        `json:"sort_order,omitempty"`
	Enabled   bool       `json:"enabled"`
	FilterCats []string  `json:"filter_cats,omitempty"`
	GameIDs   []string   `json:"game_ids,omitempty"`
	Target    string     `json:"target,omitempty"`
	DisplayMode string   `json:"display_mode,omitempty"`
	Children  []MenuNode `json:"children,omitempty"`
}

type LayoutCfg struct {
	Theme      ThemeColors
	Header     HeaderCfg
	Sidebar    []LinkCfg
	Search     SearchCfg
	Categories []LinkCfg
	Sorts      []string
	Footer     FooterCfg
}

// parseMenuTree parses the IDC menu tree from boot["menu_tree"].
func parseMenuTree(boot map[string]any) []MenuNode {
	if boot == nil {
		return nil
	}
	raw, ok := boot["menu_tree"].([]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make([]MenuNode, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		n := MenuNode{
			ID:          mstr(m, "id", ""),
			ParentID:    mstr(m, "parent_id", ""),
			Type:        mstr(m, "type", "list"),
			Label:       mstr(m, "label", ""),
			Icon:        mstr(m, "icon", "game"),
			Target:      mstr(m, "target", ""),
			DisplayMode: mstr(m, "display_mode", "browser"),
			Enabled:     true,
		}
		if v, ok := m["enabled"].(bool); ok {
			n.Enabled = v
		}
		if v, ok := m["sort_order"].(float64); ok {
			n.SortOrder = int(v)
		}
		n.FilterCats = mstrings(m, "filter_cats")
		n.GameIDs = mstrings(m, "game_ids")
		if kids, ok := m["children"].([]any); ok {
			n.Children = parseMenuNodes(kids)
		}
		if n.Label != "" {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out
}

func parseMenuNodes(raw []any) []MenuNode {
	out := make([]MenuNode, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		n := MenuNode{
			ID:          mstr(m, "id", ""),
			ParentID:    mstr(m, "parent_id", ""),
			Type:        mstr(m, "type", "list"),
			Label:       mstr(m, "label", ""),
			Icon:        mstr(m, "icon", "game"),
			Target:      mstr(m, "target", ""),
			DisplayMode: mstr(m, "display_mode", "browser"),
			Enabled:     true,
		}
		if v, ok := m["enabled"].(bool); ok {
			n.Enabled = v
		}
		if v, ok := m["sort_order"].(float64); ok {
			n.SortOrder = int(v)
		}
		n.FilterCats = mstrings(m, "filter_cats")
		n.GameIDs = mstrings(m, "game_ids")
		if n.Label != "" {
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out
}

func mstrings(m map[string]any, key string) []string {
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// defaultLayout is the built-in default: a dark tech theme with the five regions.
func defaultLayout() *LayoutCfg {
	return &LayoutCfg{
		// Dark tech theme: deep-space base + cyan-blue neon + purple accent.
		Theme: ThemeColors{
			Primary:    parseHex("#22d3ee", color.RGBA{}), // cyan-blue neon (selected / primary button)
			Accent:     parseHex("#a855f7", color.RGBA{}), // purple accent
			Background: parseHex("#070b16", color.RGBA{}), // deep-space base
			Surface:    parseHex("#101a2e", color.RGBA{}), // panel base
			Header:     parseHex("#0d1526", color.RGBA{}), // top bar
			Sidebar:    parseHex("#0b1220", color.RGBA{}), // left sidebar
			Text:       parseHex("#e6f1ff", color.RGBA{}), // primary text
			SubText:    parseHex("#8ba3c7", color.RGBA{}), // secondary text
			Border:     parseHex("#1e3a5f", color.RGBA{}), // tech border
			Hot:        parseHex("#f472b6", color.RGBA{}), // hot pink
		},
		Header: HeaderCfg{
			Logo: "游戏菜单", Welcome: "欢迎来到云海！请",
			Login: "登录", Register: "注册", UserLabel: "欢迎回来",
		},
		// Mock config: each item has its own ID; FilterCats maps to the actual IDC resource categories
		// (动作/射击/益智/休闲 scraped from 4399). In production, IDC config:layout overrides with the same structure.
		Sidebar: []LinkCfg{
			{Label: "热门游戏", Category: "网吧游戏", Icon: "fire", ID: "hot_games", FilterCats: []string{"动作", "射击", "益智", "休闲"}},
			{Label: "游戏排行", Category: "网吧游戏", Icon: "game", ID: "game_rank", FilterCats: []string{"动作", "射击"}},
			{Label: "网络游戏", Category: "网吧游戏", Icon: "globe", ID: "online_games", FilterCats: []string{"射击", "动作"}},
			{Label: "人气热游", Category: "网吧游戏", Icon: "fire", ID: "popular_games", FilterCats: []string{"益智", "休闲"}},
			{Label: "网页游戏", Category: "网吧游戏", Icon: "globe", ID: "web_games", FilterCats: []string{"休闲", "益智"}},
			{Label: "实用软件", Category: "常用软件", Icon: "tool", ID: "utils", FilterCats: []string{"常用软件"}},
			{Label: "办公软件", Category: "办公", Icon: "tool", ID: "office", FilterCats: []string{"办公"}},
			{Label: "影音娱乐", Category: "影音", Icon: "game", ID: "media", FilterCats: []string{"影视", "影音"}},
			{Label: "其他工具", Category: "工具", Icon: "tool", ID: "tools", FilterCats: []string{"工具"}},
		},
		Search: SearchCfg{
			Placeholder: "搜索游戏 / 软件", Button: "搜 索",
			Keywords: []string{"英雄联盟", "穿越火线", "微信"},
		},
		Categories: []LinkCfg{
			{Label: "精选新游", Category: "网吧游戏"},
			{Label: "热门网游", Category: "网吧游戏"},
			{Label: "网吧最爱", Category: "网吧游戏"},
			{Label: "常用软件", Category: "常用软件"},
			{Label: "办公工具", Category: "办公"},
		},
		Sorts: []string{"精品", "热门", "最新", "好评"},
		Footer: FooterCfg{
			Enabled: true,
			Text:    "4399巨制，经典传奇页游《七杀》",
			Target:  "https://www.4399.com",
		},
	}
}

// parseLayout parses the layout from boot["layout"]; any missing field falls back to the default.
func parseLayout(boot map[string]any) *LayoutCfg {
	cfg := defaultLayout()
	if boot == nil {
		return cfg
	}
	raw, ok := boot["layout"].(map[string]any)
	if !ok || raw == nil {
		return cfg
	}

	if theme, ok := raw["theme"].(map[string]any); ok {
		cfg.Theme.Primary = mhex(theme, "primary", cfg.Theme.Primary)
		cfg.Theme.Accent = mhex(theme, "accent", cfg.Theme.Accent)
		cfg.Theme.Background = mhex(theme, "background", cfg.Theme.Background)
		cfg.Theme.Surface = mhex(theme, "surface", cfg.Theme.Surface)
		cfg.Theme.Header = mhex(theme, "header", cfg.Theme.Header)
		cfg.Theme.Sidebar = mhex(theme, "sidebar", cfg.Theme.Sidebar)
		cfg.Theme.Text = mhex(theme, "text", cfg.Theme.Text)
		cfg.Theme.SubText = mhex(theme, "sub_text", cfg.Theme.SubText)
		cfg.Theme.Border = mhex(theme, "border", cfg.Theme.Border)
		cfg.Theme.Hot = mhex(theme, "hot", cfg.Theme.Hot)
	}
	if h, ok := raw["header"].(map[string]any); ok {
		cfg.Header.Logo = mstr(h, "logo", cfg.Header.Logo)
		cfg.Header.Welcome = mstr(h, "welcome", cfg.Header.Welcome)
		cfg.Header.Login = mstr(h, "login", cfg.Header.Login)
		cfg.Header.Register = mstr(h, "register", cfg.Header.Register)
		cfg.Header.UserLabel = mstr(h, "user_label", cfg.Header.UserLabel)
	}
	if s, ok := raw["search"].(map[string]any); ok {
		cfg.Search.Placeholder = mstr(s, "placeholder", cfg.Search.Placeholder)
		cfg.Search.Button = mstr(s, "button", cfg.Search.Button)
		if kws, ok := s["keywords"].([]any); ok && len(kws) > 0 {
			out := make([]string, 0, len(kws))
			for _, k := range kws {
				if v, ok := k.(string); ok && v != "" {
					out = append(out, v)
				}
			}
			cfg.Search.Keywords = out
		}
	}
	if links, ok := raw["sidebar"].([]any); ok {
		if parsed := parseLinks(links); len(parsed) > 0 {
			cfg.Sidebar = parsed
		}
	}
	if links, ok := raw["categories"].([]any); ok {
		if parsed := parseLinks(links); len(parsed) > 0 {
			cfg.Categories = parsed
		}
	}
	if sorts, ok := raw["sorts"].([]any); ok && len(sorts) > 0 {
		out := make([]string, 0, len(sorts))
		for _, s := range sorts {
			if v, ok := s.(string); ok && v != "" {
				out = append(out, v)
			}
		}
		cfg.Sorts = out
	}
	if f, ok := raw["footer"].(map[string]any); ok {
		if v, ok := f["enabled"].(bool); ok {
			cfg.Footer.Enabled = v
		}
		cfg.Footer.Text = mstr(f, "text", cfg.Footer.Text)
		if v, ok := f["target"].(string); ok {
			cfg.Footer.Target = v
		}
	}
	return cfg
}

func parseLinks(raw []any) []LinkCfg {
	out := make([]LinkCfg, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		label, _ := m["label"].(string)
		if label == "" {
			continue
		}
		link := LinkCfg{
			Label:    label,
			Category: mstr(m, "category", ""),
			Target:   mstr(m, "target", ""),
			Icon:     mstr(m, "icon", "game"),
			ID:       mstr(m, "id", ""),
		}
		if cats, ok := m["filter_cats"].([]any); ok && len(cats) > 0 {
			for _, c := range cats {
				if v, ok := c.(string); ok && v != "" {
					link.FilterCats = append(link.FilterCats, v)
				}
			}
		}
		out = append(out, link)
	}
	return out
}

func mstr(m map[string]any, key, fallback string) string {
	if v, ok := m[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func mhex(m map[string]any, key string, fallback color.RGBA) color.RGBA {
	if v, ok := m[key].(string); ok && v != "" {
		return parseHex(v, fallback)
	}
	return fallback
}

// hitKeyword reports whether a name matches the search term (case-insensitive substring match).
func hitKeyword(name, query string) bool {
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(name), strings.ToLower(query))
}
