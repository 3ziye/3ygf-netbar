package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type sampleIDC struct {
	Addr     string   `json:"addr"`
	Data     string   `json:"data"`
	DB       string   `json:"db"`
	DSN      string   `json:"dsn"`
	AdminUser string  `json:"admin-user"`
	AdminPass string  `json:"admin-pass"`
	ServerSecrets string `json:"server-secrets"`
	Demo     bool     `json:"demo"`
	WechatAppID string `json:"wechat-appid"`
	WechatSecret string `json:"wechat-secret"`
	MobileDemo bool   `json:"mobile-demo"`
}

type sampleGuardian struct {
	Addr          string   `json:"addr"`
	Portal        string   `json:"portal"`
	MachineID     string   `json:"machine-id"`
	MachineSecret string   `json:"machine-secret"`
	TokenFile     string   `json:"token-file"`
	Data          string   `json:"data"`
	GamesRoot     string   `json:"games-root"`
	AppsRoot      string   `json:"apps-root"`
	Watchdog      bool     `json:"watchdog"`
	WatchInterval Duration `json:"watch-interval"`
	WatchMaxRestarts int   `json:"watch-max-restarts"`
	WatchWindow   Duration `json:"watch-window"`
	WatchUI       string   `json:"watch-ui"`
	WatchUIDir    string   `json:"watch-ui-dir"`
	WatchPatcher  string   `json:"watch-patcher"`
}

func TestLoadSpec(t *testing.T) {
	s, err := LoadSpec()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Modules) != 14 {
		t.Fatalf("模块数量=%d，期望 14", len(s.Modules))
	}
	if _, err := s.Module("y-IDC"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Module("unknown"); err == nil {
		t.Fatal("未知模块应报错")
	}
}

func TestDefaultsAndEnv(t *testing.T) {
	var cfg sampleIDC
	if err := Defaults("y-IDC", &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":21000" || cfg.Data != "data" || cfg.DB != "data/idcd.db" {
		t.Fatalf("默认值不符: %+v", cfg)
	}
	t.Setenv("NETBAR_IDC_ADDR", ":22100")
	var override sampleIDC
	if err := Defaults("y-IDC", &override); err != nil {
		t.Fatal(err)
	}
	if override.Addr != ":22100" {
		t.Fatalf("环境变量未生效: %s", override.Addr)
	}
}

func TestDefaultsDuration(t *testing.T) {
	var cfg sampleGuardian
	if err := Defaults("c-guardian", &cfg); err != nil {
		t.Fatal(err)
	}
	if time.Duration(cfg.WatchInterval) != 5*time.Second || time.Duration(cfg.WatchWindow) != 10*time.Minute {
		t.Fatalf("时长默认值不符: %v / %v", cfg.WatchInterval, cfg.WatchWindow)
	}
}

func TestValidateFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ok := write("ok.json", `{"addr":":21000","data":"data"}`)
	if err := ValidateFile("y-IDC", ok, true); err != nil {
		t.Fatalf("合法配置被拒: %v", err)
	}
	badPort := write("bad-port.json", `{"addr":":22000"}`)
	if err := ValidateFile("y-IDC", badPort, true); err == nil {
		t.Fatal("端口与规范不符应报错")
	}
	if err := ValidateFile("y-IDC", badPort, false); err != nil {
		t.Fatalf("非严格模式应允许自定义端口: %v", err)
	}
	unknown := write("unknown.json", `{"typo":":21000"}`)
	if err := ValidateFile("y-IDC", unknown, true); err == nil {
		t.Fatal("未知键应报错")
	}
	badURL := write("bad-url.json", `{"portal":"ftp://127.0.0.1:22000"}`)
	if err := ValidateFile("cashierd", badURL, true); err == nil {
		t.Fatal("非法 URL 应报错")
	}
	badDuration := write("bad-duration.json", `{"poll":"abc"}`)
	if err := ValidateFile("c-patcher", badDuration, true); err == nil {
		t.Fatal("非法时长应报错")
	}
}
