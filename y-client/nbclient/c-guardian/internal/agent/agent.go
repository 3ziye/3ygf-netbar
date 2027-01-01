// Package agent holds the daemon's core state: sessions, whitelist, commands, event queue, and upstream sync.
// Sessions and the event queue are persisted to disk; launching a game spawns a real process (whitelist check + process tracking).
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpclient"
	"c-guardian/internal/protocol"
)

const (
	StatusOffline = "offline"
	StatusActive  = "active"
	StatusLocked  = "locked"
	StatusEnded   = "ended"
)

type runningProc struct {
	gameID    string
	name      string
	pid       int
	startedAt time.Time
	cmd       *exec.Cmd
}

// Agent holds the client machine's local state and handles communication with the store portal.
type Agent struct {
	mu        sync.RWMutex
	portal    string
	machineID string
	dataDir   string
	gamesRoot string
	appsRoot  string
	client    *http.Client

	session   protocol.Session
	games     map[string]protocol.GameItem
	menu      map[string]protocol.MenuEntry
	bootCache   []byte
	bootLang    string
	bootMachine string
	lastBoot    time.Time
	updates   []protocol.UpdateTask
	commands  []protocol.Command
	acked     map[string]bool
	queue     []protocol.Event
	seq       int
	portalOK  bool

	running   map[string]*runningProc // gameID -> process
	startedAt time.Time
	lastAlert string // most recent billing alert (shown as a red banner in the UI)
	version   string // daemon version shown on /health
	machineSecret string // shared secret used to sign machine-scoped portal requests
}

// New creates the daemon state machine; a non-empty dataDir restores the persisted session and event queue.
// gamesRoot is the game install root, appsRoot the common-software install root.
func New(portal, machineID, dataDir, gamesRoot, appsRoot string) *Agent {
	a := &Agent{
		portal:    strings.TrimRight(portal, "/"),
		machineID: machineID,
		dataDir:   dataDir,
		gamesRoot: gamesRoot,
		appsRoot:  appsRoot,
		// Only connect to local portal-ui: disable the system proxy so HTTP_PROXY can't intercept 127.0.0.1.
		client:    httpclient.NoProxy(3 * time.Second),
		games:     map[string]protocol.GameItem{},
		menu:      map[string]protocol.MenuEntry{},
		acked:     map[string]bool{},
		session:   protocol.Session{MachineID: machineID, Status: StatusOffline},
		running:   map[string]*runningProc{},
		startedAt: time.Now(),
		version:   "1.1.0",
	}
	if dataDir != "" {
		a.loadState()
	}
	return a
}

// SetMachineSecret configures HMAC signing of machine-scoped portal requests.
func (a *Agent) SetMachineSecret(secret string) {
	a.machineSecret = secret
}

// signedGet sends a GET to portal-ui with machine-level HMAC headers.
func (a *Agent) signedGet(target, action string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if a.machineSecret != "" {
		ts := time.Now().Unix()
		req.Header.Set("X-NB-Machine-ID", a.machineID)
		req.Header.Set("X-NB-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-NB-Signature", authkit.MachineSign(a.machineSecret, action, a.machineID, ts))
	}
	return a.client.Do(req)
}

// statePath returns the persistence file path; an empty dataDir means no persistence.
func (a *Agent) statePath() string {
	if a.dataDir == "" {
		return ""
	}
	return filepath.Join(a.dataDir, "guardian-state.json")
}

// loadState restores the session and event queue at startup so state survives a daemon or Godot crash/restart.
func (a *Agent) loadState() {
	path := a.statePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var st protocol.PersistedState
	if err := json.Unmarshal(data, &st); err != nil {
		fmt.Printf("[c-guardian] 状态文件损坏，忽略: %v\n", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.session = st.Session
	if a.session.MachineID == "" {
		a.session.MachineID = a.machineID
	}
	a.queue = st.Queue
	a.seq = st.Seq
	a.acked = st.Acked
	if a.acked == nil {
		a.acked = map[string]bool{}
	}
	if a.session.Status == StatusActive {
		a.enqueueLocked("session_restored", map[string]any{
			"session_id": a.session.SessionID, "note": "守护服务重启后恢复会话",
		})
	}
	fmt.Printf("[c-guardian] 已恢复状态: 会话 %s 状态 %s，队列 %d 条\n",
		a.session.SessionID, a.session.Status, len(a.queue))
}

// persistLocked writes the session and queue to disk (caller must hold the write lock). It writes a temp file then renames atomically.
func (a *Agent) persistLocked() {
	path := a.statePath()
	if path == "" {
		return
	}
	st := protocol.PersistedState{
		Session: a.session,
		Queue:   append([]protocol.Event(nil), a.queue...),
		Seq:     a.seq,
		Acked:   a.acked,
		SavedAt: time.Now().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.MkdirAll(a.dataDir, 0o700); err != nil {
		return
	}
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// Bootstrap fetches the resource bundle from portal-ui and refreshes the game whitelist; reuses the cache for 30 seconds.
func (a *Agent) Bootstrap(lang string) ([]byte, error) {
	a.mu.RLock()
	if a.bootCache != nil && a.bootLang == lang && a.bootMachine == a.machineID && time.Since(a.lastBoot) < 30*time.Second {
		cached := append([]byte(nil), a.bootCache...)
		a.mu.RUnlock()
		return cached, nil
	}
	a.mu.RUnlock()

	// The group (and therefore the game list) is keyed by machine_id, so include it
	// in both the request and the cache identity.
	target := fmt.Sprintf("%s/api/bootstrap?lang=%s&machine_id=%s",
		a.portal, url.QueryEscape(lang), url.QueryEscape(a.machineID))
	resp, err := a.signedGet(target, "bootstrap")
	if err != nil {
		a.setPortalOK(false)
		return nil, fmt.Errorf("连接portal失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		a.setPortalOK(false)
		return nil, fmt.Errorf("portal返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取资源包失败: %w", err)
	}

	var boot struct {
		Games      []protocol.GameItem             `json:"games"`
		Menu       []protocol.MenuEntry            `json:"menu"`
		Categories map[string][]protocol.MenuEntry `json:"categories"`
		UpdateList []protocol.MenuEntry            `json:"update_list"`
	}
	_ = json.Unmarshal(body, &boot)

	games := make(map[string]protocol.GameItem, len(boot.Games))
	for _, g := range boot.Games {
		games[g.ID] = g
	}
	// Menu whitelist: game packages, software packages, and web entries are registered together.
	menu := make(map[string]protocol.MenuEntry, len(boot.Menu))
	for _, m := range boot.Menu {
		menu[m.ID] = m
	}
	// Launch args / details: if a menu entry lacks them (older server), fill from the games field.
	for id, g := range games {
		if m, ok := menu[id]; ok {
			if m.Code == "" {
				m.Code = g.Code
			}
			if m.Platform == "" {
				m.Platform = g.Platform
			}
			if m.LaunchArgs == "" {
				m.LaunchArgs = g.LaunchArgs
			}
			if m.Description == "" {
				m.Description = g.Description
			}
			if m.Icon == "" {
				m.Icon = g.Icon
			}
			if m.Developer == "" {
				m.Developer = g.Developer
			}
			if !m.Hot {
				m.Hot = g.Hot
			}
			menu[id] = m
		}
	}
	// Compatibility with older servers that only send games: add them to the menu whitelist.
	for id, g := range games {
		if _, ok := menu[id]; !ok {
			menu[id] = protocol.MenuEntry{
				ID: g.ID, Code: g.Code, Name: g.Name, Version: g.Version,
				LaunchType: "file", Hash: g.Hash, Size: g.Size, URL: g.URL,
				Source: "game",
			}
		}
	}
	updates := make([]protocol.UpdateTask, 0, len(boot.UpdateList))
	for i, g := range boot.UpdateList {
		status := "pending"
		if i%3 == 0 {
			status = "ready"
		}
		updates = append(updates, protocol.UpdateTask{
			ID: fmt.Sprintf("U-%03d", i+1), GameID: g.ID, Name: g.Name,
			Progress: map[string]int{"pending": 0, "ready": 100}[status], Status: status,
		})
	}

	a.mu.Lock()
	a.games = games
	a.menu = menu
	a.updates = updates
	a.bootCache = body
	a.bootLang = lang
	a.bootMachine = a.machineID
	a.lastBoot = time.Now()
	a.portalOK = true
	a.mu.Unlock()
	return body, nil
}

// Menu returns the menu whitelist (games + common software + web entries) for the UI to render.
func (a *Agent) Menu() []protocol.MenuEntry {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]protocol.MenuEntry, 0, len(a.menu))
	for _, m := range a.menu {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// File proxies resource file downloads from the portal.
func (a *Agent) File(id string) ([]byte, string, error) {
	target := fmt.Sprintf("%s/api/files/%s", a.portal, url.PathEscape(id))
	resp, err := a.signedGet(target, "file:"+id)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("portal返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	return body, resp.Header.Get("Content-Type"), err
}

// Login creates a local session and enqueues a checkin event.
func (a *Agent) Login(req protocol.LoginRequest) (protocol.Session, error) {
	machineID := req.MachineID
	if machineID == "" {
		machineID = a.machineID
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seq++
	a.session = protocol.Session{
		SessionID:        fmt.Sprintf("S-%s-%04d", time.Now().Format("20060102"), a.seq),
		MachineID:        machineID,
		Account:          req.Account,
		Status:           StatusActive,
		Balance:          28.5, // scaffold demo value; production gets this from cashierd.
		RemainingSeconds: 7200,
		LastSeen:         time.Now().Format(time.RFC3339),
	}
	a.enqueueLocked("checkin", map[string]any{
		"session_id": a.session.SessionID, "machine_id": machineID,
		"account": req.Account, "ticket": req.Ticket,
	})
	a.persistLocked()
	return a.session, nil
}

// Session returns a snapshot of the current session.
func (a *Agent) Session() protocol.Session {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.session
}

// Logout ends the session and enqueues a checkout event.
func (a *Agent) Logout() (protocol.Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status == StatusOffline || a.session.Status == StatusEnded {
		return a.session, fmt.Errorf("没有进行中的会话")
	}
	a.session.Status = StatusEnded
	a.enqueueLocked("checkout", map[string]any{
		"session_id": a.session.SessionID, "machine_id": a.session.MachineID,
	})
	a.persistLocked()
	// Checkout takes priority: report asynchronously right away instead of waiting for the next periodic flush (settles billing up to 5 seconds sooner).
	go a.FlushQueue()
	return a.session, nil
}

// Heartbeat updates the last-seen time and enqueues an event.
func (a *Agent) Heartbeat() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status != StatusActive && a.session.Status != StatusLocked {
		return fmt.Errorf("没有进行中的会话")
	}
	a.session.LastSeen = time.Now().Format(time.RFC3339)
	a.enqueueLocked("heartbeat", map[string]any{
		"session_id": a.session.SessionID, "machine_id": a.session.MachineID,
	})
	a.persistLocked()
	return nil
}

// SetLocked locks the machine immediately without waiting for the server (safety first).
func (a *Agent) SetLocked(reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status == StatusActive {
		a.session.Status = StatusLocked
		a.enqueueLocked("locked", map[string]any{"reason": reason, "session_id": a.session.SessionID})
		a.persistLocked()
	}
}

// gameExePath returns the local executable path of a whitelisted game: gamesRoot/<game_id>/game.exe.
func (a *Agent) gameExePath(gameID string) string {
	if a.gamesRoot == "" {
		return ""
	}
	return filepath.Join(a.gamesRoot, gameID, "game.exe")
}

// entryExePath returns the local executable path of a menu entry.
// Game packages: gamesRoot/<id>/game.exe; software packages: appsRoot/<id>/app.exe.
// Returns "" if neither root is configured (demo mode: validate only, don't spawn).
func (a *Agent) entryExePath(id, source string) string {
	switch source {
	case "app":
		if a.appsRoot == "" {
			return ""
		}
		return filepath.Join(a.appsRoot, id, "app.exe")
	default:
		return a.gameExePath(id)
	}
}

// LaunchMenu opens a menu entry: "file" starts a local program, "url" opens a web page in the default browser.
// Games and common software share this one entry point; the client just clicks by entry ID.
func (a *Agent) LaunchMenu(id string) (protocol.LaunchResult, error) {
	a.mu.RLock()
	entry, ok := a.menu[id]
	a.mu.RUnlock()
	if !ok {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeNotFound, "条目 %s 不在白名单中", id)
	}
	if entry.LaunchType == "url" {
		return a.openURL(entry)
	}
	return a.Launch(id)
}

// OpenURL opens an arbitrary web page from the layout config (recommended terms, ad links).
// Unlike menu entries, these URLs come from IDC-delivered layout config but reuse the same session and browser checks.
func (a *Agent) OpenURL(target string) (protocol.LaunchResult, error) {
	target = strings.TrimSpace(target)
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeBadURL, "网页地址必须以 http:// 或 https:// 开头")
	}
	entry := protocol.MenuEntry{ID: "layout_url", Name: target, LaunchType: "url", Target: target}
	return a.openURL(entry)
}

// openURL opens a web entry with the system's default browser.
func (a *Agent) openURL(entry protocol.MenuEntry) (protocol.LaunchResult, error) {
	target := strings.TrimSpace(entry.Target)
	if target == "" {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeBadURL, "网页条目 %s 缺少地址", entry.ID)
	}
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeBadURL, "网页地址必须以 http:// 或 https:// 开头")
	}
	a.mu.Lock()
	if a.session.Status != StatusActive && a.session.Status != StatusLocked {
		status := a.session.Status
		a.mu.Unlock()
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeSession, "当前会话状态为 %s，不能打开网页", status)
	}
	// Windows uses rundll32 to invoke the default browser; other platforms use xdg-open.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	} else {
		cmd = exec.Command("xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		a.mu.Unlock()
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeStartFailed, "打开网页失败: %v", err)
	}
	a.enqueueLocked("url_open", map[string]any{
		"entry_id": entry.ID, "name": entry.Name, "target": target,
	})
	a.persistLocked()
	a.mu.Unlock()
	return protocol.LaunchResult{
		OK: true, GameID: entry.ID, Name: entry.Name, ExePath: target,
		Message: "已用默认浏览器打开网页",
	}, nil
}

// Launch validates the session and whitelist, then spawns a real process; no multiple instances of the same program.
// Games live at gamesRoot/<game_id>/game.exe; software packages use the same rule with a different root (appsRoot/<entry_id>/app.exe).
func (a *Agent) Launch(gameID string) (protocol.LaunchResult, error) {
	a.mu.RLock()
	empty := len(a.games) == 0 && len(a.menu) == 0
	a.mu.RUnlock()
	if empty {
		// Whitelist not warmed up (daemon just started): fetch bootstrap once first.
		_, _ = a.Bootstrap("")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status != StatusActive {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeSession, "当前会话状态为 %s，不能启动程序", a.session.Status)
	}
	item, ok := a.games[gameID]
	name := item.Name
	source := "game"
	launchArgs := item.LaunchArgs
	if m, inMenu := a.menu[gameID]; inMenu {
		// Menu-entry launch args take priority (games and software are both registered in the menu).
		if m.LaunchArgs != "" {
			launchArgs = m.LaunchArgs
		}
	}
	if !ok {
		// If not in the games table, look in the menu table (software packages).
		entry, ok2 := a.menu[gameID]
		if !ok2 {
			return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeNotFound, "条目 %s 不在白名单中", gameID)
		}
		name = entry.Name
		source = entry.Source
	}
	if _, busy := a.running[gameID]; busy {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeRunning, "%s 正在运行，禁止多开", name)
	}

	exe := a.entryExePath(gameID, source)
	if exe == "" {
		// No install root configured (pure demo mode): validate only, don't spawn a process.
		return protocol.LaunchResult{
			OK: true, Planned: true, GameID: gameID, Name: name,
			Message: "已通过会话与白名单校验（未配置安装根目录，不拉起进程）",
		}, nil
	}
	if _, err := os.Stat(exe); err != nil {
		a.enqueueLocked("launch_failed", map[string]any{
			"game_id": gameID, "code": protocol.CodeFileMissing, "error": "程序文件不存在: " + exe,
		})
		a.persistLocked()
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeFileMissing, "程序文件不存在: %s", exe)
	}

	args := strings.Fields(launchArgs)
	// cmd.Dir 会先于相对 exe 生效，必须用绝对路径，否则 Windows 下会在子目录内二次拼接相对路径。
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeStartFailed, "解析程序路径失败: %v", err)
	}
	cmd := exec.Command(absExe, args...)
	cmd.Dir = filepath.Dir(absExe)
	if err := cmd.Start(); err != nil {
		a.enqueueLocked("launch_failed", map[string]any{
			"game_id": gameID, "code": protocol.CodeStartFailed, "error": err.Error(),
		})
		a.persistLocked()
		return protocol.LaunchResult{OK: false}, protocol.NewLaunchError(protocol.CodeStartFailed, "拉起进程失败: %v", err)
	}

	proc := &runningProc{
		gameID: gameID, name: name, pid: cmd.Process.Pid, startedAt: time.Now(), cmd: cmd,
	}
	a.running[gameID] = proc
	a.enqueueLocked("game_launch", map[string]any{
		"game_id": gameID, "pid": proc.pid, "exe": exe,
	})
	a.persistLocked()

	// Wait for process exit in the background and report the exit code; copy needed fields before using them outside the Agent method.
	go a.waitProcess(gameID, proc)

	return protocol.LaunchResult{
		OK: true, GameID: gameID, Name: item.Name, PID: proc.pid, ExePath: exe,
		Message: "进程已启动",
	}, nil
}

// waitProcess waits for a game process to exit and enqueues an exit event (with exit code).
func (a *Agent) waitProcess(gameID string, proc *runningProc) {
	err := proc.cmd.Wait()
	exitCode := 0
	if err != nil {
		exitCode = 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	}
	a.mu.Lock()
	delete(a.running, gameID)
	a.enqueueLocked("game_exit", map[string]any{
		"game_id": gameID, "pid": proc.pid, "exit_code": exitCode,
		"duration_seconds": int(time.Since(proc.startedAt).Seconds()),
	})
	a.persistLocked()
	a.mu.Unlock()
}

// Processes returns a snapshot of running game processes.
func (a *Agent) Processes() []protocol.ProcessInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]protocol.ProcessInfo, 0, len(a.running))
	for _, p := range a.running {
		out = append(out, protocol.ProcessInfo{
			GameID: p.gameID, Name: p.name, PID: p.pid,
			StartedAt: p.startedAt.Format(time.RFC3339),
		})
	}
	return out
}

// Updates returns a snapshot of update tasks.
func (a *Agent) Updates() []protocol.UpdateTask {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]protocol.UpdateTask, len(a.updates))
	copy(out, a.updates)
	return out
}

// Commands returns remote commands that haven't been acknowledged yet.
func (a *Agent) Commands() []protocol.Command {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]protocol.Command, 0, len(a.commands))
	for _, c := range a.commands {
		if !a.acked[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

// Ack acknowledges a command and immediately performs the lock / unlock / logout action.
// The result is reported back to portal-ui via a command_result event (which forwards it to the clientmgr service).
func (a *Agent) Ack(id string) error {
	a.mu.Lock()
	if a.acked[id] {
		a.mu.Unlock()
		return fmt.Errorf("指令 %s 已回执", id)
	}
	found := false
	action := ""
	result := ""
	success := true
	for _, c := range a.commands {
		if c.ID != id {
			continue
		}
		found = true
		action = c.Action
		reason := fmt.Sprint(c.Payload["reason"])
		switch c.Action {
		case "lock":
			if a.session.Status == StatusActive {
				a.session.Status = StatusLocked
				a.enqueueLocked("locked", map[string]any{"reason": reason})
				result = "已锁机"
			} else {
				result = "当前状态无需锁机"
			}
		case "unlock":
			if a.session.Status == StatusLocked {
				a.session.Status = StatusActive
				result = "已解锁"
			} else {
				result = "当前状态无需解锁"
			}
		case "logout":
			if a.session.Status == StatusActive || a.session.Status == StatusLocked {
				a.session.Status = StatusEnded
				a.enqueueLocked("checkout", map[string]any{"session_id": a.session.SessionID})
				result = "已下机"
			} else {
				result = "当前无进行中会话"
			}
		case "broadcast":
			message := fmt.Sprint(c.Payload["message"])
			result = "已收到广播: " + message
		case "reboot", "shutdown":
			// 60 秒延迟执行，给收银台/店长留取消窗口（Windows: shutdown /a）。
			flag := "/r"
			label := "重启"
			if c.Action == "shutdown" {
				flag = "/s"
				label = "关机"
			}
			if err := exec.Command("shutdown", flag, "/t", "60").Start(); err != nil {
				success = false
				result = label + "指令执行失败: " + err.Error()
			} else {
				result = "将在 60 秒后" + label + "（可用 shutdown /a 取消）"
			}
		case "billing_alert":
			message := fmt.Sprint(c.Payload["message"])
			result = message
			a.lastAlert = message
			a.enqueueLocked("billing_alert", map[string]any{"message": message})
		default:
			result = "已回执（未识别动作 " + action + "）"
		}
		break
	}
	if !found {
		a.mu.Unlock()
		return fmt.Errorf("指令 %s 不存在", id)
	}
	a.acked[id] = true
	a.enqueueLocked("command_ack", map[string]any{"command_id": id})
	a.enqueueLocked("command_result", map[string]any{
		"command_id": id, "action": action, "result": result, "success": success,
	})
	a.persistLocked()
	a.mu.Unlock()
	// Report the result immediately instead of waiting for the next periodic flush; also tell the server the command was acknowledged.
	go a.FlushQueue()
	go func() {
		if err := a.AckRemote(id); err != nil {
			fmt.Printf("[c-guardian] 指令 %s 回执服务端失败: %v\n", id, err)
		}
		if err := a.ReportCommandResult(id, result, success); err != nil {
			fmt.Printf("[c-guardian] 指令 %s 结果回报失败: %v\n", id, err)
		}
	}()
	return nil
}

// Call enqueues a "call staff" request.
func (a *Agent) Call(message string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status != StatusActive {
		return fmt.Errorf("没有进行中的会话")
	}
	a.enqueueLocked("call", map[string]any{"message": message, "machine_id": a.session.MachineID})
	a.persistLocked()
	return nil
}

// Order enqueues a product order.
func (a *Agent) Order(productID string, quantity int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session.Status != StatusActive {
		return fmt.Errorf("没有进行中的会话")
	}
	a.enqueueLocked("order", map[string]any{"product_id": productID, "quantity": quantity})
	a.persistLocked()
	return nil
}

// Queue returns a snapshot of pending events.
func (a *Agent) Queue() []protocol.Event {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]protocol.Event, len(a.queue))
	copy(out, a.queue)
	return out
}

// Alert returns the most recent billing alert (shown as a red banner in the UI), or "" if none.
func (a *Agent) Alert() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lastAlert
}

// FlushQueue reports events to portal-ui, then clears delivered entries and persists on success.
func (a *Agent) FlushQueue() error {
	a.mu.RLock()
	if len(a.queue) == 0 {
		a.mu.RUnlock()
		return nil
	}
	pending := append([]protocol.Event(nil), a.queue...)
	a.mu.RUnlock()

	body, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, a.portal+"/api/agent/events", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		a.setPortalOK(false)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		a.setPortalOK(false)
		return fmt.Errorf("上报事件返回 HTTP %d", resp.StatusCode)
	}
	a.setPortalOK(true)

	reported := make(map[string]bool, len(pending))
	for _, e := range pending {
		reported[e.ID] = true
	}
	a.mu.Lock()
	kept := a.queue[:0]
	for _, e := range a.queue {
		if !reported[e.ID] {
			kept = append(kept, e)
		}
	}
	a.queue = kept
	a.persistLocked()
	a.mu.Unlock()
	return nil
}

// PollCommands fetches remote commands from portald.
func (a *Agent) PollCommands() error {
	target := fmt.Sprintf("%s/api/agent/commands?machine_id=%s", a.portal, url.QueryEscape(a.machineID))
	resp, err := a.client.Get(target)
	if err != nil {
		a.setPortalOK(false)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		a.setPortalOK(false)
		return fmt.Errorf("拉取指令返回 HTTP %d", resp.StatusCode)
	}
	var result struct {
		Commands []protocol.Command `json:"commands"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	a.mu.Lock()
	for _, c := range result.Commands {
		exists := false
		for _, old := range a.commands {
			if old.ID == c.ID {
				exists = true
				break
			}
		}
		if !exists {
			a.commands = append(a.commands, c)
		}
	}
	a.portalOK = true
	a.mu.Unlock()
	return nil
}

// AckRemote tells portal-ui a command was acknowledged (so the server marks it as acked).
func (a *Agent) AckRemote(id string) error {
	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/agent/commands/%s/ack", a.portal, url.PathEscape(id)),
		bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("回执指令返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// ReportCommandResult reports a command's execution result to portald.
func (a *Agent) ReportCommandResult(id, result string, success bool) error {
	body, err := json.Marshal(map[string]any{"result": result, "success": success})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/agent/commands/%s/result", a.portal, url.PathEscape(id)),
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("回报指令结果返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// RefreshBilling refreshes the machine's live balance and remaining time via portal-ui's cashier proxy (cashierd).
// If billing is unavailable or there's no active session, it keeps the local values (safety first, never blocks locking).
func (a *Agent) RefreshBilling() {
	a.mu.RLock()
	machineID := a.session.MachineID
	status := a.session.Status
	a.mu.RUnlock()
	if machineID == "" || (status != StatusActive && status != StatusLocked) {
		return
	}
	resp, err := a.client.Get(a.portal + "/api/billing/session?machine_id=" + url.QueryEscape(machineID))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var out struct {
		InitialBalance   float64 `json:"initial_balance"`
		Charged          float64 `json:"charged"`
		RemainingSeconds int     `json:"remaining_seconds"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return
	}
	a.mu.Lock()
	if a.session.Status == StatusActive || a.session.Status == StatusLocked {
		balance := out.InitialBalance - out.Charged
		if balance < 0 {
			balance = 0
		}
		a.session.Balance = float64(int(balance*100+0.5)) / 100
		a.session.RemainingSeconds = int64(out.RemainingSeconds)
		a.session.LastSeen = time.Now().Format(time.RFC3339)
	}
	a.mu.Unlock()
}

// ReportMachine reports this machine's running presence and client version to portal-ui (best effort, not queued).
func (a *Agent) ReportMachine() error {
	a.mu.RLock()
	version := a.version
	a.mu.RUnlock()
	body, _ := json.Marshal(map[string]any{"machine_id": a.machineID, "version": version})
	req, err := http.NewRequest(http.MethodPost, a.portal+"/api/agent/machine", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("上报机器信息返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// ListenEvents subscribes to portal-ui's SSE stream and pulls commands immediately when a
// command event arrives, instead of waiting for the next poll tick. It reconnects with
// capped backoff until ctx is cancelled; the 5s polling loop in Run remains the fallback.
func (a *Agent) ListenEvents(ctx context.Context) {
	stream := httpclient.NoProxy(0)
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		connected, _ := a.consumeEventStream(ctx, stream)
		if connected {
			backoff = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (a *Agent) consumeEventStream(ctx context.Context, client *http.Client) (bool, error) {
	target := fmt.Sprintf("%s/api/events/stream?machine_id=%s", a.portal, url.QueryEscape(a.machineID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "text/event-stream")
	if a.machineSecret != "" {
		ts := time.Now().Unix()
		req.Header.Set("X-NB-Machine-ID", a.machineID)
		req.Header.Set("X-NB-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-NB-Signature", authkit.MachineSign(a.machineSecret, "events", a.machineID, ts))
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return false, fmt.Errorf("事件流返回 HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	event := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			if event == "command" {
				_ = a.PollCommands()
			}
			event = ""
		}
	}
	return true, sc.Err()
}

// Run is the background loop: warm up the whitelist at startup, then every 5 seconds poll commands, flush events, and refresh billing.
// The machine presence + version report goes out at startup and every 30 seconds (6 ticks).
func (a *Agent) Run(ctx context.Context) {
	_, _ = a.Bootstrap("")
	_ = a.ReportMachine()
	go a.ListenEvents(ctx)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	ticks := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ticks++
			_ = a.PollCommands()
			_ = a.FlushQueue()
			a.RefreshBilling()
			if ticks%6 == 0 {
				_ = a.ReportMachine()
			}
		}
	}
}

// SetVersion overrides the daemon version reported on /health.
func (a *Agent) SetVersion(v string) {
	if v == "" {
		return
	}
	a.mu.Lock()
	a.version = v
	a.mu.Unlock()
}

// Health returns the daemon's health status.
func (a *Agent) Health() protocol.Health {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return protocol.Health{
		OK: true, Version: a.version, Status: a.session.Status,
		MachineID: a.machineID, PortalConnected: a.portalOK, QueuedEvents: len(a.queue),
		RunningProcesses: len(a.running), UptimeSeconds: int64(time.Since(a.startedAt).Seconds()),
	}
}

func (a *Agent) setPortalOK(ok bool) {
	a.mu.Lock()
	a.portalOK = ok
	a.mu.Unlock()
}

func (a *Agent) enqueueLocked(eventType string, payload map[string]any) {
	a.seq++
	a.queue = append(a.queue, protocol.Event{
		ID: fmt.Sprintf("E-%06d", a.seq), Type: eventType,
		Payload: payload, CreatedAt: time.Now().Format(time.RFC3339),
	})
}
