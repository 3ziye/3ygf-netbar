// Package protocol defines the request and response structs of the client-machine local API.
// Fields map one-to-one to protocol.md and serve as the protobuf contract source for a future gRPC upgrade.
package protocol

import (
	"errors"
	"fmt"
)

// Session is the current session state.
type Session struct {
	SessionID        string  `json:"session_id"`
	MachineID        string  `json:"machine_id"`
	Account          string  `json:"account"`
	Status           string  `json:"status"`
	Balance          float64 `json:"balance"`
	RemainingSeconds int64   `json:"remaining_seconds"`
	LastSeen         string  `json:"last_seen"`
}

// GameItem is a game whitelist entry (matches the games field of portal-ui bootstrap).
type GameItem struct {
	ID          string `json:"id"`
	Code        string `json:"code,omitempty"`
	Name        string `json:"name"`
	Platform    string `json:"platform,omitempty"`
	Version     string `json:"version"`
	Hash        string `json:"hash"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
	LaunchArgs  string `json:"launch_args,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Developer   string `json:"developer,omitempty"`
	Hot         bool   `json:"hot,omitempty"`
}

// MenuEntry is a menu item; games and common software share this struct.
// LaunchType "file" starts a local program; "url" opens a web page in the default browser.
type MenuEntry struct {
	ID         string `json:"id"`
	Code       string `json:"code,omitempty"`
	Name       string `json:"name"`
	Version    string `json:"version,omitempty"`
	Category   string `json:"category,omitempty"`
	Platform   string `json:"platform,omitempty"`
	LaunchType string `json:"launch_type"`
	Target     string `json:"target,omitempty"`
	Hash       string `json:"hash,omitempty"`
	Size       int64  `json:"size,omitempty"`
	URL        string `json:"url,omitempty"`
	Source     string `json:"source,omitempty"`
	// LaunchArgs are local program arguments, split on spaces when spawning.
	LaunchArgs  string `json:"launch_args,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Developer   string `json:"developer,omitempty"`
	Hot         bool   `json:"hot,omitempty"`
	// HotScore is the popularity score used for ranking.
	HotScore int `json:"hot_score,omitempty"`
	// Sales is the play/sales count, the secondary ranking key.
	Sales int `json:"sales,omitempty"`
	// Requirements is the system-requirements text on the game detail page.
	Requirements string `json:"requirements,omitempty"`
	// Screenshots is the list of screenshot URLs on the game detail page.
	Screenshots []string `json:"screenshots,omitempty"`
	// Tags are display tags shown as chips on the detail page.
	Tags []string `json:"tags,omitempty"`
	// GameURL is the actual playable URL shown on the detail page.
	GameURL string `json:"game_url,omitempty"`
}

// UpdateTask is a client-visible download task.
type UpdateTask struct {
	ID       string `json:"id"`
	GameID   string `json:"game_id"`
	Name     string `json:"name"`
	Progress int    `json:"progress"`
	Status   string `json:"status"`
}

// Command is a remote command issued by the server.
type Command struct {
	ID        string         `json:"id"`
	Action    string         `json:"action"`
	Payload   map[string]any `json:"payload"`
	CreatedAt string         `json:"created_at"`
}

// Event is a local event pending upload to the server.
type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload"`
	CreatedAt string         `json:"created_at"`
}

// LoginRequest holds session login parameters.
type LoginRequest struct {
	MachineID string `json:"machine_id"`
	Account   string `json:"account"`
	Ticket    string `json:"ticket"`
}

// LaunchRequest holds game launch parameters.
type LaunchRequest struct {
	GameID string `json:"game_id"`
}

// LaunchResult is the launch outcome: PID is set when a real process was spawned; otherwise planned=true.
type LaunchResult struct {
	OK      bool   `json:"ok"`
	Planned bool   `json:"planned"`
	GameID  string `json:"game_id"`
	Name    string `json:"name"`
	PID     int    `json:"pid,omitempty"`
	ExePath string `json:"exe_path,omitempty"`
	Message string `json:"message"`
}

// ProcessInfo is a snapshot of a running game process on this machine.
type ProcessInfo struct {
	GameID    string `json:"game_id"`
	Name      string `json:"name"`
	PID       int    `json:"pid"`
	StartedAt string `json:"started_at"`
}

// Health is the health-check response.
type Health struct {
	OK               bool   `json:"ok"`
	Version          string `json:"version"`
	Status           string `json:"status"`
	MachineID        string `json:"machine_id"`
	PortalConnected  bool   `json:"portal_connected"`
	QueuedEvents     int    `json:"queued_events"`
	RunningProcesses int    `json:"running_processes"`
	UptimeSeconds    int64  `json:"uptime_seconds"`
}

// APIError is the standard error response.
type APIError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// Launch error codes: stable identifiers for the client UI to display and decide retries.
const (
	CodeBadRequest  = "E_BAD_REQUEST"
	CodeSession     = "E_SESSION"
	CodeNotFound    = "E_NOT_FOUND"
	CodeRunning     = "E_RUNNING"
	CodeFileMissing = "E_FILE_MISSING"
	CodeStartFailed = "E_START_FAILED"
	CodeBadURL      = "E_BAD_URL"
	CodeInternal    = "E_INTERNAL"
)

// LaunchError attaches a stable error code to a launch failure.
type LaunchError struct {
	Code    string
	Message string
}

func (e *LaunchError) Error() string { return e.Message }

func NewLaunchError(code, format string, args ...any) error {
	return &LaunchError{Code: code, Message: fmt.Sprintf(format, args...)}
}

func ErrorCode(err error) string {
	var le *LaunchError
	if errors.As(err, &le) && le.Code != "" {
		return le.Code
	}
	return CodeInternal
}

// PersistedState is the daemon state written to disk (session + event queue + sequence + acknowledged commands).
type PersistedState struct {
	Session Session         `json:"session"`
	Queue   []Event         `json:"queue"`
	Seq     int             `json:"seq"`
	Acked   map[string]bool `json:"acked"`
	SavedAt string          `json:"saved_at"`
}
