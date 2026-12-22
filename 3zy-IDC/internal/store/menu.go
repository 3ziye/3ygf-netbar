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
	"fmt"
	"hash/fnv"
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

// EnsureDefaultMenu seeds the four top-level entries when the menu tree is
// empty. Category submenus under "all" are generated from the actual resources
// by EnsureMenuCategories so the menu always mirrors what was crawled.
func (s *Store) EnsureDefaultMenu() error {
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return err
	}
	if len(nodes) > 0 {
		return nil
	}
	defaults := []protocol.MenuNode{
		// 一级 1：首页 - 精选游戏（客户端按 id=home 取各分类头部游戏）
		{ID: "home", Type: protocol.MenuList, Label: "首页", Icon: "home", SortOrder: 1, Enabled: true, Display: "grid"},
		// 一级 2：最近玩过 - 本机点击历史（客户端按 id=recent 取 clicks 中 >0 的游戏）
		{ID: "recent", Type: protocol.MenuList, Label: "最近玩过", Icon: "history", SortOrder: 2, Enabled: true, Display: "grid"},
		// 一级 3：热门游戏 - 分类排行榜（filter_cats 限定为已有数据的分类，display=rank）
		{ID: "hot", Type: protocol.MenuList, Label: "热门游戏", Icon: "fire", SortOrder: 3, Enabled: true, Display: "rank", FilterCats: []string{"动作", "射击", "益智", "休闲"}},
		// 一级 4：游戏大全 - 分类下钻（children 由 EnsureMenuCategories 按资源分类补齐）
		{ID: "all", Type: protocol.MenuGroup, Label: "游戏大全", Icon: "grid", SortOrder: 4, Enabled: true, Display: "grid"},
	}
	for _, n := range defaults {
		if err := s.SaveMenuNode(n); err != nil {
			return err
		}
	}
	return s.EnsureMenuCategories()
}

// knownCategoryIDs keeps stable, readable node IDs for the common categories
// seeded by older versions so re-running never duplicates them.
var knownCategoryIDs = map[string]string{
	"动作":  "all_action",
	"射击":  "all_shooter",
	"益智":  "all_puzzle",
	"休闲":  "all_casual",
	"角色扮演": "all_role",
	"策略":  "all_strategy",
	"体育":  "all_sports",
}

func categoryNodeID(cat string) string {
	if id, ok := knownCategoryIDs[cat]; ok {
		return id
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(cat))
	return fmt.Sprintf("all_cat_%08x", h.Sum32())
}

// EnsureMenuCategories guarantees that every category present in the
// resources has a list node under the "all" (游戏大全) group. Existing nodes
// are left untouched (so admin edits survive); missing categories are added
// ordered by resource count. A stale node whose filter_cats match nothing
// (e.g. old all_role="角色") is not deleted automatically.
func (s *Store) EnsureMenuCategories() error {
	list := s.List()
	counts := map[string]int{}
	for _, r := range list.Resources {
		if c := strings.TrimSpace(r.Category); c != "" {
			counts[c]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	nodes, err := s.ListMenuNodes()
	if err != nil {
		return err
	}
	hasAll := false
	covered := map[string]bool{}
	maxSort := 0
	for _, n := range nodes {
		if n.ID == "all" {
			hasAll = true
		}
		if n.ParentID == "all" {
			if n.SortOrder > maxSort {
				maxSort = n.SortOrder
			}
			for _, c := range n.FilterCats {
				covered[strings.TrimSpace(c)] = true
			}
		}
	}
	if !hasAll {
		if err := s.SaveMenuNode(protocol.MenuNode{ID: "all", Type: protocol.MenuGroup, Label: "游戏大全", Icon: "grid", SortOrder: 4, Enabled: true, Display: "grid"}); err != nil {
			return err
		}
	}
	missing := make([]string, 0)
	for c := range counts {
		if !covered[c] {
			missing = append(missing, c)
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		if counts[missing[i]] != counts[missing[j]] {
			return counts[missing[i]] > counts[missing[j]]
		}
		return missing[i] < missing[j]
	})
	for i, c := range missing {
		id := categoryNodeID(c)
		if _, exists := nodesByID(nodes, id); exists {
			// An ID collision with an unrelated node: fall back to a suffixed ID.
			id = fmt.Sprintf("%s_%d", id, i+1)
		}
		n := protocol.MenuNode{
			ID:         id,
			ParentID:   "all",
			Type:       protocol.MenuList,
			Label:      c,
			Icon:       "game",
			SortOrder:  maxSort + i + 1,
			Enabled:    true,
			FilterCats: []string{c},
			Display:    "grid",
		}
		if err := s.SaveMenuNode(n); err != nil {
			return err
		}
	}
	return nil
}

func nodesByID(nodes []protocol.MenuNode, id string) (protocol.MenuNode, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
	}
	return protocol.MenuNode{}, false
}
