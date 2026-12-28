// portal 四块核心业务汇总：将 cashierd、clientmgrd、
// disklessd、resource-layer3d 的数据集中到 /api/overview。
// 补丁服务 plugind 不在此汇总内，由 IDC「营销」模块按广告位消费。
package backend

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"netbar-common/httpclient"
)

// disklessImageNames 从 disklessd /api/status 响应提取真实母盘名（排序）。
func disklessImageNames(data map[string]any) []string {
	names := []string{}
	images, _ := data["images"].([]any)
	for _, item := range images {
		if m, ok := item.(map[string]any); ok {
			if name, _ := m["name"].(string); name != "" {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

type overviewBlock struct {
	Module  string         `json:"module"`
	Label   string         `json:"label"`
	Online  bool           `json:"online"`
	Error   string         `json:"error,omitempty"`
	Metrics map[string]any `json:"metrics"`
}

type overviewReport struct {
	GeneratedAt string          `json:"generated_at"`
	Note        string          `json:"note"`
	Blocks      []overviewBlock `json:"blocks"`
}

func overviewRequest(client *http.Client, base, path string) ([]byte, error) {
	url := strings.TrimRight(base, "/") + path
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

func overviewGet(client *http.Client, base, path string) (map[string]any, error) {
	raw, err := overviewRequest(client, base, path)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func overviewGetList(client *http.Client, base, path string) ([]any, error) {
	raw, err := overviewRequest(client, base, path)
	if err != nil {
		return nil, err
	}
	var out []any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	default:
		return 0
	}
}

func collectOverview(cfg portalConfig) overviewReport {
	client := httpclient.NoProxy(2 * time.Second)
	blocks := make([]overviewBlock, 4)
	var wg sync.WaitGroup
	wg.Add(4)

	// 1. 收银汇总（cashierd / cashierd）
	go func() {
		defer wg.Done()
		b := overviewBlock{Module: "cashierd", Label: "收银汇总", Metrics: map[string]any{}}
		daily, err := overviewGet(client, cfg.Cashier, "/api/reports/daily")
		sessions, serr := overviewGet(client, cfg.Cashier, "/api/sessions")
		switch {
		case err != nil:
			b.Error = err.Error()
		case serr != nil:
			b.Error = serr.Error()
		default:
			b.Online = true
			b.Metrics["date"] = daily["date"]
			b.Metrics["daily"] = daily
			b.Metrics["active_sessions"] = num(sessions["count"])
		}
		blocks[0] = b
	}()

	// 2. 客户机列表与在线数（clientmgrd / clientmgrd）
	go func() {
		defer wg.Done()
		b := overviewBlock{Module: "clientmgrd", Label: "客户机", Metrics: map[string]any{}}
		list, err := overviewGetList(client, cfg.Clientmgr, "/api/machines")
		if err != nil {
			b.Error = err.Error()
		} else {
			b.Online = true
			online := 0
			for _, item := range list {
				if m, ok := item.(map[string]any); ok && m["status"] == "online" {
					online++
				}
			}
			b.Metrics["total"] = len(list)
			b.Metrics["online"] = online
			b.Metrics["offline"] = len(list) - online
		}
		blocks[1] = b
	}()

	// 3. 无盘系统汇总（disklessd / disklessd）
	go func() {
		defer wg.Done()
		b := overviewBlock{Module: "disklessd", Label: "无盘系统", Metrics: map[string]any{}}
		data, err := overviewGet(client, cfg.Diskless, "/api/status")
		if err != nil {
			b.Error = err.Error()
		} else {
			b.Online = true
			imageNames := disklessImageNames(data)
			b.Metrics["images"] = len(imageNames)
			b.Metrics["image_names"] = imageNames
			b.Metrics["sessions"] = num(data["session_count"])
			b.Metrics["uptime_s"] = num(data["uptime_s"])
			// 从无盘会话中提取正在运行的操作系统（去重）与机位→镜像明细。
			booted := []map[string]any{}
			osNames := []string{}
			seen := map[string]bool{}
			if list, ok := data["sessions"].([]any); ok {
				for _, item := range list {
					m, ok := item.(map[string]any)
					if !ok {
						continue
					}
					img, _ := m["image"].(string)
					if img == "" {
						continue
					}
					mid, _ := m["machine_id"].(string)
					booted = append(booted, map[string]any{"machine_id": mid, "image": img})
					if !seen[img] {
						seen[img] = true
						osNames = append(osNames, img)
					}
				}
			}
			sort.Strings(osNames)
			b.Metrics["booted_os"] = osNames
			b.Metrics["booted"] = booted
			b.Metrics["diskless_addr"] = cfg.Diskless
			b.Metrics["images_detail"] = data["images"]
			b.Metrics["sessions_detail"] = data["sessions"]
			if v, ok := data["iscsi"]; ok {
				b.Metrics["iscsi"] = v
			}
			if v, ok := data["boot"]; ok {
				b.Metrics["boot"] = v
			}
		}
		blocks[2] = b
	}()

	// 4. 游戏更新汇总（resource-layer3d / layer3d）
	go func() {
		defer wg.Done()
		b := overviewBlock{Module: "resource-layer3d", Label: "游戏更新", Metrics: map[string]any{}}
		data, err := overviewGet(client, cfg.Layer3, "/health")
		if err != nil {
			b.Error = err.Error()
		} else {
			b.Online = true
			b.Metrics["node_id"] = data["node_id"]
			prog, _ := data["progress"].([]any)
			done, failed := 0, 0
			for _, item := range prog {
				if m, ok := item.(map[string]any); ok {
					switch m["status"] {
					case "done":
						done++
					case "failed":
						failed++
					}
				}
			}
			b.Metrics["progress_total"] = len(prog)
			b.Metrics["done"] = done
			b.Metrics["failed"] = failed
		}
		blocks[3] = b
	}()

	wg.Wait()
	return overviewReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Note:        "除补丁服务 plugind 外，portal 汇总四块核心业务数据",
		Blocks:      blocks,
	}
}
