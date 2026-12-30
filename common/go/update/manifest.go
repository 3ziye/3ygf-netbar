// Package update 提供桌面端自动更新通道的签名清单、版本比较、下载校验与 HTTP 分发。
//
// 清单由发布方用 Ed25519 私钥签名，客户端内置/配置公钥验签后再按 SHA-256 校验安装包，
// 防止更新通道被替换或中间人篡改。
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Release 描述单个产品的可更新安装包。
type Release struct {
	Product   string `json:"product"`             // c-ui / cashier-ui / portal-ui / netbar-server
	Version   string `json:"version"`             // x.y.z
	File      string `json:"file"`                // 通道 files/ 下的文件名
	SHA256    string `json:"sha256"`              // 安装包 SHA-256（小写十六进制）
	Size      int64  `json:"size"`                // 字节数
	URL       string `json:"url,omitempty"`       // 可选：绝对下载地址，留空则使用通道相对地址
	Notes     string `json:"notes,omitempty"`     // 更新说明
	Published string `json:"published,omitempty"` // 发布时间（RFC3339）
}

// Manifest 是签名更新清单；Signature 为去掉 Signature 字段后规范化 JSON 的 Ed25519 签名（十六进制）。
type Manifest struct {
	Channel   string    `json:"channel"`
	UpdatedAt string    `json:"updated_at"`
	Releases  []Release `json:"releases"`
	Signature string    `json:"signature,omitempty"`
}

// GenerateKey 生成一对 Ed25519 更新签名密钥。
func GenerateKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// ParsePublicKey 接受十六进制公钥或含十六进制公钥的文件路径。
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := decodeKey(s, ed25519.PublicKeySize)
	if err != nil {
		return nil, err
	}
	return ed25519.PublicKey(b), nil
}

// ParsePrivateKey 接受十六进制私钥或含十六进制私钥的文件路径。
func ParsePrivateKey(s string) (ed25519.PrivateKey, error) {
	b, err := decodeKey(s, ed25519.PrivateKeySize)
	if err != nil {
		return nil, err
	}
	return ed25519.PrivateKey(b), nil
}

func decodeKey(s string, size int) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("密钥为空")
	}
	if b, err := os.ReadFile(s); err == nil {
		s = strings.TrimSpace(string(b))
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("密钥不是合法十六进制: %w", err)
	}
	if len(b) != size {
		return nil, fmt.Errorf("密钥长度错误：期望 %d 字节，实际 %d 字节", size, len(b))
	}
	return b, nil
}

// canonical 返回清单用于签名的确定性 JSON（不含 Signature 字段）。
func (m *Manifest) canonical() ([]byte, error) {
	copyM := *m
	copyM.Signature = ""
	return json.Marshal(&copyM)
}

// Sign 使用私钥对清单签名并填充 Signature。
func (m *Manifest) Sign(priv ed25519.PrivateKey) error {
	if m.Channel == "" {
		m.Channel = "stable"
	}
	if m.UpdatedAt == "" {
		m.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	data, err := m.canonical()
	if err != nil {
		return err
	}
	m.Signature = hex.EncodeToString(ed25519.Sign(priv, data))
	return nil
}

// Verify 校验清单签名与基本字段。
func (m *Manifest) Verify(pub ed25519.PublicKey) error {
	if m.Signature == "" {
		return errors.New("更新清单缺少签名")
	}
	sig, err := hex.DecodeString(m.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("更新清单签名格式非法")
	}
	data, err := m.canonical()
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, data, sig) {
		return errors.New("更新清单签名校验失败")
	}
	if strings.TrimSpace(m.Channel) == "" {
		return errors.New("更新清单缺少通道名")
	}
	for _, r := range m.Releases {
		if r.Product == "" || r.File == "" || !validName(r.File) {
			return fmt.Errorf("更新清单包含非法产品条目: %+v", r)
		}
		if _, err := hex.DecodeString(r.SHA256); err != nil || len(r.SHA256) != 64 {
			return fmt.Errorf("产品 %s 的 SHA-256 非法", r.Product)
		}
	}
	return nil
}

// Parse 解析并验签原始清单 JSON。
func Parse(raw []byte, pub ed25519.PublicKey) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("解析更新清单失败: %w", err)
	}
	if err := m.Verify(pub); err != nil {
		return nil, err
	}
	return &m, nil
}

// ByProduct 返回指定产品的条目。
func (m *Manifest) ByProduct(product string) (Release, bool) {
	for _, r := range m.Releases {
		if r.Product == product {
			return r, true
		}
	}
	return Release{}, false
}

// ResolveURL 计算安装包下载地址；显式 URL 优先，否则相对清单地址拼接 files/<file>。
func (r Release) ResolveURL(manifestURL string) (string, error) {
	if r.URL != "" {
		return r.URL, nil
	}
	u := mustParseURL(manifestURL)
	base := strings.TrimSuffix(u.Path, "/")
	if strings.HasSuffix(base, "/manifest.json") {
		base = strings.TrimSuffix(base, "/manifest.json")
	}
	u.Path = base + "/files/" + url.PathEscape(r.File)
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func mustParseURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return &url.URL{Path: raw}
	}
	return u
}

// CompareVersion 比较语义化版本：latest > current 返回 1，相等返回 0，更旧返回 -1。
// 忽略 v 前缀；相同主版本下预发布版（如 0.6.0-rc.1）视为旧于正式版。
func CompareVersion(current, latest string) int {
	parse := func(s string) ([3]int, bool) {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		pre := false
		if i := strings.IndexAny(s, "-+"); i >= 0 {
			pre = s[i] == '-'
			s = s[:i]
		}
		var out [3]int
		for i, p := range strings.Split(s, ".") {
			if i >= 3 {
				break
			}
			n, _ := strconv.Atoi(p)
			out[i] = n
		}
		return out, pre
	}
	a, aPre := parse(current)
	b, bPre := parse(latest)
	for i := range a {
		if a[i] < b[i] {
			return 1
		}
		if a[i] > b[i] {
			return -1
		}
	}
	if !aPre && bPre {
		return -1
	}
	if aPre && !bPre {
		return 1
	}
	return 0
}

// HashBytes 计算字节切片 SHA-256（小写十六进制）。
func HashBytes(data []byte) (string, int64) {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), int64(len(data))
}

// HashFile 计算文件 SHA-256（小写十六进制）。
func HashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// VerifyFile 按 SHA-256 校验本地安装包。
func VerifyFile(path, want string) error {
	got, _, err := HashFile(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("安装包 SHA-256 不匹配：got %s, want %s", got, want)
	}
	return nil
}

// Check 从更新通道拉取并验签清单，返回比 current 更新的产品版本；无更新返回 nil。
func Check(ctx context.Context, client *http.Client, baseURL, channel, product, current string, pub ed25519.PublicKey) (*Release, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if channel == "" {
		channel = "stable"
	}
	u := strings.TrimSuffix(baseURL, "/") + "/api/desktop-updates/manifest.json?channel=" + url.QueryEscape(channel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取更新清单失败：HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	m, err := Parse(raw, pub)
	if err != nil {
		return nil, err
	}
	if m.Channel != channel {
		return nil, fmt.Errorf("更新清单通道不匹配：got %s, want %s", m.Channel, channel)
	}
	r, ok := m.ByProduct(product)
	if !ok {
		return nil, fmt.Errorf("更新清单中无产品 %s", product)
	}
	if CompareVersion(current, r.Version) <= 0 {
		return nil, nil
	}
	r.URL, err = r.ResolveURL(resp.Request.URL.String())
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Download 下载安装包并校验 SHA-256 与大小，成功后原子重命名到 dest。
func Download(ctx context.Context, client *http.Client, r Release, dest string) error {
	if client == nil {
		client = http.DefaultClient
	}
	if r.URL == "" {
		return errors.New("安装包下载地址为空")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载安装包失败：HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 4<<30))
	if err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if r.Size > 0 && n != r.Size {
		os.Remove(tmp)
		return fmt.Errorf("安装包大小不匹配：got %d, want %d", n, r.Size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, r.SHA256) {
		os.Remove(tmp)
		return fmt.Errorf("安装包 SHA-256 不匹配：got %s, want %s", got, r.SHA256)
	}
	return os.Rename(tmp, dest)
}

func validName(name string) bool {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return false
	}
	return !strings.ContainsAny(name, "/\\\x00") && !strings.HasPrefix(name, ".")
}
