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

// EnsureDefaultMenu seeds demo data (one of each kind) when the menu tree is empty,
// so the IDC frontend and clients work out of the box. It never overwrites data after the first save in production.
func (s *Store) EnsureDefaultMenu() error {
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return err
	}
	if len(nodes) > 0 {
		return nil
	}
	defaults := []protocol.MenuNode{
		// Kind 1: top-level group → submenu → game list (rank = per-category leaderboard)
		{ID: "hot_games", Type: protocol.MenuGroup, Label: "热门游戏", Icon: "fire", SortOrder: 1, Enabled: true, Display: "rank"},
		{ID: "hot_action", ParentID: "hot_games", Type: protocol.MenuList, Label: "动作", SortOrder: 1, Enabled: true, FilterCats: []string{"动作"}, Display: "rank"},
		{ID: "hot_shooter", ParentID: "hot_games", Type: protocol.MenuList, Label: "射击", SortOrder: 2, Enabled: true, FilterCats: []string{"射击"}, Display: "rank"},
		{ID: "hot_puzzle", ParentID: "hot_games", Type: protocol.MenuList, Label: "益智", SortOrder: 3, Enabled: true, FilterCats: []string{"益智"}, Display: "rank"},
		// Kind 2: top-level game list (rank = per-category leaderboard)
		{ID: "game_rank", Type: protocol.MenuList, Label: "游戏排行", Icon: "game", SortOrder: 2, Enabled: true, FilterCats: []string{"动作", "射击", "益智", "休闲"}, Display: "rank"},
		// Kind 3: top-level web page
		{ID: "web_games", Type: protocol.MenuWeb, Label: "网页游戏", Icon: "globe", SortOrder: 3, Enabled: true, Target: "https://www.4399.com", DisplayMode: "iframe"},
	}
	for _, n := range defaults {
		if err := s.SaveMenuNode(n); err != nil {
			return err
		}
	}
	return nil
}
