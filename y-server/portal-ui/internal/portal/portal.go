package portal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"netbar-common/httpclient"
	"y-IDC/protocol"
	"portal-ui/internal/clients"
)

// Portal is the core of portal: local cache + sync with IDC + aggregated delivery.
type Portal struct {
	mu         sync.RWMutex
	idcURL     string
	cacheDir   string
	manifest   *protocol.Manifest
	oem        protocol.OEMConfig
	i18n       map[string]map[string]string // lang -> entries
	skins      []protocol.Skin
	layout     *protocol.LayoutConfig // UI layout config delivered by IDC
	lastSync   time.Time
	offline    bool // last IDC sync failed; serving from local cache
	httpClient *http.Client
	modules    *clients.Hub
	updatesDir string                           // special-resource update packages root
	version    string                           // portal version (reported on /health)
	updates    map[string]protocol.TargetUpdate // installed package per target end
}

// New creates a Portal.
func New(idcURL, cacheDir string) (*Portal, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	p := &Portal{
		idcURL:     strings.TrimRight(idcURL, "/"),
		cacheDir:   cacheDir,
		i18n:       map[string]map[string]string{},
		httpClient: httpclient.NoProxy(20 * time.Second),
		modules:    clients.New(idcURL),
		// Default: a sibling "updates" directory next to the cache directory.
		updatesDir: filepath.Join(filepath.Dir(filepath.Clean(cacheDir)), "updates"),
	}
	p.updates = p.loadUpdates()
	p.oem = protocol.OEMConfig{
		AppName: "NetBar", IconFile: "", DefaultLang: "zh-CN",
		DefaultSkin: "neon", SplashText: "欢迎光临", SupportEmail: "",
	}
	// 离线回退：启动时先加载上次成功同步的清单快照，IDC 不可达时仍可服务菜单与资源。
	if m, ts, err := p.loadCachedManifest(); err == nil {
		p.rebuild(m)
		p.mu.Lock()
		p.lastSync = ts
		p.mu.Unlock()
	}
	return p, nil
}

const manifestCacheFile = "manifest.json"

func (p *Portal) loadCachedManifest() (*protocol.Manifest, time.Time, error) {
	data, err := os.ReadFile(filepath.Join(p.cacheDir, manifestCacheFile))
	if err != nil {
		return nil, time.Time{}, err
	}
	var m protocol.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, time.Time{}, err
	}
	info, err := os.Stat(filepath.Join(p.cacheDir, manifestCacheFile))
	if err != nil {
		return nil, time.Time{}, err
	}
	return &m, info.ModTime(), nil
}

func (p *Portal) saveCachedManifest(m *protocol.Manifest) {
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	tmp := filepath.Join(p.cacheDir, manifestCacheFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(p.cacheDir, manifestCacheFile))
}

// Sync fetches the manifest from IDC and downloads changed resources (via the layer3 middle layer).
func (p *Portal) Sync() (int, error) {
	resp, err := p.httpClient.Get(p.idcURL + "/api/manifest")
	if err != nil {
		p.setOffline(true)
		return 0, fmt.Errorf("拉取 IDC 清单失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		p.setOffline(true)
		return 0, fmt.Errorf("拉取 IDC 清单失败: HTTP %d", resp.StatusCode)
	}
	var m protocol.Manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return 0, err
	}

	downloaded := 0
	for _, res := range m.Resources {
		// URL entries have no file content (they only register a web address) and are excluded from download and hash checks.
		if res.LaunchType == protocol.LaunchURL {
			continue
		}
		local := filepath.Join(p.cacheDir, res.ID)
		if fileHash(local) == res.Hash {
			continue // hash matches, skip (incremental update)
		}
		data, err := p.download(res.ID)
		if err != nil {
			p.setOffline(true)
			return downloaded, fmt.Errorf("下载 %s 失败: %w", res.ID, err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != res.Hash {
			p.setOffline(true)
			return downloaded, fmt.Errorf("资源 %s 校验失败", res.ID)
		}
		if err := os.WriteFile(local, data, 0o644); err != nil {
			return downloaded, err
		}
		downloaded++
	}

	p.applyPackages(&m)
	p.rebuild(&m)
	p.saveCachedManifest(&m)
	p.mu.Lock()
	p.lastSync = time.Now()
	p.offline = false
	p.mu.Unlock()
	return downloaded, nil
}

func (p *Portal) setOffline(v bool) {
	p.mu.Lock()
	p.offline = v
	p.mu.Unlock()
}

// Offline reports whether the last IDC sync failed and cached data is being served.
func (p *Portal) Offline() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.offline
}

// SetVersion sets the portal version shown on /health.
func (p *Portal) SetVersion(v string) {
	p.mu.Lock()
	p.version = v
	p.mu.Unlock()
}

// SetUpdatesDir overrides the update-package install root and reloads its state.
func (p *Portal) SetUpdatesDir(dir string) {
	if dir == "" {
		return
	}
	p.mu.Lock()
	p.updatesDir = dir
	p.mu.Unlock()
	state := p.loadUpdates()
	p.mu.Lock()
	p.updates = state
	p.mu.Unlock()
}

// Updates returns a copy of the installed update-package versions per target end.
func (p *Portal) Updates() map[string]protocol.TargetUpdate {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]protocol.TargetUpdate, len(p.updates))
	for k, v := range p.updates {
		out[k] = v
	}
	return out
}

func (p *Portal) download(id string) ([]byte, error) {
	resp, err := p.httpClient.Get(p.idcURL + "/api/files/" + id)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// rebuild reconstructs OEM, language packs, and skins from cached files.
func (p *Portal) rebuild(m *protocol.Manifest) {
	oem := protocol.OEMConfig{AppName: "NetBar", DefaultLang: "zh-CN", DefaultSkin: "neon", SplashText: "欢迎光临"}
	i18n := map[string]map[string]string{}
	skins := []protocol.Skin{}
	var layout *protocol.LayoutConfig

	// configFrom tracks whether a config area was provided by a config singleton (higher priority than legacy kind resources).
	configFrom := map[string]bool{}
	for _, res := range m.Resources {
		data, err := os.ReadFile(filepath.Join(p.cacheDir, res.ID))
		if err != nil {
			continue
		}
		// New-style area config: kind=config, name selects the area, singleton overrides.
		if res.Kind == "config" {
			switch res.Name {
			case "layout":
				var cfg protocol.LayoutConfig
				if json.Unmarshal(data, &cfg) == nil {
					layout = &cfg
					configFrom["layout"] = true
				}
			case "oem":
				var cfg protocol.OEMConfig
				if json.Unmarshal(data, &cfg) == nil {
					oem = cfg
					configFrom["oem"] = true
				}
			case "i18n":
				dict := map[string]string{}
				if json.Unmarshal(data, &dict) == nil {
					lang := res.Lang
					if lang == "" {
						lang = p.oem.DefaultLang
					}
					if lang == "" {
						lang = "zh-CN"
					}
					i18n[lang] = dict
					configFrom["i18n"] = true
				}
			}
			continue
		}
		switch res.Kind {
		case protocol.KindOEM:
			if configFrom["oem"] {
				continue
			}
			var cfg protocol.OEMConfig
			if json.Unmarshal(data, &cfg) == nil {
				oem = cfg
			}
		case protocol.KindI18n:
			if configFrom["i18n"] {
				continue
			}
			dict := map[string]string{}
			if json.Unmarshal(data, &dict) == nil {
				lang := res.Lang
				if lang == "" {
					lang = "zh-CN"
				}
				i18n[lang] = dict
			}
		case protocol.KindSkin:
			var skin protocol.Skin
			if json.Unmarshal(data, &skin) == nil {
				if skin.ID == "" {
					skin.ID = res.ID
				}
				skins = append(skins, skin)
			}
		case protocol.KindLayout:
			if configFrom["layout"] {
				continue
			}
			// Layout config is a JSON resource; a parse failure does not overwrite the old config (keeps the last valid layout).
			var cfg protocol.LayoutConfig
			if json.Unmarshal(data, &cfg) == nil {
				layout = &cfg
			}
		}
	}
	sort.Slice(skins, func(i, j int) bool { return skins[i].ID < skins[j].ID })

	p.mu.Lock()
	defer p.mu.Unlock()
	p.manifest = m
	p.oem = oem
	p.i18n = i18n
	p.skins = skins
	// Keep the last valid config when this round delivers no layout (incremental-sync tolerance).
	if layout != nil || p.layout == nil {
		p.layout = layout
	}
}

// toEntry converts an IDC resource into a menu entry delivered to clients.
// Game and common-software packages use the file launch mode; URL entries jump directly per launch_type.
func toEntry(res protocol.Resource) MenuEntry {
	launchType := res.LaunchType
	if launchType == "" {
		launchType = protocol.LaunchFile
	}
	category := res.Category
	if category == "" {
		switch res.Kind {
		case protocol.KindApp:
			category = "常用软件"
		case protocol.KindMovie:
			category = "影视"
		default:
			category = "网吧游戏"
		}
	}
	return MenuEntry{
		ID: res.ID, Code: res.Code, Name: res.Name, Version: res.Version,
		Category: category, Platform: res.Platform, LaunchType: launchType, Target: res.Target,
		Hash: res.Hash, Size: res.Size, URL: "/api/files/" + res.ID,
		Source:     res.Kind,
		LaunchArgs: res.LaunchArgs, Description: res.Description,
		Icon: res.Icon, Developer: res.Developer, Hot: res.Hot,
		HotScore: res.HotScore, Sales: res.Sales,
		Requirements: res.Requirements, Screenshots: res.Screenshots,
		Tags: res.Tags, GameURL: res.GameURL,
	}
}

// GameRef describes a game available from IDC; it feeds portal-ui's group game pool.
type GameRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Platform string `json:"platform,omitempty"`
}

// GameCatalog returns all game packages delivered by IDC (the source of the group game pool).
func (p *Portal) GameCatalog() []GameRef {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := []GameRef{}
	if p.manifest == nil {
		return out
	}
	for _, res := range p.manifest.Resources {
		if res.Kind != protocol.KindGame {
			continue
		}
		out = append(out, GameRef{ID: res.ID, Name: res.Name, Category: toEntry(res).Category, Platform: string(res.Platform)})
	}
	return out
}

// Boot builds the aggregate data for client startup (full catalog, no group filter).
func (p *Portal) Boot(lang string) BootResponse {
	return p.buildBoot(lang)
}

// BootForGroup builds startup data restricted to a group's game IDs. The game,
// menu and category lists follow the order of gameIDs (the group's sort order).
func (p *Portal) BootForGroup(lang string, gameIDs []string, group map[string]any) BootResponse {
	resp := p.buildBoot(lang)
	order := make(map[string]int, len(gameIDs))
	for i, id := range gameIDs {
		if _, ok := order[id]; !ok {
			order[id] = i
		}
	}
	resp.Games = filterByOrder(resp.Games, order)
	resp.Menu = filterByOrder(resp.Menu, order)
	categories := map[string][]MenuEntry{}
	for _, item := range resp.Menu {
		categories[item.Category] = append(categories[item.Category], item)
	}
	resp.Categories = categories
	resp.Group = group
	return resp
}

func filterByOrder(entries []MenuEntry, order map[string]int) []MenuEntry {
	out := make([]MenuEntry, 0, len(order))
	for _, item := range entries {
		if _, ok := order[item.ID]; ok {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].ID] < order[out[j].ID] })
	return out
}

// buildBoot does the actual aggregation; Boot and BootForGroup wrap it.
func (p *Portal) buildBoot(lang string) BootResponse {
	// Fetch backend snapshots concurrently first, without holding the cache lock, so slow calls do not block sync.
	snapshot := p.modules.Snapshot()
	p.mu.RLock()
	defer p.mu.RUnlock()

	dict := map[string]string{}
	if d, ok := p.i18n[lang]; ok {
		dict = d
	} else if d, ok := p.i18n[p.oem.DefaultLang]; ok {
		dict = d
	}
	menu := []MenuEntry{}
	games := []MenuEntry{}
	list := []MenuEntry{}
	categories := map[string][]MenuEntry{}
	if p.manifest != nil {
		for _, res := range p.manifest.Resources {
			// Games, common software, and movies go into the menu; skins/language packs/OEM use their own fields.
			if res.Kind != protocol.KindGame && res.Kind != protocol.KindApp && res.Kind != protocol.KindMovie {
				continue
			}
			item := toEntry(res)
			menu = append(menu, item)
			categories[item.Category] = append(categories[item.Category], item)
			if res.Kind == protocol.KindGame {
				games = append(games, item)
			}
			// update_list drives the client's "更新任务" counter, so it must only
			// contain entries that actually need a local download/update (file
			// launch). URL/web entries open directly and need no client-side sync;
			// listing every catalog item here made all web games look like pending
			// update tasks.
			if res.LaunchType != protocol.LaunchURL {
				list = append(list, item)
			}
		}
	}
	revision := ""
	var menuTree []protocol.MenuNode
	if p.manifest != nil {
		revision = p.manifest.GeneratedAt
		menuTree = p.manifest.MenuTree
	}
	return BootResponse{
		OEM: p.oem, I18n: dict, Skins: p.skins,
		Games: games, Menu: menu, Categories: categories,
		UpdateList: list, Layout: p.layout, MenuTree: menuTree, IDCRevision: revision,
		Modules: snapshot,
	}
}

// Modules returns the connection status of each backend program for troubleshooting.
func (p *Portal) Modules() map[string]string {
	return p.modules.Snapshot().Status
}

// Connections actively probes all HTTP connections and returns topology status and count summary.
func (p *Portal) Connections() clients.ConnectionReport {
	return p.modules.Probe()
}

// ClientCount returns the number of customer machines whose heartbeats are online (client = Net cafe client + client machine daemon).
func (p *Portal) ClientCount() int {
	var machines []struct {
		Status string `json:"status"`
	}
	if err := p.modules.Call("clientmgrd", "/api/machines", &machines); err != nil {
		return 0
	}
	n := 0
	for _, m := range machines {
		if m.Status == "online" {
			n++
		}
	}
	return n
}

// LocalFile returns the bytes of a locally cached resource.
// Only bare resource IDs are accepted to prevent path traversal outside cacheDir.
func (p *Portal) LocalFile(id string) ([]byte, bool) {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(p.cacheDir, id))
	if err != nil {
		return nil, false
	}
	return data, true
}

// Status returns the sync status.
func (p *Portal) Status() map[string]any {
	p.mu.RLock()
	defer p.mu.RUnlock()
	count := 0
	if p.manifest != nil {
		count = len(p.manifest.Resources)
	}
	updates := make(map[string]protocol.TargetUpdate, len(p.updates))
	for k, v := range p.updates {
		updates[k] = v
	}
	return map[string]any{
		"ok": true, "module": "portal-ui", "role": "server", "version": p.version, "resource_count": count,
		"last_sync": p.lastSync.Format(time.RFC3339), "languages": len(p.i18n),
		"offline": p.offline, "updates": updates,
	}
}

func fileHash(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
