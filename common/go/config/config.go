// Package config loads each program's JSON config file over its built-in defaults.
//
// Lookup order: explicit -config path (if given), else <exeDir>/<defaultName>,
// else ./<defaultName> (dev runs from the module directory). A missing default
// config file is not an error; malformed JSON or unknown keys are errors.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Duration accepts either a Go duration string ("30s", "1h") or an integer number of nanoseconds in JSON.
type Duration time.Duration

func (d *Duration) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		v, err := time.ParseDuration(str)
		if err != nil {
			return err
		}
		*d = Duration(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*d = Duration(n)
	return nil
}

// Resolve returns the config file to load, or "" when no file exists at the default location.
// An explicit path must exist (returned as-is so Load reports the missing file).
func Resolve(path, defaultName string) string {
	if path != "" {
		return path
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), defaultName)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if _, err := os.Stat(defaultName); err == nil {
		return defaultName
	}
	return ""
}

// Load decodes the config file into v, which must already hold the defaults.
// A missing default config file leaves v unchanged. Unknown keys are rejected
// so a typo in a config file fails loudly instead of being silently ignored.
func Load(path, defaultName string, v any) error {
	p := Resolve(path, defaultName)
	if p == "" {
		if path != "" {
			return fmt.Errorf("配置文件不存在: %s", path)
		}
		log.Printf("未找到配置文件 %s，使用默认配置", defaultName)
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("读取配置文件 %s 失败: %w", p, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("配置文件 %s 格式错误: %w", p, err)
	}
	log.Printf("已加载配置文件 %s", p)
	return nil
}
