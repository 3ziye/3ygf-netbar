// Package apisdk 是三叶芽 REST API v1 的轻量 Go 客户端 SDK。
// 契约见 docs/openapi/netbar.json，版本与鉴权说明见 docs/OPENAPI.md。
package apisdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
)

const APIVersion = httpx.APIVersion

// Client 面向单个服务基址；如需访问多个服务，为每个服务创建一个 Client。
type Client struct {
	BaseURL       string
	HTTP          *http.Client
	AdminToken    string
	MachineToken  string
	OperatorToken string
	GuardianToken string
	MachineID     string
	MachineSecret string
	RequestID     string
	Version       string // 请求锁定的 API 主版本，空则使用当前 APIVersion
}

// New 创建默认超时 10 秒的客户端。
func New(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

// APIError 携带非 2xx 响应的状态码与响应体，便于调用方区分鉴权失败与业务错误。
type APIError struct {
	Status  int
	Body    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("api %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("api %d: %s", e.Status, e.Body)
}

// Health 是所有服务统一的 /health 响应（含响应头中的请求 ID 与 API 版本）。
type Health struct {
	OK         bool   `json:"ok"`
	Module     string `json:"module"`
	Version    string `json:"version"`
	RequestID  string `json:"-"`
	APIVersion string `json:"-"`
}

// AuditEntry 对应 IDC GET /api/ops/audit 的单条审计记录。
type AuditEntry struct {
	TS     string `json:"ts"`
	Action string `json:"action"`
	Actor  string `json:"actor"`
	Target string `json:"target"`
	IP     string `json:"ip"`
	OK     bool   `json:"ok"`
}

// ActionFor 返回机器签名使用的 action，与 portal-ui / c-guardian 约定一致。
func ActionFor(path string) string {
	switch {
	case path == "/api/bootstrap":
		return "bootstrap"
	case path == "/api/auth/machine/token":
		return "machine-token"
	case strings.HasPrefix(path, "/api/files/"):
		return "file:" + strings.TrimPrefix(path, "/api/files/")
	default:
		return strings.TrimLeft(path, "/")
	}
}

// Do 发起一次带版本协商与鉴权头的请求。body 非 nil 时以 JSON 编码；
// out 非 nil 时解析 2xx JSON 响应；非 2xx 返回 *APIError。
func (c *Client) Do(ctx context.Context, method, path string, body, out any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	ver := c.Version
	if ver == "" {
		ver = APIVersion
	}
	req.Header.Set("X-NB-API-Version", ver)
	if c.RequestID != "" {
		req.Header.Set("X-Request-ID", c.RequestID)
	}
	if c.AdminToken != "" {
		req.Header.Set("X-Admin-Token", c.AdminToken)
	}
	if c.OperatorToken != "" {
		req.Header.Set("X-Operator-Token", c.OperatorToken)
	}
	if c.GuardianToken != "" {
		req.Header.Set("X-NetBar-Token", c.GuardianToken)
	}
	if c.MachineToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.MachineToken)
	}
	if c.MachineSecret != "" && c.MachineID != "" {
		ts := time.Now().Unix()
		req.Header.Set("X-NB-Machine-ID", c.MachineID)
		req.Header.Set("X-NB-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-NB-Signature", authkit.MachineSign(c.MachineSecret, ActionFor(path), c.MachineID, ts))
	}

	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode, Body: string(raw)}
		var parsed struct{ Error string `json:"error"` }
		if json.Unmarshal(raw, &parsed) == nil && parsed.Error != "" {
			apiErr.Message = parsed.Error
		}
		return resp, apiErr
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp, err
		}
	}
	return resp, nil
}

// GetJSON / PostJSON 是对 Do 的便捷封装，覆盖契约中的其余端点。
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	_, err := c.Do(ctx, http.MethodGet, path, nil, out)
	return err
}

func (c *Client) PostJSON(ctx context.Context, path string, body, out any) error {
	_, err := c.Do(ctx, http.MethodPost, path, body, out)
	return err
}

// Health 读取统一健康检查契约。
func (c *Client) Health(ctx context.Context) (Health, error) {
	var h Health
	resp, err := c.Do(ctx, http.MethodGet, "/health", nil, &h)
	if err != nil {
		return h, err
	}
	h.RequestID = resp.Header.Get("X-Request-ID")
	h.APIVersion = resp.Header.Get("X-NB-API-Version")
	return h, nil
}

// Metrics 读取 Prometheus 文本指标。
func (c *Client) Metrics(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/metrics", nil)
	if err != nil {
		return "", err
	}
	ver := c.Version
	if ver == "" {
		ver = APIVersion
	}
	req.Header.Set("X-NB-API-Version", ver)
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	return string(raw), nil
}

// IDCLogin 登录 IDC 并自动设置 AdminToken。
func (c *Client) IDCLogin(ctx context.Context, username, password string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := c.PostJSON(ctx, "/api/login", LoginRequest{username, password}, &out); err != nil {
		return "", err
	}
	c.AdminToken = out.Token
	return out.Token, nil
}

// LoginRequest 是 IDC 与收银操作员共用的登录请求体。
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// IDCManifest 获取 IDC 资源清单。
func (c *Client) IDCManifest(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.GetJSON(ctx, "/api/manifest", &out)
	return out, err
}

// IDCOpsAudit 获取 IDC 最近 200 条操作审计（需管理员令牌）。
func (c *Client) IDCOpsAudit(ctx context.Context) ([]AuditEntry, error) {
	var out struct {
		Entries []AuditEntry `json:"entries"`
	}
	err := c.GetJSON(ctx, "/api/ops/audit", &out)
	return out.Entries, err
}

// PortalIssueMachineToken 以机器 HMAC 签名换取 portal-ui 短期 end_token。
func (c *Client) PortalIssueMachineToken(ctx context.Context, machineID string) (string, error) {
	now := time.Now().Unix()
	body := map[string]string{
		"machine_id": machineID,
		"ts":         strconv.FormatInt(now, 10),
		"sig":        authkit.MachineSign(c.MachineSecret, "machine-token", machineID, now),
	}
	var out struct {
		EndToken string `json:"end_token"`
		Token    string `json:"token"`
	}
	if err := c.PostJSON(ctx, "/api/auth/machine/token", body, &out); err != nil {
		return "", err
	}
	tok := out.EndToken
	if tok == "" {
		tok = out.Token
	}
	c.MachineToken = tok
	return tok, nil
}

// PortalBootstrap 获取启动数据；配置了 MachineSecret 时自动签名，否则使用 MachineToken。
func (c *Client) PortalBootstrap(ctx context.Context, lang, machineID string) (json.RawMessage, error) {
	q := "/api/bootstrap"
	var parts []string
	if lang != "" {
		parts = append(parts, "lang="+lang)
	}
	if machineID != "" {
		parts = append(parts, "machine_id="+machineID)
	}
	if len(parts) > 0 {
		q += "?" + strings.Join(parts, "&")
	}
	var out json.RawMessage
	err := c.GetJSON(ctx, q, &out)
	return out, err
}

// CashierOperatorLogin 登录收银台并自动设置 OperatorToken。
func (c *Client) CashierOperatorLogin(ctx context.Context, username, password string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := c.PostJSON(ctx, "/api/auth/login", LoginRequest{username, password}, &out); err != nil {
		return "", err
	}
	c.OperatorToken = out.Token
	return out.Token, nil
}
