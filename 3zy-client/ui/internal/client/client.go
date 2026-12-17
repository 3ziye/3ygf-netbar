package client

// Connects only to the local Go daemon (guardiand :19100), never directly to portald or IDC.
// A background goroutine handles bootstrap fetch, login, heartbeat, command polling/ack, update
// progress polling, and reconnection (retry every 5s, refetch bootstrap on recovery); the UI
// receives pushes through an event channel.
//
// Fault tolerance: the token file is created by guardiand at startup and may appear after the UI.
// A missing token is therefore not fatal — the UI starts normally, reports "daemon not ready", and
// keeps retrying to read the token and connect; once guardiand is up, the UI connects automatically.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "http://127.0.0.1:19100"
	requestTimeout = 2 * time.Second
	pollInterval   = 5 * time.Second

	DefaultMachineID = "A01"
	DefaultAccount   = "guest"
)

// Event is a message consumed by the UI. Kind values:
// boot (bootstrap ready / reconnected, rebuild the UI), session (session refreshed),
// command (remote command received), launch (game launch result), action (call/order result),
// error (connection or request error).
type Event struct {
	Kind    string
	Message string
	Name    string
	GameID  string
	PID     int
	OK      bool
}

type Client struct {
	baseURL   string
	tokenFile string
	lang      string
	http      *http.Client

	mu        sync.RWMutex
	token     string
	tokenErr  error
	lastErr   string
	connected bool
	loggedIn  bool
	boot      map[string]any
	session   map[string]any
	updates   []map[string]any
	menu      []map[string]any
	lastCmd   string
	alert     string
}

func DefaultTokenPath() string {
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		return filepath.Join(appdata, "netbar", "guardian.token")
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "netbar", "guardian.token")
	}
	return ""
}

// New creates the client. A missing token file is not an error: the daemon may not have started yet,
// so the UI should come up and wait rather than exit.
func New(baseURL, tokenFile string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if tokenFile == "" {
		tokenFile = DefaultTokenPath()
	}
	c := &Client{
		baseURL:   baseURL,
		tokenFile: tokenFile,
		lang:      "zh-CN",
		// Only connect to the local daemon: disable the system proxy so HTTP_PROXY can't proxy 127.0.0.1 requests.
		http: &http.Client{Timeout: requestTimeout, Transport: &http.Transport{Proxy: nil}},
	}
	c.reloadToken()
	return c
}

// reloadToken re-reads the token file. guardiand writes it on start/restart, and the UI calls this
// repeatedly in its background loop so it connects automatically when the daemon starts late.
func (c *Client) reloadToken() {
	data, err := os.ReadFile(c.tokenFile)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.token = ""
		c.tokenErr = fmt.Errorf("读取守护服务 token 失败(%s): %w", c.tokenFile, err)
		return
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		c.token = ""
		c.tokenErr = errors.New("token 文件为空，请确认 guardiand 已启动")
		return
	}
	c.token = token
	c.tokenErr = nil
}

// ensureToken guarantees a usable token before a request; if missing, it rereads the token file once.
func (c *Client) ensureToken() error {
	c.mu.RLock()
	tok, tokErr := c.token, c.tokenErr
	c.mu.RUnlock()
	if tok != "" {
		return nil
	}
	if tokErr == nil {
		tokErr = errors.New("守护服务 token 不可用")
	}
	c.reloadToken()
	c.mu.RLock()
	tok, tokErr2 := c.token, c.tokenErr
	c.mu.RUnlock()
	if tok != "" {
		return nil
	}
	if tokErr2 != nil {
		return tokErr2
	}
	return tokErr
}

// tokenValue returns a snapshot of the current token.
func (c *Client) tokenValue() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// TokenError returns the most recent token read error (nil if none).
func (c *Client) TokenError() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.tokenErr
}

// Diagnostic returns a human-readable description of the connection state for the UI status bar; "" when healthy.
func (c *Client) Diagnostic() string {
	c.mu.RLock()
	tok, tokErr, lastErr, connected := c.token, c.tokenErr, c.lastErr, c.connected
	c.mu.RUnlock()
	if tok == "" {
		if tokErr != nil {
			return "守护服务未就绪（" + tokErr.Error() + "），请先启动 guardiand"
		}
		return "守护服务未就绪，请先启动 guardiand"
	}
	if !connected {
		if lastErr != "" {
			return lastErr
		}
		return "守护服务连接中断，正在自动重连..."
	}
	return ""
}

// setLastErr records the most recent connection error for the UI to display.
func (c *Client) setLastErr(msg string) {
	c.mu.Lock()
	c.lastErr = msg
	c.mu.Unlock()
}

// SetLang sets the language to use for the next bootstrap fetch.
func (c *Client) SetLang(lang string) {
	if lang == "" {
		return
	}
	c.mu.Lock()
	c.lang = lang
	c.mu.Unlock()
}

func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected
}

// Boot returns a snapshot of bootstrap data (contract: read-only once published, no deep copy).
func (c *Client) Boot() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.boot
}

// Session returns a snapshot of the session (balance / remaining seconds / status).
func (c *Client) Session() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.session
}

// Updates returns a snapshot of the update task list.
func (c *Client) Updates() []map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.updates
}

// Menu returns a snapshot of menu entries (games + common software + web entries).
func (c *Client) Menu() []map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.menu
}

// Alert returns the most recent billing alert (low balance / low time), or "" if none.
func (c *Client) Alert() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.alert
}

func (c *Client) request(method, path string, body any) (map[string]any, error) {
	if err := c.ensureToken(); err != nil {
		return nil, err
	}
	out, err := c.doRequest(method, path, body)
	if err == nil {
		return out, nil
	}
	// If the token was rotated by the daemon (guardiand restart), reread once and retry.
	var authErr *authError
	if errors.As(err, &authErr) {
		c.reloadToken()
		if c.tokenValue() != "" {
			return c.doRequest(method, path, body)
		}
	}
	return out, err
}

// authError represents a 401 response from the server (token invalid).
type authError struct{ status int }

func (e *authError) Error() string {
	return fmt.Sprintf("HTTP %d: token 无效", e.status)
}

func (c *Client) doRequest(method, path string, body any) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-NetBar-Token", c.tokenValue())
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return out, &authError{status: resp.StatusCode}
	}
	if resp.StatusCode != http.StatusOK {
		msg := "unknown"
		if out != nil {
			if e, ok := out["error"].(string); ok && e != "" {
				msg = e
			}
		}
		return out, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	return out, nil
}

func (c *Client) get(path string) (map[string]any, error) { return c.request("GET", path, nil) }
func (c *Client) post(path string, body any) (map[string]any, error) {
	return c.request("POST", path, body)
}

func (c *Client) setConnected(v bool) {
	c.mu.Lock()
	c.connected = v
	if !v {
		c.loggedIn = false
	}
	c.mu.Unlock()
}

// Run is the background main loop; it returns only when the process exits.
func (c *Client) Run(events chan<- Event) {
	for {
		boot, err := c.fetchBoot()
		if err != nil {
			c.setConnected(false)
			msg := c.describeError(err)
			c.setLastErr(msg)
			events <- Event{Kind: "error", Message: msg}
			time.Sleep(pollInterval)
			continue
		}
		wasConnected := c.IsConnected()
		c.mu.Lock()
		c.boot = boot
		c.lastErr = ""
		c.mu.Unlock()
		c.setConnected(true)
		if !wasConnected {
			events <- Event{Kind: "boot"}
		}
		if !c.isloggedIn() {
			if err := c.login(events); err == nil {
				c.mu.Lock()
				c.loggedIn = true
				c.mu.Unlock()
			}
		}
		if _, err := c.post("/api/heartbeat", map[string]any{}); err != nil {
			c.setConnected(false)
			time.Sleep(pollInterval)
			continue
		}
		c.pollCommands(events)
		c.pollUpdates()
		c.pollMenu()
		c.pollAlert(events)
		time.Sleep(pollInterval)
	}
}

// describeError translates low-level errors into UI-readable messages, distinguishing three cases:
// daemon not running, daemon up but the store portal disconnected, and other errors.
func (c *Client) describeError(err error) string {
	if err == nil {
		return ""
	}
	if tokErr := c.TokenError(); tokErr != nil {
		return "守护服务未就绪（" + tokErr.Error() + "），请先启动 guardiand"
	}
	if !c.guardianAlive() {
		return "守护服务未响应，请确认 guardiand 正在运行"
	}
	return "守护服务在线，但门店portal(portald)未连接：" + err.Error()
}

// guardianAlive probes the daemon's health endpoint (no token) to tell which side is down.
func (c *Client) guardianAlive() bool {
	resp, err := c.http.Get(c.baseURL + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == http.StatusOK
}

func (c *Client) isloggedIn() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.loggedIn
}

func (c *Client) fetchBoot() (map[string]any, error) {
	c.mu.RLock()
	lang := c.lang
	c.mu.RUnlock()
	path := "/api/bootstrap"
	if lang != "" {
		path += "?lang=" + lang
	}
	return c.get(path)
}

func (c *Client) login(events chan<- Event) error {
	body := map[string]any{"machine_id": DefaultMachineID, "account": DefaultAccount}
	if _, err := c.post("/api/session/login", body); err != nil {
		events <- Event{Kind: "error", Message: "登录失败: " + err.Error()}
		return err
	}
	if sess, err := c.get("/api/session"); err == nil {
		c.mu.Lock()
		c.session = sess
		c.mu.Unlock()
		events <- Event{Kind: "session"}
	}
	return nil
}

func (c *Client) pollCommands(events chan<- Event) {
	data, err := c.get("/api/commands")
	if err != nil {
		return
	}
	cmds, _ := data["commands"].([]any)
	if len(cmds) == 0 {
		return
	}
	// Process every command: the server may send several at once (e.g. billing alert + remote command);
	// handling only the first would leave later commands stuck in "sent" forever.
	for _, item := range cmds {
		cmd, _ := item.(map[string]any)
		if cmd == nil {
			continue
		}
		id, _ := cmd["id"].(string)
		if id == "" {
			continue
		}
		c.mu.RLock()
		seen := c.lastCmd
		c.mu.RUnlock()
		if id == seen {
			continue
		}
		message := "收到远程指令"
		if payload, ok := cmd["payload"].(map[string]any); ok {
			if m, ok2 := payload["message"].(string); ok2 && m != "" {
				message = m
			}
		}
		events <- Event{Kind: "command", Message: message, Name: id}
		_, _ = c.post("/api/commands/"+id+"/ack", map[string]any{})
		c.mu.Lock()
		c.lastCmd = id
		c.mu.Unlock()
	}
}

func (c *Client) pollUpdates() {
	data, err := c.get("/api/updates")
	if err != nil {
		return
	}
	tasks, _ := data["tasks"].([]any)
	out := make([]map[string]any, 0, len(tasks))
	for _, t := range tasks {
		if m, ok := t.(map[string]any); ok {
			out = append(out, m)
		}
	}
	c.mu.Lock()
	c.updates = out
	c.mu.Unlock()
}

// pollMenu fetches menu entries (games + common software + web entries) for sectioned display.
func (c *Client) pollMenu() {
	data, err := c.get("/api/menu")
	if err != nil {
		return
	}
	items, _ := data["menu"].([]any)
	out := make([]map[string]any, 0, len(items))
	for _, t := range items {
		if m, ok := t.(map[string]any); ok {
			out = append(out, m)
		}
	}
	c.mu.Lock()
	c.menu = out
	c.mu.Unlock()
}

// pollAlert fetches billing alerts (low balance / low time) and pushes an event on change.
func (c *Client) pollAlert(events chan<- Event) {
	data, err := c.get("/api/alert")
	if err != nil {
		return
	}
	message, _ := data["message"].(string)
	if message == "" {
		return
	}
	c.mu.Lock()
	same := c.alert == message
	c.alert = message
	c.mu.Unlock()
	if !same {
		events <- Event{Kind: "alert", Message: message}
	}
}

// LaunchGame requests a game launch asynchronously; the result comes back as a launch event (with PID / failure reason).
func (c *Client) LaunchGame(events chan<- Event, gameID, name string) {
	go func() {
		resp, err := c.post("/api/games/launch", map[string]any{"game_id": gameID})
		if err != nil {
			events <- Event{Kind: "launch", GameID: gameID, Name: name, OK: false, Message: err.Error()}
			return
		}
		pid := 0
		if v, ok := resp["pid"].(float64); ok {
			pid = int(v)
		}
		okFlag, _ := resp["ok"].(bool)
		events <- Event{Kind: "launch", GameID: gameID, Name: name, PID: pid, OK: okFlag}
	}()
}

// LaunchMenu opens a menu entry asynchronously: "file" starts a local program, "url" opens a web page in the default browser.
// Games and common software share this entry point.
func (c *Client) LaunchMenu(events chan<- Event, id, name string) {
	go func() {
		resp, err := c.post("/api/menu/launch", map[string]any{"entry_id": id})
		if err != nil {
			events <- Event{Kind: "launch", GameID: id, Name: name, OK: false, Message: err.Error()}
			return
		}
		pid := 0
		if v, ok := resp["pid"].(float64); ok {
			pid = int(v)
		}
		okFlag, _ := resp["ok"].(bool)
		msg, _ := resp["message"].(string)
		events <- Event{Kind: "launch", GameID: id, Name: name, PID: pid, OK: okFlag, Message: msg}
	}()
}

// OpenURL opens an arbitrary web page asynchronously (recommended terms / ad links in the layout config);
// the result comes back as an action event. The daemon checks the URL against an http(s) whitelist before handing it to the browser.
func (c *Client) OpenURL(events chan<- Event, target string) {
	go func() {
		resp, err := c.post("/api/open-url", map[string]any{"url": target})
		if err != nil {
			events <- Event{Kind: "action", Message: "打开网页失败: " + err.Error()}
			return
		}
		msg, _ := resp["message"].(string)
		if msg == "" {
			msg = "已打开网页: " + target
		}
		events <- Event{Kind: "action", Message: msg}
	}()
}

// CallStaff calls staff asynchronously; the result comes back as an action event.
func (c *Client) CallStaff(events chan<- Event, message string) {
	go func() {
		if _, err := c.post("/api/call", map[string]any{"message": message}); err != nil {
			events <- Event{Kind: "action", Message: "呼叫网管失败: " + err.Error()}
		}
	}()
}

// OrderProduct places a product order asynchronously; the result comes back as an action event.
func (c *Client) OrderProduct(events chan<- Event, productID string, quantity int) {
	go func() {
		if _, err := c.post("/api/orders", map[string]any{"product_id": productID, "quantity": quantity}); err != nil {
			events <- Event{Kind: "action", Message: "下单失败: " + err.Error()}
		}
	}()
}
