// testdata 模拟产生各端测试数据：向 IDC / 计费 / 客户机管理 / 收银 / 营销各服务
// 的 HTTP API 批量灌入可识别（前缀标记）的演示数据，用于联调、演示与压测准备。
//
// 用法：
//
//	go run ./tools/testdata -target all            # 全部端
//	go run ./tools/testdata -target y-client-cashier -count 3
//
// 各端数据（账号/机位/资源编号均带 -test- 前缀，可整批识别）：
//   - 3zy-IDC           /api/login + /api/resources/bulk-import 网页类演示资源
//   - y-server-cashier  /api/pricing-rules、/api/members、/api/identity、/api/checkin（计费会话）
//   - y-server-clientmgr /api/machines/heartbeat 注册在线客户机
//   - y-client-cashier  /api/verify → /api/cards → /api/recharge → /api/checkin 收银闭环
//   - y-server-plugin   /api/marketing/ad-slots 广告位
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type options struct {
	target      string
	count       int
	prefix      string
	idcURL      string
	cashierdURL string
	clientmgrURL string
	pluginURL   string
	yClientCashierURL string
	adminUser   string
	adminPass   string
}

func main() {
	o := options{}
	flag.StringVar(&o.target, "target", "all", "生成目标：all|3zy-IDC|y-server-cashier|y-server-clientmgr|y-server-plugin|y-client-cashier")
	flag.IntVar(&o.count, "count", 5, "每端生成的条目数")
	flag.StringVar(&o.prefix, "prefix", "test", "数据标识前缀（账号/机位/编号均带此前缀，便于整批清理识别）")
	flag.StringVar(&o.idcURL, "3zy-IDC-url", "http://127.0.0.1:19000", "IDC 服务（3zy-IDC）地址")
	flag.StringVar(&o.cashierdURL, "y-server-cashier-url", "http://127.0.0.1:9101", "收银台服务端（y-server-cashier）地址")
	flag.StringVar(&o.clientmgrURL, "y-server-clientmgr-url", "http://127.0.0.1:9103", "客户机管理（y-server-clientmgr）地址")
	flag.StringVar(&o.pluginURL, "y-server-plugin-url", "http://127.0.0.1:9106", "营销插件（y-server-plugin）地址")
	flag.StringVar(&o.yClientCashierURL, "y-client-cashier-url", "http://127.0.0.1:19300", "收银台（y-client-cashier）地址")
	flag.StringVar(&o.adminUser, "admin-user", "admin", "IDC 管理员账号")
	flag.StringVar(&o.adminPass, "admin-pass", "admin123", "IDC 管理员密码")
	flag.Parse()

	if o.count < 1 || o.count > 200 {
		fatal("-count 取值范围为 1~200")
	}
	o.prefix = strings.ToLower(strings.TrimSpace(o.prefix))
	if o.prefix == "" {
		o.prefix = "test"
	}

	var failed []string
	run := func(name string, fn func() error) {
		start := time.Now()
		if err := fn(); err != nil {
			fmt.Printf("  ✗ %s：%v\n", name, err)
			failed = append(failed, name)
			return
		}
		fmt.Printf("  ✓ %s（%.1fs）\n", name, time.Since(start).Seconds())
	}

	want := func(t string) bool { return o.target == "all" || o.target == t }
	switch o.target {
	case "all", "3zy-IDC", "y-server-cashier", "y-server-clientmgr", "y-server-plugin", "y-client-cashier":
	default:
		fatal(fmt.Sprintf("未知 -target %q（可选 all|3zy-IDC|y-server-cashier|y-server-clientmgr|y-server-plugin|y-client-cashier）", o.target))
	}

	fmt.Printf("==> 生成测试数据（前缀 %s-，每端 %d 条）\n", o.prefix, o.count)
	if want("3zy-IDC") {
		run("3zy-IDC 演示资源", func() error { return seedIDC(&o) })
	}
	if want("y-server-cashier") {
		run("y-server-cashier 会员/实名/计费会话", func() error { return seedBilling(&o) })
	}
	if want("y-server-clientmgr") {
		run("y-server-clientmgr 在线客户机", func() error { return seedClientmgr(&o) })
	}
	if want("y-client-cashier") {
		run("y-client-cashier 开卡/充值/上机闭环", func() error { return seedCashier(&o) })
	}
	if want("y-server-plugin") {
		run("y-server-plugin 广告位", func() error { return seedPlugin(&o) })
	}

	if len(failed) > 0 {
		fmt.Printf("==> 完成（%d 个端失败：%s）\n", len(failed), strings.Join(failed, ", "))
		os.Exit(1)
	}
	fmt.Println("==> 完成")
}

// ---- HTTP 小工具 ----

func call(method, url string, payload any, headers map[string]string) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("请求 %s 失败（服务未启动？）：%w", url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, data, nil
}

// postJSON 发送 JSON POST，非 2xx 返回错误（附响应摘要）。
func postJSON(url string, payload any, headers map[string]string) (map[string]any, error) {
	status, data, err := call(http.MethodPost, url, payload, headers)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("POST %s 返回 %d：%s", url, status, summarize(data))
	}
	out := map[string]any{}
	_ = json.Unmarshal(data, &out)
	return out, nil
}

func summarize(data []byte) string {
	s := strings.TrimSpace(string(data))
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "testdata："+msg)
	os.Exit(2)
}

// machineID 生成测试机位号（如 test-E01）。
func machineID(prefix string, i int) string {
	return fmt.Sprintf("%s-E%02d", prefix, i)
}

// ---- 各端生成逻辑 ----

// seedIDC：管理员登录后批量导入网页类演示资源（launch_type=url，无需实体文件）。
func seedIDC(o *options) error {
	login, err := postJSON(o.idcURL+"/api/login", map[string]any{
		"username": o.adminUser, "password": o.adminPass,
	}, nil)
	if err != nil {
		return fmt.Errorf("IDC 登录失败：%w", err)
	}
	token, _ := login["token"].(string)
	if token == "" {
		return fmt.Errorf("IDC 登录响应缺少 token：%s", summarize(nil))
	}
	headers := map[string]string{"X-Admin-Token": token}
	created := 0
	for i := 1; i <= o.count; i++ {
		code := fmt.Sprintf("%s-WEB-%03d", strings.ToUpper(o.prefix), i)
		resp, err := postJSON(o.idcURL+"/api/resources/bulk-import", map[string]any{
			"overwrite": true,
			"resources": []any{map[string]any{
				"code": code, "kind": "game", "name": fmt.Sprintf("测试网页游戏%02d", i),
				"version": "1.0", "category": "测试", "target": "https://example.com",
				"launch_type": "url",
			}},
		}, headers)
		if err != nil {
			return err
		}
		if n, _ := resp["created"].(float64); n >= 1 {
			created++
		}
	}
	fmt.Printf("    IDC：导入资源 %d 条（编号 %s-WEB-001…%03d）\n", created, strings.ToUpper(o.prefix), o.count)
	return nil
}

// seedBilling：价格规则 + 会员 + 实名记录 + 上机会话。先对机位下机清场保证可重复执行。
func seedBilling(o *options) error {
	rule := map[string]any{
		"id": o.prefix + "-vip", "name": "测试会员价", "scope": "member", "match": "vip",
		"hourly_price": 2, "daily_cap": 100, "priority": 9,
	}
	if _, err := postJSON(o.cashierdURL+"/api/pricing-rules", rule, nil); err != nil {
		return fmt.Errorf("价格规则写入失败：%w", err)
	}
	for i := 1; i <= o.count; i++ {
		machine := machineID(o.prefix, i)
		account := fmt.Sprintf("%s-u-%02d", o.prefix, i)
		_, _ = postJSON(o.cashierdURL+"/api/checkout", map[string]any{"machine_id": machine}, nil)
		if _, err := postJSON(o.cashierdURL+"/api/members", map[string]any{
			"account": account, "name": fmt.Sprintf("测试会员%02d", i), "level": "vip",
		}, nil); err != nil {
			return err
		}
		if _, err := postJSON(o.cashierdURL+"/api/identity", map[string]any{
			"machine_id": machine, "account": account, "real_name": "测试用户",
			"id_number": fmt.Sprintf("11010119900101%04d", i), "verified": true,
		}, nil); err != nil {
			return err
		}
		if _, err := postJSON(o.cashierdURL+"/api/checkin", map[string]any{
			"machine_id": machine, "account": account, "balance": 50, "member_level": "vip",
		}, nil); err != nil {
			return err
		}
	}
	fmt.Printf("    y-server-cashier：会员/实名/上机会话各 %d 条（机位 %s-E01…，会话保持进行中）\n", o.count, o.prefix)
	return nil
}

// seedClientmgr：心跳注册在线客户机（clientmgrd 对未知机位自动建档）。
func seedClientmgr(o *options) error {
	for i := 1; i <= o.count; i++ {
		if _, err := postJSON(o.clientmgrURL+"/api/machines/heartbeat", map[string]any{
			"machine_id": fmt.Sprintf("%s-PC-%02d", o.prefix, i),
			"ip":         fmt.Sprintf("10.0.%d.%d", i/250, i%250+1),
			"version":    "testdata",
		}, nil); err != nil {
			return err
		}
	}
	fmt.Printf("    clientmgr：注册客户机 %d 台（%s-PC-01…）\n", o.count, o.prefix)
	return nil
}

// seedCashier：收银闭环——实名核验取一次性凭证 → 开卡 → 充值 → 上机。
func seedCashier(o *options) error {
	for i := 1; i <= o.count; i++ {
		machine := machineID(o.prefix, i)
		account := fmt.Sprintf("%s-u-%02d", o.prefix, i)
		verify, err := postJSON(o.yClientCashierURL+"/api/verify", map[string]any{
			"machine_id": machine, "account": account,
			"real_name": fmt.Sprintf("测试顾客%02d", i),
			"id_number": fmt.Sprintf("11010119900101%04d", i),
		}, nil)
		if err != nil {
			return fmt.Errorf("实名核验失败：%w", err)
		}
		vtoken, _ := verify["verification_token"].(string)
		if vtoken == "" {
			return fmt.Errorf("实名核验未返回 verification_token（机位 %s）", machine)
		}
		if _, err := postJSON(o.yClientCashierURL+"/api/cards", map[string]any{
			"account": account, "name": fmt.Sprintf("测试顾客%02d", i), "level": "vip",
			"initial_balance": 50, "verification_token": vtoken,
		}, nil); err != nil {
			return err
		}
		if _, err := postJSON(o.yClientCashierURL+"/api/recharge", map[string]any{
			"account": account, "amount": 100, "bonus": 20, "payment_method": "cash",
			"memo": "testdata 充值", "operator": "testdata",
		}, nil); err != nil {
			return err
		}
		if _, err := postJSON(o.yClientCashierURL+"/api/checkin", map[string]any{
			"machine_id": machine, "account": account, "room_type": "hall",
		}, nil); err != nil {
			return err
		}
	}
	fmt.Printf("    y-client-cashier：开卡/充值/上机闭环 %d 组（账号 %s-u-01…，余额 170，会话进行中）\n", o.count, o.prefix)
	return nil
}

// seedPlugin：营销广告位（客户端桌面/登录位展示素材）。
func seedPlugin(o *options) error {
	for i := 1; i <= o.count; i++ {
		placement := "client_desktop"
		if i%3 == 2 {
			placement = "client_login"
		} else if i%3 == 0 {
			placement = "game_menu"
		}
		if _, err := postJSON(o.pluginURL+"/api/marketing/ad-slots", map[string]any{
			"id": fmt.Sprintf("%s-banner-%02d", o.prefix, i),
			"name": fmt.Sprintf("测试广告位%02d", i),
			"placement": placement, "content": "testdata-banner.png", "status": "active",
		}, nil); err != nil {
			return err
		}
	}
	fmt.Printf("    plugin：广告位 %d 个（%s-banner-01…，含桌面/登录/菜单三种投放位）\n", o.count, o.prefix)
	return nil
}
