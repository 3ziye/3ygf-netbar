package main

import (
	"encoding/json"
	"net/http"

	"netbar-common/httpx"
	"netbar-idc/internal/store"
	"netbar-idc/protocol"
)

// handleResourcesByCode looks up all versions sharing a stable resource code.
func handleResourcesByCode(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	list := st.ResourcesByCode(code)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"code": code, "resources": list, "count": len(list),
	})
}

// handleCodeAudits lists code create/change/import history, newest first.
func handleCodeAudits(w http.ResponseWriter, r *http.Request) {
	list, err := st.CodeAudits(r.URL.Query().Get("code"))
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"audits": list, "count": len(list)})
}

// handleBulkImport registers URL-based resources with explicit codes in one batch.
// File-backed resources cannot be imported this way (the bytes must be uploaded).
func handleBulkImport(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var body struct {
		Overwrite bool `json:"overwrite"`
		Resources []struct {
			Code        string `json:"code"`
			Kind        string `json:"kind"`
			Name        string `json:"name"`
			Version     string `json:"version"`
			Lang        string `json:"lang"`
			Category    string `json:"category"`
			Target      string `json:"target"`
			LaunchType  string `json:"launch_type"`
			Description string `json:"description"`
		} `json:"resources"`
		Operator string `json:"operator"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	operator := body.Operator
	if operator == "" {
		operator = "admin"
	}
	created, skipped, details := 0, 0, []map[string]any{}
	for i, item := range body.Resources {
		code, err := protocol.NormalizeCode(item.Code)
		if err != nil || code == "" {
			skipped++
			details = append(details, map[string]any{"index": i, "code": item.Code, "error": "资源编号非法或为空"})
			continue
		}
		kind := protocol.ResourceKind(item.Kind)
		switch kind {
		case protocol.KindGame, protocol.KindApp, protocol.KindMovie,
			protocol.KindSkin, protocol.KindI18n, protocol.KindOEM, protocol.KindLayout:
		default:
			skipped++
			details = append(details, map[string]any{"index": i, "code": code, "error": "kind 不支持"})
			continue
		}
		if item.Name == "" {
			skipped++
			details = append(details, map[string]any{"index": i, "code": code, "error": "name 必填"})
			continue
		}
		if item.LaunchType != string(protocol.LaunchURL) || item.Target == "" {
			skipped++
			details = append(details, map[string]any{"index": i, "code": code,
				"error": "批量导入仅支持 launch_type=url 且 target 非空；文件资源请用 POST /api/resources 上传"})
			continue
		}
		if existing := st.ResourcesByCode(code); len(existing) > 0 && !body.Overwrite {
			skipped++
			details = append(details, map[string]any{"index": i, "code": code, "error": "code 已存在"})
			continue
		}
		version := item.Version
		if version == "" {
			version = "1"
		}
		res, err := st.AddURL(kind, item.Name, item.Target, version, store.Meta{
			Code: code, Category: item.Category,
			LaunchType: protocol.LaunchURL, Target: item.Target, Description: item.Description,
		})
		if err != nil {
			skipped++
			details = append(details, map[string]any{"index": i, "code": code, "error": err.Error()})
			continue
		}
		if err := st.RecordCodeAudit(store.CodeAudit{
			Code: code, Action: "bulk_import", ResourceID: res.ID, Name: res.Name, Operator: operator,
		}); err != nil {
			details = append(details, map[string]any{"index": i, "code": code, "audit_error": err.Error()})
		}
		created++
		details = append(details, map[string]any{"index": i, "code": code, "id": res.ID, "ok": true})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok": true, "created": created, "skipped": skipped, "details": details,
	})
}
