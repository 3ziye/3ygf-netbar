// mobile.call 中继：IDC 手机端动作的真实实现（读/控制/指令结果查询）。
// 每笔调用都按本店 auth_grants 校验角色：顾客只能查/操作自己的会员与上机数据，
// 门店/机位内容查看与控制只允许 manager/cashier；控制动作必须二次确认（confirm=true）。
// request_id 幂等缓存 5 分钟（portal 重启后失效，属可接受的内存缓存，见 PORTAL-AUTH.md §3.5）。
package backend

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"netbar-common/httpclient"
	"portal-ui/internal/auth"
	"portal-ui/internal/idcreport"
	"portal-ui/internal/portal"
	"portal-ui/internal/store"
)

var mobileRoleRank = map[string]int{"customer": 1, "cashier": 2, "manager": 3}

type mobileService struct {
	st  *store.Store
	am  *auth.Manager
	p   *portal.Portal
	fw  *forwarder
	rep *idcreport.Reporter
	cfg func() portalConfig

	mu   sync.Mutex
	idem map[string]mobileIdemEntry
}

type mobileIdemEntry struct {
	expires time.Time
	resp    map[string]any
}

func newMobileService(st *store.Store, am *auth.Manager, p *portal.Portal, fw *forwarder,
	rep *idcreport.Reporter, cfg func() portalConfig) *mobileService {
	return &mobileService{st: st, am: am, p: p, fw: fw, rep: rep, cfg: cfg, idem: map[string]mobileIdemEntry{}}
}

// Handle executes one mobile.call payload and returns the reply data.
func (m *mobileService) Handle(payload map[string]any) (any, error) {
	action, _ := payload["action"].(string)
	userID, _ := payload["user_id"].(string)
	params, _ := payload["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	requestID, _ := payload["request_id"].(string)
	if requestID == "" {
		requestID, _ = params["request_id"].(string)
	}
	confirm, _ := payload["confirm"].(bool)
	if !confirm {
		confirm, _ = params["confirm"].(bool)
	}
	if action == "" || userID == "" {
		return map[string]any{"ok": false, "error": "action 与 user_id 必填"}, nil
	}

	g, err := m.st.Grant(userID, m.am.StoreID())
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	if g == nil {
		return map[string]any{"ok": false, "error": "无本店会员授权"}, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if requestID != "" {
		if e, ok := m.idem[requestID]; ok && time.Now().Before(e.expires) {
			out := map[string]any{"ok": e.resp["ok"], "idempotent": true, "request_id": requestID}
			for k, v := range e.resp {
				if k == "ok" {
					continue
				}
				out[k] = v
			}
			return out, nil
		}
	}
	resp := m.dispatch(action, g, params, confirm, requestID)
	if requestID != "" {
		m.idem[requestID] = mobileIdemEntry{expires: time.Now().Add(5 * time.Minute), resp: resp}
		// Opportunistic cleanup.
		for k, e := range m.idem {
			if time.Now().After(e.expires) {
				delete(m.idem, k)
			}
		}
	}
	result := "ok"
	if resp["ok"] != true {
		result = "fail"
	}
	machineID, _ := params["machine_id"].(string)
	detail, _ := json.Marshal(map[string]any{"params": params, "request_id": requestID})
	m.st.Audit(userID, g.Role, "mobile."+action, result, m.am.StoreID(), machineID, "idc", truncateJSON(string(detail)))
	return resp, nil
}

func truncateJSON(s string) string {
	if len(s) > 900 {
		return s[:900]
	}
	return s
}

func (m *mobileService) dispatch(action string, g *store.Grant, params map[string]any, confirm bool, requestID string) map[string]any {
	role := mobileRoleRank[g.Role]
	staff := role >= mobileRoleRank["cashier"]
	switch action {
	case "member.balance":
		return m.memberBalance(g)
	case "member.recharge":
		return mobileFail("充值需微信支付，商户号接入后开放")
	case "session.status":
		return m.sessionStatus(g, params)
	case "session.renew":
		return m.sessionRenew(g, params, requestID)
	case "order.create", "order.pay":
		return mobileFail("点单功能暂未接入商城服务")
	case "store.overview", "machines.list", "sessions.list", "events.list",
		"updates.status", "patches.status", "commands.list", "command.status":
		if !staff {
			return mobileFail("需要店长或收银员权限")
		}
		return m.readAction(action, params)
	default:
		if !strings.HasPrefix(action, "command.") {
			return mobileFail("不支持的动作: " + action)
		}
		if !staff {
			return mobileFail("控制操作需要店长或收银员权限")
		}
		if !confirm {
			return mobileFail("控制操作需二次确认（confirm=true）")
		}
		return m.controlAction(action, params)
	}
}

func mobileFail(err string) map[string]any {
	return map[string]any{"ok": false, "error": err}
}

func (m *mobileService) getJSON(base, path string) (int, map[string]any, error) {
	client := httpclient.NoProxy(4 * time.Second)
	resp, err := client.Get(strings.TrimRight(base, "/") + path)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, nil
}

func (m *mobileService) memberBalance(g *store.Grant) map[string]any {
	if g.Account == "" {
		return mobileFail("会员未绑定门店账号")
	}
	code, data, err := m.getJSON(m.cfg().Cashier, "/api/members?account="+url.QueryEscape(g.Account))
	if err != nil || code != http.StatusOK {
		if msg, ok := data["error"].(string); ok && msg != "" && code == http.StatusNotFound {
			return mobileFail("会员不存在: " + msg)
		}
		return mobileFail("收银服务不可用，无法查询余额")
	}
	member, _ := data["member"].(map[string]any)
	if member == nil {
		return mobileFail("会员不存在")
	}
	return map[string]any{
		"ok": true, "account": g.Account, "member": member,
		"balance": member["balance"], "level": member["level"],
	}
}

func (m *mobileService) sessionStatus(g *store.Grant, params map[string]any) map[string]any {
	if machineID, _ := params["machine_id"].(string); machineID != "" && mobileRoleRank[g.Role] >= mobileRoleRank["cashier"] {
		code, data, err := m.getJSON(m.cfg().Cashier, "/api/session?machine_id="+url.QueryEscape(machineID))
		if err != nil || code == http.StatusNotFound {
			return map[string]any{"ok": true, "active": false, "machine_id": machineID}
		}
		if err == nil && code == http.StatusOK {
			return map[string]any{"ok": true, "active": true, "session": data, "machine_id": machineID}
		}
		return mobileFail("收银服务不可用")
	}
	if g.Account == "" {
		return mobileFail("会员未绑定门店账号")
	}
	_, data, err := m.getJSON(m.cfg().Cashier, "/api/sessions")
	if err != nil {
		return mobileFail("收银服务不可用")
	}
	list, _ := data["sessions"].([]any)
	for _, item := range list {
		s, _ := item.(map[string]any)
		if s == nil {
			continue
		}
		if acct, _ := s["account"].(string); acct == g.Account {
			return map[string]any{"ok": true, "active": true, "session": s, "machine_id": s["machine_id"]}
		}
	}
	return map[string]any{"ok": true, "active": false}
}

func (m *mobileService) sessionRenew(g *store.Grant, params map[string]any, requestID string) map[string]any {
	account := g.Account
	if a, _ := params["account"].(string); a != "" && mobileRoleRank[g.Role] >= mobileRoleRank["cashier"] {
		account = a
	}
	if account == "" {
		return mobileFail("会员未绑定门店账号")
	}
	amount := 0.0
	switch v := params["amount"].(type) {
	case float64:
		amount = v
	case int:
		amount = float64(v)
	}
	if amount <= 0 {
		return mobileFail("续费金额 amount 必填")
	}
	ref, _ := params["reference"].(string)
	if ref == "" {
		ref = requestID
	}
	client := httpclient.NoProxy(4 * time.Second)
	body, _ := json.Marshal(map[string]any{"account": account, "amount": amount, "reference": ref})
	resp, err := client.Post(strings.TrimRight(m.cfg().Cashier, "/")+"/api/session/renew", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return mobileFail("收银服务不可用")
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		if msg, _ := out["error"].(string); msg != "" {
			return mobileFail("续费失败: " + msg)
		}
		return mobileFail(fmt.Sprintf("续费失败（HTTP %d）", resp.StatusCode))
	}
	return map[string]any{"ok": true, "renew": out, "account": account}
}

func (m *mobileService) readAction(action string, params map[string]any) map[string]any {
	cfg := m.cfg()
	switch action {
	case "store.overview":
		return map[string]any{
			"ok": true, "store_id": m.am.StoreID(), "overview": collectOverview(cfg),
		}
	case "machines.list":
		_, data, err := m.getJSON(cfg.Clientmgr, "/api/machines")
		if err != nil {
			return mobileFail("客户机服务不可用")
		}
		if list, ok := data["machines"].([]any); ok {
			return map[string]any{"ok": true, "machines": list}
		}
		return map[string]any{"ok": true, "machines": data}
	case "sessions.list":
		_, data, err := m.getJSON(cfg.Cashier, "/api/sessions")
		if err != nil {
			return mobileFail("收银服务不可用")
		}
		return map[string]any{"ok": true, "sessions": data["sessions"], "count": data["count"]}
	case "events.list":
		events, err := m.st.Events()
		if err != nil {
			return mobileFail(err.Error())
		}
		typ, _ := params["type"].(string)
		limit := 50
		if n, _ := params["limit"].(float64); n > 0 {
			limit = int(n)
		}
		out := []map[string]any{}
		for _, e := range events {
			if typ != "" && e["type"] != typ {
				continue
			}
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
		return map[string]any{"ok": true, "events": out}
	case "updates.status":
		return map[string]any{"ok": true, "updates": m.p.Updates()}
	case "patches.status":
		raw, err := m.rep.PatchConfig()
		if err != nil {
			return mobileFail("补丁配置不可用: " + err.Error())
		}
		var patches any
		_ = json.Unmarshal(raw, &patches)
		return map[string]any{"ok": true, "patches": patches}
	case "commands.list":
		machineID, _ := params["machine_id"].(string)
		list, err := m.st.Commands(machineID)
		if err != nil {
			return mobileFail(err.Error())
		}
		return map[string]any{"ok": true, "commands": list}
	case "command.status":
		id, _ := params["command_id"].(string)
		if id == "" {
			return mobileFail("command_id 必填")
		}
		cmd, err := m.st.CommandByID(id)
		if err != nil {
			return mobileFail(err.Error())
		}
		if cmd == nil {
			return mobileFail("指令不存在")
		}
		return map[string]any{"ok": true, "command": cmd}
	}
	return mobileFail("不支持的动作: " + action)
}

// controlAction maps mobile command.* actions to the guardian remote commands
// (lock / unlock / logout / broadcast / reboot / shutdown), publishes SSE and
// syncs a copy to clientmgr like POST /api/commands.
func (m *mobileService) controlAction(action string, params map[string]any) map[string]any {
	machineID, _ := params["machine_id"].(string)
	if machineID == "" {
		return mobileFail("machine_id 必填")
	}
	guardian := ""
	payload := map[string]any{}
	switch action {
	case "command.lock":
		guardian = "lock"
	case "command.unlock":
		guardian = "unlock"
	case "command.logoff", "command.reset_session":
		guardian = "logout"
	case "command.reboot":
		guardian = "reboot"
	case "command.shutdown":
		guardian = "shutdown"
	case "command.broadcast":
		guardian = "broadcast"
		msg, _ := params["message"].(string)
		if strings.TrimSpace(msg) == "" {
			return mobileFail("广播内容 message 必填")
		}
		payload["message"] = msg
	default:
		return mobileFail("不支持的控制动作: " + action)
	}
	if reason, _ := params["reason"].(string); reason != "" {
		payload["reason"] = reason
	}
	raw, _ := json.Marshal(payload)
	cmd, err := m.st.CreateCommand(machineID, guardian, string(raw))
	if err != nil {
		return mobileFail(err.Error())
	}
	m.fw.broker.Publish("events", "command", map[string]any{"machine_id": machineID, "command": cmd})
	if _, err := m.fw.postJSON(m.fw.clientmgr+"/api/commands", map[string]any{
		"id": cmd["id"], "machine_id": machineID, "action": guardian, "payload": payload,
	}); err != nil {
		// Sync failure does not block delivery (the daemon pulls from portal-ui directly).
		_ = err
	}
	return map[string]any{
		"ok": true, "command_id": cmd["id"], "command": cmd,
		"status_query": "command.status", "request_id_hint": "command.status 支持 command_id 查询执行结果",
	}
}
