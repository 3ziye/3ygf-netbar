package config

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed spec.json
var specFS embed.FS

var (
	specOnce sync.Once
	specData *Spec
	specErr  error
)

// KeySpec 描述单个配置键的类型、默认值、环境变量与端口角色。
type KeySpec struct {
	Type    string          `json:"type"`
	Default json.RawMessage `json:"default"`
	Env     string          `json:"env,omitempty"`
	Port    int             `json:"port,omitempty"`
	Role    string          `json:"role,omitempty"`
}

// ModuleSpec 描述一个程序/模块的配置文件与其全部配置键。
type ModuleSpec struct {
	Name       string             `json:"name"`
	Config     string             `json:"config"`
	GoDefaults string             `json:"go_defaults,omitempty"`
	Keys       map[string]KeySpec `json:"keys"`
}

// PortSpec 描述端口分段与标准协议端口。
type PortSpec struct {
	ProductionRange    [2]int `json:"production_range"`
	TestRange          [2]int `json:"test_range"`
	ProtocolDefaults   []int  `json:"protocol_defaults"`
	ExamplePorts       []int  `json:"example_ports"`
	ExclusiveListeners []int  `json:"exclusive_listeners"`
}

// Spec 是配置单一事实源的结构化表示。
type Spec struct {
	Version     int           `json:"version"`
	Description string        `json:"description"`
	Ports       PortSpec      `json:"ports"`
	Modules     []ModuleSpec  `json:"modules"`
}

// LoadSpec 返回内嵌的配置规范（进程内缓存一次）。
func LoadSpec() (*Spec, error) {
	specOnce.Do(func() {
		raw, err := specFS.ReadFile("spec.json")
		if err != nil {
			specErr = err
			return
		}
		var s Spec
		if err := json.Unmarshal(raw, &s); err != nil {
			specErr = fmt.Errorf("解析内嵌配置规范失败: %w", err)
			return
		}
		specData = &s
	})
	return specData, specErr
}

// Module 返回指定模块的配置规范。
func (s *Spec) Module(name string) (*ModuleSpec, error) {
	for i := range s.Modules {
		if s.Modules[i].Name == name {
			return &s.Modules[i], nil
		}
	}
	return nil, fmt.Errorf("配置规范中未定义模块: %s", name)
}

// Defaults 按规范填充 v 的默认值，并应用已设置的环境变量覆盖。
// 各程序应将其作为初始化配置的唯一入口，随后再调用 Load。
func Defaults(module string, v any) error {
	s, err := LoadSpec()
	if err != nil {
		return err
	}
	m, err := s.Module(module)
	if err != nil {
		return err
	}
	if err := decodeKeys(m, nil, v); err != nil {
		return fmt.Errorf("模块 %s 默认值加载失败: %w", module, err)
	}
	envValues := map[string]json.RawMessage{}
	for key, ks := range m.Keys {
		if ks.Env == "" {
			continue
		}
		val, ok := os.LookupEnv(ks.Env)
		if !ok || val == "" {
			continue
		}
		raw, err := coerceEnv(ks.Type, val)
		if err != nil {
			return fmt.Errorf("模块 %s 环境变量 %s 无效: %w", module, ks.Env, err)
		}
		envValues[key] = raw
	}
	if len(envValues) > 0 {
		if err := decodeKeys(m, envValues, v); err != nil {
			return fmt.Errorf("模块 %s 环境变量覆盖失败: %w", module, err)
		}
	}
	return nil
}

func decodeKeys(m *ModuleSpec, override map[string]json.RawMessage, v any) error {
	obj := map[string]json.RawMessage{}
	for key, ks := range m.Keys {
		if raw, ok := override[key]; ok {
			obj[key] = raw
		} else {
			obj[key] = ks.Default
		}
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func coerceEnv(typ, val string) (json.RawMessage, error) {
	switch typ {
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return nil, err
		}
		return json.Marshal(n)
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			return nil, err
		}
		return json.Marshal(b)
	default:
		return json.Marshal(val)
	}
}

// Check 加载模块配置并校验生效值，不启动服务；用于各程序的 --check-config。
func Check(module, path, defaultName string, v any) error {
	s, err := LoadSpec()
	if err != nil {
		return err
	}
	if _, err := s.Module(module); err != nil {
		return err
	}
	if err := Defaults(module, v); err != nil {
		return err
	}
	if err := Load(path, defaultName, v); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var effective map[string]json.RawMessage
	if err := json.Unmarshal(raw, &effective); err != nil {
		return err
	}
	m, _ := s.Module(module)
	if err := validateValues(m, effective, false); err != nil {
		return fmt.Errorf("模块 %s 配置校验失败: %w", module, err)
	}
	p := Resolve(path, defaultName)
	if p == "" {
		p = "内建默认配置"
	}
	fmt.Printf("配置校验通过: %s（%s）\n", module, p)
	return nil
}

// ValidateFile 按规范校验单个 JSON 配置文件；strictPorts=true 时端口必须等于规范默认值。
func ValidateFile(module, file string, strictPorts bool) error {
	s, err := LoadSpec()
	if err != nil {
		return err
	}
	m, err := s.Module(module)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", file, err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("%s 格式错误: %w", file, err)
	}
	if err := validateValues(m, obj, strictPorts); err != nil {
		return fmt.Errorf("%s 校验失败: %w", file, err)
	}
	return nil
}

func validateValues(m *ModuleSpec, obj map[string]json.RawMessage, strictPorts bool) error {
	for key, raw := range obj {
		ks, ok := m.Keys[key]
		if !ok {
			return fmt.Errorf("未知配置键 %q", key)
		}
		if err := validateKey(key, ks, raw, strictPorts); err != nil {
			return err
		}
	}
	return nil
}

func validateKey(key string, ks KeySpec, raw json.RawMessage, strictPorts bool) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return fmt.Errorf("配置键 %q 不能为空", key)
	}
	switch ks.Type {
	case "string", "path", "duration", "addr", "url":
		var val string
		if err := json.Unmarshal(raw, &val); err != nil {
			return fmt.Errorf("配置键 %q 应为字符串: %w", key, err)
		}
		if ks.Type == "duration" {
			if _, err := time.ParseDuration(val); err != nil {
				return fmt.Errorf("配置键 %q 不是合法的时长: %w", key, err)
			}
			return nil
		}
		if ks.Type == "url" {
			u, err := url.Parse(val)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
				return fmt.Errorf("配置键 %q 不是合法的 HTTP(S) URL: %q", key, val)
			}
			p, err := portFromURL(u)
			if err != nil {
				return fmt.Errorf("配置键 %q 端口无效: %w", key, err)
			}
			return checkPort(key, ks, p, strictPorts)
		}
		if ks.Type == "addr" {
			p, err := portFromAddr(val)
			if err != nil {
				return fmt.Errorf("配置键 %q 监听地址无效: %w", key, err)
			}
			return checkPort(key, ks, p, strictPorts)
		}
	case "int":
		var n int
		if err := json.Unmarshal(raw, &n); err != nil {
			return fmt.Errorf("配置键 %q 应为整数: %w", key, err)
		}
	case "bool":
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("配置键 %q 应为布尔值: %w", key, err)
		}
	case "array":
		var a []json.RawMessage
		if err := json.Unmarshal(raw, &a); err != nil {
			return fmt.Errorf("配置键 %q 应为数组: %w", key, err)
		}
	case "object":
		var o map[string]json.RawMessage
		if err := json.Unmarshal(raw, &o); err != nil {
			return fmt.Errorf("配置键 %q 应为对象: %w", key, err)
		}
	default:
		return fmt.Errorf("配置规范中键 %q 的类型 %q 未定义", key, ks.Type)
	}
	return nil
}

func checkPort(key string, ks KeySpec, port int, strictPorts bool) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("配置键 %q 端口 %d 超出 1-65535", key, port)
	}
	if strictPorts && ks.Port != 0 && port != ks.Port {
		return fmt.Errorf("配置键 %q 端口为 %d，规范默认端口为 %d", key, port, ks.Port)
	}
	return nil
}

// PortFromAddr 从监听地址提取端口（如 ":21000" / "127.0.0.1:3260"）。
func PortFromAddr(addr string) (int, error) { return portFromAddr(addr) }

func portFromAddr(addr string) (int, error) {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return strconv.Atoi(p)
	}
	return strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(addr), ":"))
}

func portFromURL(u *url.URL) (int, error) {
	p := u.Port()
	if p == "" {
		if u.Scheme == "https" {
			return 443, nil
		}
		return 80, nil
	}
	return strconv.Atoi(p)
}
