// Package downloader implements the client-machine c-patcher: it periodically fetches patch config,
// downloads zip patches on demand, verifies hashes, extracts and applies them, and shares patches
// P2P with peers on the same subnet to reduce IDC requests.
package downloader

// PatchRecord is one patch record (fields aligned with IDC protocol.PatchRecord).
type PatchRecord struct {
	ID          string `json:"id"`
	Code        string `json:"code,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	ZipID       string `json:"zip_id"`
	Hash        string `json:"hash"`
	Size        int64  `json:"size"`
	EffectiveAt string `json:"effective_at"`
	Mode        string `json:"mode"`
	Enabled     bool   `json:"enabled"`
	AppliedAt   string `json:"applied_at,omitempty"`
}

// PatchConfig is the patch config manifest (portal-ui proxies IDC /api/patches/config).
type PatchConfig struct {
	GeneratedAt string        `json:"generated_at"`
	PollSeconds int           `json:"poll_seconds"`
	Patches     []PatchRecord `json:"patches"`
}

// PeerInfo is a P2P node's self-description (GET /api/ping).
type PeerInfo struct {
	NodeID  string   `json:"node_id"`
	Addr    string   `json:"addr"`
	Patches []string `json:"patches"` // patch IDs+hashes cached by this node (id@hash)
	UpTimeS int64    `json:"uptime_s"`
}

// AppliedPatch is the on-disk record of an applied patch.
type AppliedPatch struct {
	ID        string `json:"id"`
	Code      string `json:"code,omitempty"`
	Hash      string `json:"hash"`
	ZipID     string `json:"zip_id"`
	AppliedAt string `json:"applied_at"`
	ExtractTo string `json:"extract_to"`
}

// Status is the downloader's runtime state (for /health and admin inspection).
type Status struct {
	OK            bool           `json:"ok"`
	NodeID        string         `json:"node_id"`
	Version       string         `json:"version,omitempty"`
	PeerAddr      string         `json:"peer_addr"`
	Applied       []AppliedPatch `json:"applied"`
	LastPoll      string         `json:"last_poll,omitempty"`
	LastError     string         `json:"last_error,omitempty"`
	Peers         []string       `json:"peers"`
	DownloadsFrom map[string]int `json:"downloads_from"` // source (portal/peer) -> count
}
