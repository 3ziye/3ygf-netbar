// Package layer implements server-side layer3: download game packages from IDC (full zip + launch config),
// HTTP Range chunking with resume, P2P transfer between servers, and periodic progress reporting.
package layer

// GamePackage is a game resource package delivered by IDC. zip is the full package; the launch config is generated from IDC metadata.
type GamePackage struct {
	ID          string       `json:"id"`             // resource ID
	Code        string       `json:"code,omitempty"` // resource code, e.g. GAME-8F3K2Q7M
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Hash        string       `json:"hash"` // SHA-256 of the full zip
	Size        int64        `json:"size"`
	Category    string       `json:"category,omitempty"`
	Platform    string       `json:"platform,omitempty"` // windows/linux/mac
	Description string       `json:"description,omitempty"`
	Developer   string       `json:"developer,omitempty"`
	Icon        string       `json:"icon,omitempty"`
	Hot         bool         `json:"hot,omitempty"`
	LaunchArgs  string       `json:"launch_args,omitempty"`
	Launch      LaunchConfig `json:"launch"` // launch config (written to launch.json)
}

// LaunchConfig is the launch config for an extracted game.
type LaunchConfig struct {
	Exe     string `json:"exe"`      // relative path inside the zip, e.g. "Game/Bin/game.exe"
	Args    string `json:"args"`     // launch arguments
	WorkDir string `json:"work_dir"` // working directory; empty means the exe's directory
}

// PackageConfig is the game package manifest delivered by IDC.
type PackageConfig struct {
	GeneratedAt string        `json:"generated_at"`
	ChunkSize   int64         `json:"chunk_size"` // suggested chunk size (bytes)
	Packages    []GamePackage `json:"packages"`
}

// PeerInfo is a P2P node's self-description (GET /api/ping).
type PeerInfo struct {
	NodeID   string   `json:"node_id"`
	Addr     string   `json:"addr"`
	Packages []string `json:"packages"` // fully owned packages: id@hash
	UpTimeS  int64    `json:"uptime_s"`
}

// RelayNode is a store node registered on the IDC P2P relay directory.
type RelayNode struct {
	ServerID  string   `json:"server_id"`
	Addr      string   `json:"addr"`
	Packages  []string `json:"packages"`
	UpdatedAt string   `json:"updated_at"`
}

// Progress is one game resource's update progress, stored locally and reported to IDC.
type Progress struct {
	ServerID   string  `json:"server_id"`
	GameID     string  `json:"game_id"`
	GameCode   string  `json:"game_code,omitempty"`
	GameName   string  `json:"game_name"`
	Platform   string  `json:"platform,omitempty"` // windows/linux/mac
	Version    string  `json:"version"`
	Hash       string  `json:"hash"`
	Status     string  `json:"status"` // pending/syncing/done/failed
	BytesDone  int64   `json:"bytes_done"`
	BytesTotal int64   `json:"bytes_total"`
	Percent    float64 `json:"percent"`
	Source     string  `json:"source"` // idc/peer/relay
	ChunkDone  int     `json:"chunk_done"`
	ChunkTotal int     `json:"chunk_total"`
	Error      string  `json:"error,omitempty"`
	UpdatedAt  string  `json:"updated_at"`
	InstallDir string  `json:"install_dir,omitempty"`
}

// ReportBatch is one batch of progress reported to IDC.
type ReportBatch struct {
	ServerID  string     `json:"server_id"`
	Version   string     `json:"version"`
	Reports   []Progress `json:"reports"`
	UpdatedAt string     `json:"updated_at"`
}

// Status is this node's running status (/health).
type Status struct {
	OK             bool           `json:"ok"`
	Module         string         `json:"module"`
	ServerID       string         `json:"server_id"`
	Version        string         `json:"version"`
	NodeID         string         `json:"node_id"`
	PeerAddr       string         `json:"peer_addr"`
	Peers          []string       `json:"peers"`
	IDCURL         string         `json:"idc_url"`
	RelayServer    string         `json:"relay_server"`
	RelayPeers     int            `json:"relay_peers"`
	RelayAnnounced []string       `json:"relay_announced,omitempty"`
	ChunkSize      int64          `json:"chunk_size"`
	LastPoll       string         `json:"last_poll,omitempty"`
	LastReport     string         `json:"last_report,omitempty"`
	LastError      string         `json:"last_error,omitempty"`
	DownloadsFrom  map[string]int `json:"downloads_from"` // idc/peer/relay -> chunk count
	Progress       []Progress     `json:"progress"`
}
