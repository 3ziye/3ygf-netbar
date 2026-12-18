package store

// Database-backed storage for the menu tree.
// Storage model: one row per node in idc_kv, with key = "menu:node:" + node ID and value = MenuNode JSON.
//   - Empty ParentID → top-level menu
//   - Non-empty ParentID → submenu, attached under the parent's Children
// All three top-level menu kinds share this table:
//   - group: has Children (submenus), usually list nodes that filter games by category
//   - list : FilterCats / GameIDs decide which games to show
//   - web  : Target + DisplayMode decide how the page is displayed
// Adding a new menu kind only requires a new MenuNode.Type; the schema stays unchanged.

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"netbar-idc/protocol"
)

const menuKeyPrefix = "menu:node:"

// ListMenuNodes returns all menu nodes (flat, sorted by SortOrder / ID).
func (s *Store) ListMenuNodes() ([]protocol.MenuNode, error) {
	raw, err := s.kvList(menuKeyPrefix)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.MenuNode, 0, len(raw))
	for _, data := range raw {
		var n protocol.MenuNode
		if json.Unmarshal(data, &n) == nil && n.ID != "" {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetMenuTree assembles the menu tree: top-level nodes carry their Children (submenus).
// Only enabled nodes are returned; disabled nodes and their subtrees are hidden entirely.
func (s *Store) GetMenuTree() ([]protocol.MenuNode, error) {
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return nil, err
	}
	roots := make([]protocol.MenuNode, 0)
	children := map[string][]protocol.MenuNode{}
	for _, n := range nodes {
		if !n.Enabled {
			continue
		}
		if n.ParentID == "" {
			roots = append(roots, n)
		} else {
			children[n.ParentID] = append(children[n.ParentID], n)
		}
	}
	for i := range roots {
		roots[i].Children = children[roots[i].ID]
	}
	return roots, nil
}

// SaveMenuNode inserts or updates a menu node (upsert by ID).
func (s *Store) SaveMenuNode(n protocol.MenuNode) error {
	n.ID = strings.TrimSpace(n.ID)
	if n.ID == "" {
		return errors.New("菜单节点 ID 不能为空")
	}
	if n.Label == "" {
		return errors.New("菜单节点显示名称不能为空")
	}
	if n.Type == "" {
		n.Type = protocol.MenuList
	}
	return s.kvPut(menuKeyPrefix+n.ID, n)
}

// DeleteMenuNode removes a node and all its descendants (cascade).
func (s *Store) DeleteMenuNode(id string) error {
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return err
	}
	removed := map[string]bool{id: true}
	// Repeated scans handle subtrees of any depth.
	for changed := true; changed; {
		changed = false
		for _, n := range nodes {
			if removed[n.ParentID] && !removed[n.ID] {
				removed[n.ID] = true
				changed = true
			}
		}
	}
	for nodeID := range removed {
		if err := s.kvDelete(menuKeyPrefix + nodeID); err != nil {
			return err
		}
	}
	return nil
}

// EnsureDefaultMenu seeds the 17yoo-style left menu when the menu tree is empty,
// so the IDC frontend and clients work out of the box. It never overwrites data after the first save in production:
// an existing database keeps its current menu until it is edited or reset manually (see docs/MENU-FORMAT.md).
//
// Shape: four fixed top-level entries (home / recent / hot / all). The first three are list nodes whose
// ID carries the built-in view semantics; "all" is a group whose children drill down by game category.
// No protocol changes are needed: every behavior is expressed with existing MenuNode fields.
func (s *Store) EnsureDefaultMenu() error {
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return err
	}
	if len(nodes) > 0 {
		return nil
	}
	// The first four categories exist in the crawled games; role/strategy/sports are
	// reserved for future crawled data and render empty until games use those categories.
	cats := []struct{ id, label, icon string }{
		{"all_action", "动作", "fire"},
		{"all_shooter", "射击", "fire"},
		{"all_puzzle", "益智", "star"},
		{"all_casual", "休闲", "game"},
		{"all_role", "角色", "game"},
		{"all_strategy", "策略", "tool"},
		{"all_sports", "体育", "star"},
	}
	defaults := []protocol.MenuNode{
		// 一级 1：首页 - 精选游戏（客户端按 id=home 取各分类头部游戏）
		{ID: "home", Type: protocol.MenuList, Label: "首页", Icon: "home", SortOrder: 1, Enabled: true, Display: "grid"},
		// 一级 2：最近玩过 - 本机点击历史（客户端按 id=recent 取 clicks 中 >0 的游戏）
		{ID: "recent", Type: protocol.MenuList, Label: "最近玩过", Icon: "history", SortOrder: 2, Enabled: true, Display: "grid"},
		// 一级 3：热门游戏 - 分类排行榜（filter_cats 限定为已有数据的分类，display=rank）
		{ID: "hot", Type: protocol.MenuList, Label: "热门游戏", Icon: "fire", SortOrder: 3, Enabled: true, Display: "rank", FilterCats: []string{"动作", "射击", "益智", "休闲"}},
		// 一级 4：游戏大全 - 分类下钻（children 为分类 list 节点，下方 submenu 展示）
		{ID: "all", Type: protocol.MenuGroup, Label: "游戏大全", Icon: "grid", SortOrder: 4, Enabled: true, Display: "grid"},
	}
	for i, cat := range cats {
		defaults = append(defaults, protocol.MenuNode{
			ID:         cat.id,
			ParentID:   "all",
			Type:       protocol.MenuList,
			Label:      cat.label,
			Icon:       cat.icon,
			SortOrder:  i + 1,
			Enabled:    true,
			FilterCats: []string{cat.label},
			Display:    "grid",
		})
	}
	for _, n := range defaults {
		if err := s.SaveMenuNode(n); err != nil {
			return err
		}
	}
	return nil
}
