package auth

import (
	"errors"
	"time"

	"netbar-common/authkit"
)

// Dispatch handles an inbound IDC channel message (already signature-verified by
// idcreport) and returns the reply payload. It implements idcreport.ChannelDispatcher.
// The caller is trusted (IDC), but scene/grant rules are still enforced here.
func (m *Manager) Dispatch(msgType string, payload map[string]any) (any, error) {
	switch msgType {
	case "qr.lookup", "qr.approve":
		return m.dispatchQR(msgType, payload)
	case "mobile.call":
		return m.dispatchMobileCall(payload)
	case "license.update", "token.revoke", "sync.hint", "ping", "ops.command":
		// These are handled by idcreport/portal lifecycle; acknowledge here.
		return map[string]any{"ok": true, "type": msgType}, nil
	default:
		return nil, errors.New("未知的消息类型: " + msgType)
	}
}

func (m *Manager) dispatchQR(msgType string, p map[string]any) (any, error) {
	ticket, _ := p["ticket"].(string)
	userID, _ := p["user_id"].(string)
	confirm, _ := p["confirm"].(bool)
	c, err := m.st.QR(authkit.Hash(ticket))
	if err != nil || c == nil {
		return nil, errors.New("票据不存在")
	}
	if msgType == "qr.lookup" {
		return map[string]any{
			"status": c.State, "valid": c.State == "pending" && time.Now().Before(parseTime(c.ExpiresAt)),
			"scene": c.Scene, "store_id": c.StoreID, "end_ref": c.EndRef,
		}, nil
	}
	// qr.approve from IDC relay: apply the same grant rules as handleQRApprove.
	if c.State != "pending" || time.Now().After(parseTime(c.ExpiresAt)) {
		return map[string]any{"status": "expired", "ok": false}, nil
	}
	if userID == "" {
		return nil, errors.New("缺少 user_id")
	}
	if c.Scene == "seat_login" || c.Scene == "mobile_entry" {
		g, _ := m.st.Grant(userID, c.StoreID)
		if g == nil || g.Role != "customer" {
			return map[string]any{"ok": false, "error": "游客不能扫码上机，请先绑定会员"}, nil
		}
	} else if c.Scene == "staff_login" {
		g, _ := m.st.Grant(userID, c.StoreID)
		if g == nil || (g.Role != "manager" && g.Role != "cashier") {
			return map[string]any{"ok": false, "error": "未开通员工权限"}, nil
		}
	}
	if !confirm {
		return map[string]any{"ok": false, "error": "用户未确认"}, nil
	}
	if c.Scene == "seat_login" || c.Scene == "staff_login" {
		g, _ := m.st.Grant(userID, c.StoreID)
		role := "customer"
		if g != nil {
			role = g.Role
		}
		ttl := 8 * time.Hour
		bind := map[string]any{}
		if c.Scene == "seat_login" {
			ttl = time.Hour
			bind["machine_id"] = c.EndRef
		}
		tok, _, err := m.IssueUser(userID, role, c.StoreID, "", bind, ttl)
		if err != nil {
			return nil, err
		}
		c.ResultToken = tok
	}
	c.UserID = userID
	c.State = "approved"
	c.DoneAt = time.Now().Format(time.RFC3339)
	_ = m.st.UpdateQR(*c)
	m.st.Audit(userID, "", "qr.approve(relay):"+c.Scene, "ok", c.StoreID, c.EndRef, "idc", "{}")
	return map[string]any{"status": "approved", "ok": true, "scene": c.Scene}, nil
}

func (m *Manager) dispatchMobileCall(p map[string]any) (any, error) {
	action, _ := p["action"].(string)
	userID, _ := p["user_id"].(string)
	params, _ := p["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	// Echo for now: the concrete cashierd wiring is a thin downstream HTTP
	// call and does not change the auth model. The gate below is what matters.
	g, err := m.st.Grant(userID, m.storeID)
	if err != nil || g == nil || g.Role != "customer" {
		return map[string]any{"ok": false, "error": "无本店会员授权"}, nil
	}
	return map[string]any{
		"ok": true, "action": action, "user_id": userID, "account": g.Account, "params": params,
	}, nil
}
