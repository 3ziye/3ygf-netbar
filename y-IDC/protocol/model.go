// Package model defines the resource protocol shared between IDC and y-server.
package protocol

import "strings"

// ResourceKind enumerates resource types: game packages, app packages, skins, language packs, OEM configs, theme icons.
type ResourceKind string

const (
	KindGame   ResourceKind = "game"   // Game package: downloaded and installed locally, then launched
	KindApp    ResourceKind = "app"    // App package: preinstalled software, launchable once registered in the menu
	KindMovie  ResourceKind = "movie"  // Movie resource: a local package or a URL playback page
	KindSkin   ResourceKind = "skin"   // Skin
	KindI18n   ResourceKind = "i18n"   // Language pack
	KindOEM    ResourceKind = "oem"    // OEM configuration
	KindLayout ResourceKind = "layout" // UI layout config: text/entries per area, stored as a JSON resource
	// KindPackage is a client/server/cashier update package (special resource); the store server installs it per target.
	KindPackage ResourceKind = "package"
)

// LaunchType describes how an entry is opened.
type LaunchType string

const (
	// LaunchFile means the entry is a local executable (game or app package).
	LaunchFile LaunchType = "file"
	// LaunchURL means the entry is a web link, opened in the system default browser.
	LaunchURL LaunchType = "url"
)

// Platform is the operating-system platform a game/app package runs on.
// Web-only URL entries leave Platform empty.
type Platform string

const (
	PlatformWindows Platform = "windows"
	PlatformLinux   Platform = "linux"
	PlatformMac     Platform = "mac"
)

// NormalizePlatform canonicalizes a platform name; unknown/empty values return "".
func NormalizePlatform(p string) Platform {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "windows", "win", "win32", "win64":
		return PlatformWindows
	case "linux":
		return PlatformLinux
	case "mac", "macos", "darwin", "osx":
		return PlatformMac
	}
	return ""
}

// Resource is one resource record. ID is server-generated; Hash is the file's SHA-256.
// Code is the human-shareable resource code (e.g. GAME-8F3K2Q7M): stable, readable, and manually enterable.
type Resource struct {
	ID   string `json:"id"`
	Code string `json:"code,omitempty"`
	// Source is the upstream origin of an imported entry (e.g. "17yoo", "4399"); empty for manual uploads.
	Source  string       `json:"source,omitempty"`
	Kind    ResourceKind `json:"kind"`
	Name    string       `json:"name"`
	Lang    string       `json:"lang,omitempty"` // For i18n resources, e.g. zh-CN
	Version string       `json:"version"`
	Hash    string       `json:"hash"`
	Size    int64        `json:"size"`
	Origin  string       `json:"origin"` // Original upload filename
	// Category is the menu group (e.g. "Popular Games", "Office Tools"); empty falls into the default group.
	Category string `json:"category,omitempty"`
	// Platform is the target OS for local game/app packages (windows/linux/mac); empty for web-only entries.
	Platform Platform `json:"platform,omitempty"`
	// LaunchType decides what a menu click does: file launches a local program, url opens a web page.
	LaunchType LaunchType `json:"launch_type,omitempty"`
	// Target is the URL for url entries; empty for file entries, which use local path rules.
	Target string `json:"target,omitempty"`
	// LaunchArgs are startup arguments for a local program (file type), passed by the daemon when spawning; e.g. "-windowed -noborder".
	LaunchArgs string `json:"launch_args,omitempty"`
	// Description is the intro text on the game detail page.
	Description string `json:"description,omitempty"`
	// Icon is the game icon URL or identifier; when empty, the client shows a color block with the first letter.
	Icon string `json:"icon,omitempty"`
	// Developer is the developer/publisher.
	Developer string `json:"developer,omitempty"`
	// Hot controls whether the "hot" badge is shown.
	Hot bool `json:"hot,omitempty"`
	// HotScore is the popularity score (higher is hotter) for leaderboard sorting; 0 means unset.
	HotScore int `json:"hot_score,omitempty"`
	// Sales is the play/sales count, the secondary leaderboard sort key; 0 means unset.
	Sales int `json:"sales,omitempty"`
	// Requirements is the config-requirements text on the game detail page (e.g. "Win10 / 8GB / GTX1060").
	Requirements string `json:"requirements,omitempty"`
	// Screenshots is the screenshot URL list on the game detail page (URLs or /api/files/{id} references).
	Screenshots []string `json:"screenshots,omitempty"`
	// Tags are display tags (e.g. "action", "Flash", "69MB"), shown as chips on the detail page.
	Tags []string `json:"tags,omitempty"`
	// GameURL is the actual playable URL (4399's _strGamePath), shown on the detail page.
	GameURL string `json:"game_url,omitempty"`
}

// MenuEntry is a menu item delivered to clients, shared by games and app packages.
// Clients do not distinguish sources: all clicks use the ID, and the local daemon decides how to open.
type MenuEntry struct {
	ID      string `json:"id"`
	Code    string `json:"code,omitempty"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// Category is the group name used by the client for sectioned display.
	Category string `json:"category,omitempty"`
	// Platform is the target OS for local game/app packages (windows/linux/mac); empty for web entries.
	Platform Platform `json:"platform,omitempty"`
	// LaunchType: file = launch a local program, url = open a web page.
	LaunchType LaunchType `json:"launch_type"`
	// Target is the address for url entries.
	Target string `json:"target,omitempty"`
	// Hash/Size/URL are used for update progress and downloads (file-type packages).
	Hash string `json:"hash,omitempty"`
	Size int64  `json:"size,omitempty"`
	URL  string `json:"url,omitempty"`
	// Source marks the entry origin: game = game package, app = app package, url = web-only.
	Source ResourceKind `json:"source"`
	// LaunchArgs are local program arguments (file type), passed by the daemon when spawning.
	LaunchArgs string `json:"launch_args,omitempty"`
	// Description is the intro text on the game detail page.
	Description string `json:"description,omitempty"`
	// Icon is the game icon URL or identifier; when empty, the client shows a color block with the first letter.
	Icon string `json:"icon,omitempty"`
	// Developer is the developer/publisher.
	Developer string `json:"developer,omitempty"`
	// Hot controls whether the "hot" badge is shown.
	Hot bool `json:"hot,omitempty"`
	// HotScore is the popularity score (higher is hotter) for leaderboard sorting.
	HotScore int `json:"hot_score,omitempty"`
	// Sales is the play/sales count, the secondary leaderboard sort key.
	Sales int `json:"sales,omitempty"`
	// Requirements is the config-requirements text on the game detail page.
	Requirements string `json:"requirements,omitempty"`
	// Screenshots is the screenshot URL list on the game detail page.
	Screenshots []string `json:"screenshots,omitempty"`
	// Tags are display tags, shown as chips on the client detail page.
	Tags []string `json:"tags,omitempty"`
	// GameURL is the actual playable URL, shown on the detail page.
	GameURL string `json:"game_url,omitempty"`
}

// MenuNodeType determines what a top-level menu shows when opened.
type MenuNodeType string

const (
	// MenuGroup is a group node: it holds no games itself; expanding shows Children (submenus).
	// Typical shape: "Popular Games" → "action/shooter/puzzle" → game list.
	MenuGroup MenuNodeType = "group"
	// MenuList is a list node: shows games directly (filtered by FilterCats / GameIDs), with no submenus.
	MenuList MenuNodeType = "list"
	// MenuWeb is a web node: clicking shows a page in the content area (DisplayMode=iframe) or opens the system browser (DisplayMode=browser).
	MenuWeb MenuNodeType = "web"
)

// MenuNode is a node in the menu tree; top-level menus and submenus share this structure.
// Storage: each node is one idc_kv row (key=menu:node:{id}), with ParentID forming the hierarchy;
// delivery assembles a tree via Children. All three kinds (group/list/web) share one table schema,
// and a new kind only needs a new Type constant, no schema change.
type MenuNode struct {
	ID        string       `json:"id"`
	ParentID  string       `json:"parent_id,omitempty"` // empty = top-level menu; non-empty = parent menu ID
	Type      MenuNodeType `json:"type"`                // group / list / web
	Label     string       `json:"label"`
	Icon      string       `json:"icon,omitempty"`       // game/globe/tool/fire
	SortOrder int          `json:"sort_order,omitempty"` // Sort order among siblings; smaller first
	Enabled   bool         `json:"enabled"`              // false hides it on the client

	// FilterCats filters a list node by resource categories (multiple allowed); empty means no filter.
	FilterCats []string `json:"filter_cats,omitempty"`
	// GameIDs explicitly lists resource IDs for a list node; when set, only these games show (takes precedence over FilterCats).
	GameIDs []string `json:"game_ids,omitempty"`
	// Target is the web node's address (http/https); with DisplayMode=iframe it is embedded in the content area.
	Target string `json:"target,omitempty"`
	// DisplayMode controls how a web node opens: browser = system browser / iframe = embedded in the content area.
	DisplayMode string `json:"display_mode,omitempty"`
	// Display controls list presentation: grid = game-card grid (default) / rank = leaderboards grouped by category.
	// Top-level menus like Popular and Rankings use rank: the content area groups by category, one leaderboard block each.
	Display string `json:"display,omitempty"`

	// Children is set only on group nodes: the list of submenus.
	Children []MenuNode `json:"children,omitempty"`
}

// Manifest is the full resource catalog IDC exposes to store servers.
type Manifest struct {
	GeneratedAt string     `json:"generated_at"`
	Resources   []Resource `json:"resources"`
	// MenuTree is the menu tree (top level + submenus), delivered alongside resources for server caching and client pass-through.
	MenuTree []MenuNode `json:"menu_tree,omitempty"`
	// Packages are enabled update packages (special resources) for store servers to auto-install per target end.
	Packages []PackageRecord `json:"packages,omitempty"`
}

// OEMConfig is the client OEM setup: app name, icon, default language, and default skin.
type OEMConfig struct {
	AppName      string `json:"app_name"`
	IconFile     string `json:"icon_file"`
	DefaultLang  string `json:"default_lang"`
	DefaultSkin  string `json:"default_skin"`
	SplashText   string `json:"splash_text"`
	SupportEmail string `json:"support_email"`
}

// Skin defines a skin/theme; the client renders the game menu from its color values.
type Skin struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Lang       string `json:"lang,omitempty"`
	Primary    string `json:"primary"`
	Accent     string `json:"accent"`
	Background string `json:"background"`
	Text       string `json:"text"`
}

// Bootstrap is the aggregated payload the server portal returns to clients.
type Bootstrap struct {
	OEM      OEMConfig         `json:"oem"`
	I18n     map[string]string `json:"i18n"`
	Skins    []Skin            `json:"skins"`
	Games    []Resource        `json:"games"`
	Manifest []Resource        `json:"manifest"`
}

// LayoutConfig is the client UI layout, delivered by IDC as a kind=layout JSON resource.
// It covers the five areas from the reference screenshot: top menu/user area, left menu, search & suggested keywords,
// the central content area (category tabs + game grid), and the bottom ad area.
// When not delivered, the client uses its built-in default layout, so it works out of the box.
type LayoutConfig struct {
	Header     LayoutHeader `json:"header"`
	Sidebar    []LayoutLink `json:"sidebar"`
	Search     LayoutSearch `json:"search"`
	Categories []LayoutLink `json:"categories"`
	Sorts      []string     `json:"sorts"`
	Footer     LayoutFooter `json:"footer"`
	// Ads is the list of internet-cafe marketing slots, supporting multiple rotating ads and placements.
	Ads []LayoutAd `json:"ads,omitempty"`
}

// LayoutHeader covers the top menu and user area.
type LayoutHeader struct {
	Logo      string `json:"logo"`       // Brand mark in the top-left
	Welcome   string `json:"welcome"`    // Welcome text
	Login     string `json:"login"`      // Login entry text
	Register  string `json:"register"`   // Register entry text
	UserLabel string `json:"user_label"` // Prefix for a logged-in user, e.g. "Welcome back"
}

// LayoutLink is the generic entry for left-menu items and content categories.
// With an empty Target, entries are filtered by Category; a non-empty URL opens a web page on click.
type LayoutLink struct {
	Label    string `json:"label"`
	Category string `json:"category,omitempty"`
	Target   string `json:"target,omitempty"`
	Icon     string `json:"icon,omitempty"` // Custom icon identifier, e.g. globe/game/tool
	// ID uniquely identifies an item so the left menu selects precisely, avoiding shared-Category items highlighting together.
	ID string `json:"id,omitempty"`
	// FilterCats are the resource categories shown on click (multiple allowed); empty filters by the single Category.
	FilterCats []string `json:"filter_cats,omitempty"`
}

// LayoutSearch covers the search and suggested-keyword area.
type LayoutSearch struct {
	Placeholder string   `json:"placeholder"`
	Button      string   `json:"button"`
	Keywords    []string `json:"keywords"`
}

// LayoutFooter is the bottom ad area; Target may be a URL or a menu entry ID.
type LayoutFooter struct {
	Enabled bool   `json:"enabled"`
	Text    string `json:"text"`
	Target  string `json:"target,omitempty"`
}

// LayoutAd is one marketing slot, placeable as a bottom banner, home popup, in-content banner, etc.
// Position is client-interpreted: footer/banner/popup; unrecognized values fall back to footer.
type LayoutAd struct {
	ID        string `json:"id,omitempty"`
	Title     string `json:"title,omitempty"`
	Text      string `json:"text"`
	Target    string `json:"target,omitempty"`
	Image     string `json:"image,omitempty"`    // Image resource ID or URL; empty means text only
	Position  string `json:"position,omitempty"` // footer/banner/popup
	Enabled   bool   `json:"enabled"`
	StartAt   string `json:"start_at,omitempty"` // Campaign start time (RFC3339); empty means immediately
	EndAt     string `json:"end_at,omitempty"`   // Campaign end time (RFC3339); empty means indefinite
	SortOrder int    `json:"sort_order,omitempty"`
}

// ===== Login & auth =====

// AdminLoginRequest is an admin login request.
type AdminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse returns the token and expiry on successful login.
type LoginResponse struct {
	OK        bool   `json:"ok"`
	Token     string `json:"token"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	ExpiresAt string `json:"expires_at"`
}

// ===== Server login & machine sync =====

// ServerLoginRequest is the register/login request a store server (portal-ui) sends to IDC.
type ServerLoginRequest struct {
	ServerID string `json:"server_id"` // Server ID, unique per store
	Name     string `json:"name"`      // Store name
	Version  string `json:"version"`   // Server version
	Secret   string `json:"secret"`    // Pre-shared key (the demo build only checks it is non-empty)
	MachineN int    `json:"machine_n"` // Machine count (optional)
}

// ServerLoginResponse is the login result; the token is used for later machine-state reports.
type ServerLoginResponse struct {
	OK        bool   `json:"ok"`
	Token     string `json:"token"`
	ServerID  string `json:"server_id"`
	ExpiresAt string `json:"expires_at"`
}

// MachineState is a status snapshot of one client machine (reported periodically by portal-ui).
type MachineState struct {
	MachineID string  `json:"machine_id"`
	Name      string  `json:"name,omitempty"`
	IP        string  `json:"ip,omitempty"`
	Version   string  `json:"version,omitempty"`   // Client (c-guardian) version reported by the machine
	Status    string  `json:"status"`              // online/offline/active/locked/ended
	Account   string  `json:"account,omitempty"`   // Currently logged-in account
	Balance   float64 `json:"balance,omitempty"`   // Current balance
	Remaining int64   `json:"remaining,omitempty"` // Seconds remaining
	LastSeen  string  `json:"last_seen,omitempty"`
}

// ServerReport is one server report payload: machine list + server status.
type ServerReport struct {
	ServerID   string         `json:"server_id"`
	Version    string         `json:"version,omitempty"`
	Machines   []MachineState `json:"machines"`
	ReportedAt string         `json:"reported_at,omitempty"`
}

// ServerRecord is a store server registered on the IDC side.
type ServerRecord struct {
	ServerID  string `json:"server_id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Online    bool   `json:"online"`
	LastLogin string `json:"last_login,omitempty"`
	LastSync  string `json:"last_sync,omitempty"`
	MachineN  int    `json:"machine_n"`
	CreatedAt string `json:"created_at,omitempty"`
}

// ServerDetail is server details: basic info + machine list.
type ServerDetail struct {
	ServerRecord
	Machines []MachineState `json:"machines"`
}

// ===== Patches (zip archives) =====

// PatchRecord is one patch: zip package + scheduled effective time + activation mode (on-demand/forced).
type PatchRecord struct {
	ID          string `json:"id"`             // Internal patch ID
	Code        string `json:"code,omitempty"` // Patch resource code, e.g. PATCH-8F3K2Q7M
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	ZipID       string `json:"zip_id"` // Zip resource ID
	Hash        string `json:"hash"`
	Size        int64  `json:"size"`
	EffectiveAt string `json:"effective_at"` // Scheduled effective time (RFC3339); empty means immediately
	Mode        string `json:"mode"`         // ondemand = on demand / force = forced
	Enabled     bool   `json:"enabled"`
	CreatedAt   string `json:"created_at,omitempty"`
}

// PatchConfig is the config manifest delivered to the client c-patcher.
// The downloader polls hourly and picks patches whose effective time has arrived.
type PatchConfig struct {
	GeneratedAt string        `json:"generated_at"`
	PollSeconds int           `json:"poll_seconds"` // Suggested polling interval (seconds), default 3600
	Patches     []PatchRecord `json:"patches"`
}

// ===== Special resources: update packages (client / server / cashier) =====

// PackageRecord is one update package keyed by an operator-chosen ID (e.g. pkg-client-1.2.3).
// Target is the end it updates: client / server / cashier. FileID points at the package bytes resource.
type PackageRecord struct {
	ID          string `json:"id"`
	Code        string `json:"code,omitempty"`
	Name        string `json:"name"`
	Target      string `json:"target"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	FileID      string `json:"file_id"`
	Hash        string `json:"hash,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Enabled     bool   `json:"enabled"`
	CreatedAt   string `json:"created_at,omitempty"`
}

// TargetUpdate is the installed update-package version of one target end on a store server.
type TargetUpdate struct {
	Version   string `json:"version"`
	PackageID string `json:"package_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Hash      string `json:"hash,omitempty"`
	Dir       string `json:"dir,omitempty"` // install dir relative to the updates root
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ServerUpdates is what a store server reports: the installed package version per target end.
type ServerUpdates struct {
	ServerID  string                  `json:"server_id"`
	UpdatedAt string                  `json:"updated_at,omitempty"`
	Targets   map[string]TargetUpdate `json:"targets"`
}

// ===== Config as resources (each top-level menu is a JSON resource) =====

// ConfigResource registers a top-level menu config as a JSON resource: code + description + field count.
// Data is the raw JSON of the config; ConfigID points to the config singleton in resources.
type ConfigResource struct {
	Code        string `json:"code"`        // Resource code, e.g. cfg_layout / cfg_oem
	Name        string `json:"name"`        // Top-level menu name, e.g. "UI Theme"
	Description string `json:"description"` // Resource description: what this config controls
	ConfigID    string `json:"config_id"`   // Corresponding config resource ID
	FieldCount  int    `json:"field_count"` // Number of top-level fields (for frontend display)
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// ===== Server layer3 =====

// LaunchConfig is the post-extraction launch config for a game package (written to launch.json).
type LaunchConfig struct {
	Exe     string `json:"exe"`      // Relative path inside the zip; empty lets layer3d locate it automatically
	Args    string `json:"args"`     // Launch arguments
	WorkDir string `json:"work_dir"` // Working directory; empty uses the exe's directory
}

// GamePackageConfig is the game package manifest for the layer3 server program.
// Game resources are whole zips + launch config; layer3d chunks them with resumable transfers and P2P sharing between servers.
type GamePackageConfig struct {
	GeneratedAt string            `json:"generated_at"`
	ChunkSize   int64             `json:"chunk_size"`
	Packages    []GamePackageItem `json:"packages"`
}

// GamePackageItem is one game package (from a kind=game resource).
type GamePackageItem struct {
	ID          string       `json:"id"`
	Code        string       `json:"code,omitempty"`
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Hash        string       `json:"hash"`
	Size        int64        `json:"size"`
	Category    string       `json:"category,omitempty"`
	Platform    Platform     `json:"platform,omitempty"`
	Description string       `json:"description,omitempty"`
	Developer   string       `json:"developer,omitempty"`
	Icon        string       `json:"icon,omitempty"`
	Hot         bool         `json:"hot,omitempty"`
	LaunchArgs  string       `json:"launch_args,omitempty"`
	Launch      LaunchConfig `json:"launch"`
}

// GameProgress is one server-side game update progress record (reported periodically by layer3d).
type GameProgress struct {
	ServerID   string  `json:"server_id"`
	GameID     string  `json:"game_id"`
	GameCode   string  `json:"game_code,omitempty"` // Game resource code, for cross-team communication
	GameName   string  `json:"game_name"`
	Platform   string  `json:"platform,omitempty"` // windows/linux/mac
	Version    string  `json:"version"`
	Hash       string  `json:"hash"`
	Status     string  `json:"status"` // pending/syncing/done/failed
	BytesDone  int64   `json:"bytes_done"`
	BytesTotal int64   `json:"bytes_total"`
	Percent    float64 `json:"percent"`
	Source     string  `json:"source"` // idc/peer
	ChunkDone  int     `json:"chunk_done"`
	ChunkTotal int     `json:"chunk_total"`
	Error      string  `json:"error,omitempty"`
	UpdatedAt  string  `json:"updated_at"`
	InstallDir string  `json:"install_dir,omitempty"`
}

// GameProgressBatch is one report batch (a server reports all game progress at once).
type GameProgressBatch struct {
	ServerID  string         `json:"server_id"`
	Version   string         `json:"version"`
	Reports   []GameProgress `json:"reports"`
	UpdatedAt string         `json:"updated_at"`
}

// ===== Licensing (from the license service, merged into IDC) =====

// LicenseRecord is a store license: controls whether the store may open, seat count, and feature modules.
type LicenseRecord struct {
	ServerID           string   `json:"server_id"`                     // Store server ID
	StoreName          string   `json:"store_name,omitempty"`          // Store name
	Seats              int      `json:"seats"`                         // Licensed seat count
	Modules            []string `json:"modules"`                       // Enabled feature modules: billing/shop/game/diskless/ops/audit
	ValidFrom          string   `json:"valid_from,omitempty"`          // Start date (RFC3339 or YYYY-MM-DD)
	ValidUntil         string   `json:"valid_until"`                   // Expiry date
	GraceDays          int      `json:"grace_days"`                    // Offline grace days after expiry
	Status             string   `json:"status"`                        // active / disabled
	MachineFingerprint string   `json:"machine_fingerprint,omitempty"` // Machine fingerprint binding (optional; when set, must match)
	Note               string   `json:"note,omitempty"`
	UpdatedAt          string   `json:"updated_at,omitempty"`
	CreatedAt          string   `json:"created_at,omitempty"`
}

// LicenseCheckResult is the result of a startup/renewal license check.
type LicenseCheckResult struct {
	Allowed    bool     `json:"allowed"`
	ServerID   string   `json:"server_id"`
	Reason     string   `json:"reason,omitempty"` // Rejection reason or grace-period notice
	Seats      int      `json:"seats,omitempty"`
	Modules    []string `json:"modules,omitempty"`
	ValidUntil string   `json:"valid_until,omitempty"`
	GraceDays  int      `json:"grace_days,omitempty"`
	ServerTime string   `json:"server_time"`
}

// ===== Operations reports (merged into IDC) =====

// StoreDailyStats is one store's daily metrics (reported periodically; IDC only aggregates, never writes back).
type StoreDailyStats struct {
	ServerID      string  `json:"server_id"`
	Date          string  `json:"date"`           // YYYY-MM-DD (store local date)
	Sessions      int     `json:"sessions"`       // Session count
	Revenue       float64 `json:"revenue"`        // Session revenue (CNY)
	ShopRevenue   float64 `json:"shop_revenue"`   // Shop/top-up revenue (CNY)
	NewMembers    int     `json:"new_members"`    // New members
	ActiveMembers int     `json:"active_members"` // Active member count
	SeatHours     float64 `json:"seat_hours"`     // Total session hours
	Seats         int     `json:"seats"`          // Store seat count (for occupancy)
	ReportedAt    string  `json:"reported_at,omitempty"`
}

// SeatRate computes occupancy: session hours / (seats * 24h).
func (s StoreDailyStats) SeatRate() float64 {
	if s.Seats <= 0 {
		return 0
	}
	return s.SeatHours / float64(s.Seats) / 24
}

// ReportSummary is a cross-store aggregation result.
type ReportSummary struct {
	From        string            `json:"from"`
	To          string            `json:"to"`
	Stores      int               `json:"stores"`
	Sessions    int               `json:"sessions"`
	Revenue     float64           `json:"revenue"`
	ShopRevenue float64           `json:"shop_revenue"`
	SeatHours   float64           `json:"seat_hours"`
	NewMembers  int               `json:"new_members"`
	PerStore    []StoreDailyStats `json:"per_store"`
}

// ===== Remote ops (merged into IDC) =====

// ComponentHealth is the health of one component on a store server.
type ComponentHealth struct {
	Name      string `json:"name"`   // cashierd/clientmgrd/layer3d/...
	Status    string `json:"status"` // up / degraded / down
	LatencyMs int    `json:"latency_ms,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// OpsHeartbeat is a store server's ops heartbeat: machine metrics + component health.
type OpsHeartbeat struct {
	ServerID   string            `json:"server_id"`
	CpuPercent float64           `json:"cpu_percent,omitempty"`
	MemPercent float64           `json:"mem_percent,omitempty"`
	DiskFreeGB float64           `json:"disk_free_gb,omitempty"`
	NetInMbps  float64           `json:"net_in_mbps,omitempty"`
	NetOutMbps float64           `json:"net_out_mbps,omitempty"`
	Components []ComponentHealth `json:"components,omitempty"`
	ReportedAt string            `json:"reported_at,omitempty"`
}

// OpsAlert is one ops alert (derived by IDC; notification channels can be wired in later).
type OpsAlert struct {
	ServerID string `json:"server_id"`
	Level    string `json:"level"` // info / warn / critical
	Kind     string `json:"kind"`  // server_offline / license_expiring / license_expired / component_down / disk_low
	Message  string `json:"message"`
	At       string `json:"at"`
}

// LicenseBrief is the license summary shown on the ops dashboard.
type LicenseBrief struct {
	Status     string `json:"status"`
	Seats      int    `json:"seats"`
	ValidUntil string `json:"valid_until"`
	GraceDays  int    `json:"grace_days"`
}

// OpsServerStatus is one ops dashboard row: server info + health status + heartbeat + license summary.
type OpsServerStatus struct {
	ServerRecord
	HealthStatus string        `json:"health_status"` // online / offline / unknown / license_disabled / license_expired
	Health       *OpsHeartbeat `json:"health,omitempty"`
	License      *LicenseBrief `json:"license,omitempty"`
}

// OpsOverview is the summary of the ops status page.
type OpsOverview struct {
	Servers     []OpsServerStatus `json:"servers"`
	Alerts      []OpsAlert        `json:"alerts"`
	OnlineN     int               `json:"online_n"`
	TotalN      int               `json:"total_n"`
	GeneratedAt string            `json:"generated_at"`
}
