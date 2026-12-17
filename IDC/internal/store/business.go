package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"netbar-idc/protocol"
)

// This file holds three capability modules merged into IDC:
//   licensing (lic:), operations reports (stats:), and remote ops (ops:).
// All use the generic idc_kv table (JSON values), the same persistence path as themes, patches, and servers.

// ===== Licensing =====

// SaveLicense inserts or replaces a store license.
func (s *Store) SaveLicense(l protocol.LicenseRecord) error {
	l.ServerID = strings.TrimSpace(l.ServerID)
	if l.ServerID == "" {
		return fmt.Errorf("server_id 必填")
	}
	if l.Status == "" {
		l.Status = "active"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	l.UpdatedAt = now
	if old, _ := s.GetLicense(l.ServerID); old == nil {
		l.CreatedAt = now
	} else if l.CreatedAt == "" {
		l.CreatedAt = old.CreatedAt
	}
	// Sync the store name into the server record for display on the server management page.
	if l.StoreName != "" {
		if sv, _ := s.GetServer(l.ServerID); sv != nil && sv.Name == "" {
			sv.Name = l.StoreName
			_ = s.SaveServer(*sv)
		}
	}
	return s.kvPut("lic:"+normalizeID(l.ServerID), l)
}

// GetLicense reads a store's license; nil when absent.
func (s *Store) GetLicense(serverID string) (*protocol.LicenseRecord, error) {
	data, ok, err := s.kvGet("lic:" + normalizeID(serverID))
	if err != nil || !ok {
		return nil, err
	}
	var l protocol.LicenseRecord
	if json.Unmarshal(data, &l) != nil {
		return nil, fmt.Errorf("授权数据损坏: %s", serverID)
	}
	return &l, nil
}

// ListLicenses returns all store licenses (sorted by server ID).
func (s *Store) ListLicenses() ([]protocol.LicenseRecord, error) {
	items, err := s.kvList("lic:")
	if err != nil {
		return nil, err
	}
	out := make([]protocol.LicenseRecord, 0, len(items))
	for _, raw := range items {
		var l protocol.LicenseRecord
		if json.Unmarshal(raw, &l) == nil {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ServerID < out[j].ServerID })
	return out, nil
}

// DeleteLicense removes a store license (the store then fails license checks).
func (s *Store) DeleteLicense(serverID string) error {
	return s.kvDelete("lic:" + normalizeID(serverID))
}

// LicenseCheck validates status, validity window, and grace days on server startup/renewal.
// When fingerprint is set, the machine fingerprint binding is also checked.
func (s *Store) LicenseCheck(serverID, fingerprint string) protocol.LicenseCheckResult {
	res := protocol.LicenseCheckResult{ServerID: serverID, ServerTime: time.Now().UTC().Format(time.RFC3339)}
	l, _ := s.GetLicense(serverID)
	if l == nil {
		res.Reason = "未授权：请联系运营开通门店授权"
		return res
	}
	if l.Status != "active" {
		res.Reason = "授权已停用"
		return res
	}
	if l.MachineFingerprint != "" && fingerprint != "" && l.MachineFingerprint != fingerprint {
		res.Reason = "机器指纹不匹配：授权已绑定其他服务器"
		return res
	}
	if l.ValidFrom != "" {
		if from, err := ParseTimeAny(l.ValidFrom); err == nil && time.Now().Before(from) {
			res.Reason = "授权尚未生效"
			return res
		}
	}
	now := time.Now()
	until, err := ParseTimeAny(l.ValidUntil)
	if err != nil {
		res.Reason = "授权有效期配置无效"
		return res
	}
	res.Seats, res.Modules, res.ValidUntil, res.GraceDays = l.Seats, l.Modules, l.ValidUntil, l.GraceDays
	if now.Before(until) {
		res.Allowed = true
		return res
	}
	// Expired: allow through the grace period (originally meant for offline use, here treated as post-expiry grace).
	deadline := until.Add(time.Duration(l.GraceDays) * 24 * time.Hour)
	if l.GraceDays > 0 && now.Before(deadline) {
		res.Allowed = true
		res.Reason = fmt.Sprintf("授权已于 %s 过期，宽限期内（剩 %d 天），请尽快续期", l.ValidUntil, int(deadline.Sub(now).Hours()/24)+1)
		return res
	}
	res.Reason = fmt.Sprintf("授权已于 %s 过期", l.ValidUntil)
	res.Seats, res.Modules = 0, nil
	return res
}

// ParseTimeAny accepts both RFC3339 and YYYY-MM-DD timestamps.
func ParseTimeAny(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", strings.TrimSpace(s))
}

// ===== Operations reports =====

// SaveStats stores one store's daily metrics (overwrites the same store/day).
func (s *Store) SaveStats(st protocol.StoreDailyStats) error {
	st.ServerID = strings.TrimSpace(st.ServerID)
	st.Date = strings.TrimSpace(st.Date)
	if st.ServerID == "" || st.Date == "" {
		return fmt.Errorf("server_id 与 date 必填")
	}
	if _, err := time.Parse("2006-01-02", st.Date); err != nil {
		return fmt.Errorf("date 格式应为 YYYY-MM-DD")
	}
	st.ReportedAt = time.Now().UTC().Format(time.RFC3339)
	return s.kvPut("stats:"+normalizeID(st.ServerID)+":"+st.Date, st)
}

// ListStats queries daily metrics: all stores when serverID is empty; from/to (YYYY-MM-DD, optional) bound the date range.
func (s *Store) ListStats(serverID, from, to string) ([]protocol.StoreDailyStats, error) {
	prefix := "stats:"
	if serverID != "" {
		prefix += normalizeID(serverID) + ":"
	}
	items, err := s.kvList(prefix)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.StoreDailyStats, 0, len(items))
	for _, raw := range items {
		var v protocol.StoreDailyStats
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		if from != "" && v.Date < from {
			continue
		}
		if to != "" && v.Date > to {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ServerID < out[j].ServerID
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

// ReportSummary aggregates a cross-store summary over a period.
func (s *Store) ReportSummary(from, to string) (*protocol.ReportSummary, error) {
	rows, err := s.ListStats("", from, to)
	if err != nil {
		return nil, err
	}
	sum := &protocol.ReportSummary{From: from, To: to, PerStore: rows}
	stores := map[string]bool{}
	for _, r := range rows {
		stores[r.ServerID] = true
		sum.Sessions += r.Sessions
		sum.Revenue += r.Revenue
		sum.ShopRevenue += r.ShopRevenue
		sum.SeatHours += r.SeatHours
		sum.NewMembers += r.NewMembers
	}
	sum.Stores = len(stores)
	return sum, nil
}

// ===== Remote ops =====

// SaveOpsHeartbeat stores an ops heartbeat and refreshes the server's online/last-heartbeat state.
func (s *Store) SaveOpsHeartbeat(h protocol.OpsHeartbeat) error {
	h.ServerID = strings.TrimSpace(h.ServerID)
	if h.ServerID == "" {
		return fmt.Errorf("server_id 必填")
	}
	h.ReportedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.kvPut("ops:"+normalizeID(h.ServerID), h); err != nil {
		return err
	}
	if sv, _ := s.GetServer(h.ServerID); sv != nil {
		sv.Online = true
		sv.LastSync = h.ReportedAt
		return s.SaveServer(*sv)
	}
	return nil
}

// GetOpsHeartbeat reads a server's latest ops heartbeat; nil when absent.
func (s *Store) GetOpsHeartbeat(serverID string) (*protocol.OpsHeartbeat, error) {
	data, ok, err := s.kvGet("ops:" + normalizeID(serverID))
	if err != nil || !ok {
		return nil, err
	}
	var h protocol.OpsHeartbeat
	if json.Unmarshal(data, &h) != nil {
		return nil, fmt.Errorf("心跳数据损坏: %s", serverID)
	}
	return &h, nil
}

// opsOfflineAfter is the offline threshold: no heartbeat for this long means offline.
const opsOfflineAfter = 15 * time.Minute

// DeriveAlerts derives alerts from current server, license, and heartbeat data:
//
//	server offline (critical), license expiring within 7 days (warn), license expired (critical),
//	component down (critical), less than 20GB disk free (warn).
func (s *Store) DeriveAlerts() ([]protocol.OpsAlert, error) {
	now := time.Now()
	alerts := []protocol.OpsAlert{}
	add := func(serverID, level, kind, msg string) {
		alerts = append(alerts, protocol.OpsAlert{
			ServerID: serverID, Level: level, Kind: kind, Message: msg,
			At: now.UTC().Format(time.RFC3339),
		})
	}
	servers, err := s.ListServers()
	if err != nil {
		return nil, err
	}
	licenses, _ := s.ListLicenses()
	licMap := map[string]protocol.LicenseRecord{}
	for _, l := range licenses {
		licMap[l.ServerID] = l
	}
	// Also alert for licensed stores that have never come online.
	for _, l := range licenses {
		if l.Status == "active" && l.ValidUntil != "" {
			if until, err := ParseTimeAny(l.ValidUntil); err == nil {
				days := int(until.Sub(now).Hours() / 24)
				if days < 0 {
					add(l.ServerID, "critical", "license_expired", fmt.Sprintf("授权已过期（%s）", l.ValidUntil))
				} else if days <= 7 {
					add(l.ServerID, "warn", "license_expiring", fmt.Sprintf("授权将在 %d 天后到期（%s）", days+1, l.ValidUntil))
				}
			}
		}
	}
	for _, sv := range servers {
		hb, _ := s.GetOpsHeartbeat(sv.ServerID)
		if hb == nil {
			hb = &protocol.OpsHeartbeat{ReportedAt: sv.LastSync}
		}
		last, err := ParseTimeAny(hb.ReportedAt)
		if err == nil && now.Sub(last) > opsOfflineAfter {
			add(sv.ServerID, "critical", "server_offline", fmt.Sprintf("服务端已超过 %d 分钟无心跳（最后 %s）", int(now.Sub(last).Minutes()), hb.ReportedAt))
		}
		if hb.DiskFreeGB > 0 && hb.DiskFreeGB < 20 {
			add(sv.ServerID, "warn", "disk_low", fmt.Sprintf("磁盘剩余仅 %.1f GB", hb.DiskFreeGB))
		}
		for _, c := range hb.Components {
			if c.Status == "down" {
				add(sv.ServerID, "critical", "component_down", fmt.Sprintf("组件 %s 离线：%s", c.Name, c.Detail))
			}
		}
	}
	sort.Slice(alerts, func(i, j int) bool {
		rank := map[string]int{"critical": 0, "warn": 1, "info": 2}
		if rank[alerts[i].Level] == rank[alerts[j].Level] {
			return alerts[i].ServerID < alerts[j].ServerID
		}
		return rank[alerts[i].Level] < rank[alerts[j].Level]
	})
	return alerts, nil
}

// OpsPage assembles ops dashboard data (servers + heartbeats + licenses).
func (s *Store) OpsPage() (*protocol.OpsOverview, error) {
	servers, err := s.ListServers()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	alerts, err := s.DeriveAlerts()
	if err != nil {
		return nil, err
	}
	ov := &protocol.OpsOverview{
		Servers: []protocol.OpsServerStatus{}, Alerts: alerts,
		TotalN: len(servers), GeneratedAt: now.UTC().Format(time.RFC3339),
	}
	for _, sv := range servers {
		st := protocol.OpsServerStatus{ServerRecord: sv}
		if hb, _ := s.GetOpsHeartbeat(sv.ServerID); hb != nil {
			st.Health = hb
			if last, err := ParseTimeAny(hb.ReportedAt); err == nil {
				if now.Sub(last) > opsOfflineAfter {
					st.HealthStatus = "offline"
				} else {
					st.HealthStatus = "online"
					ov.OnlineN++
				}
			}
		} else {
			st.HealthStatus = "unknown"
		}
		if lic, _ := s.GetLicense(sv.ServerID); lic != nil {
			st.License = &protocol.LicenseBrief{
				Status: lic.Status, Seats: lic.Seats, ValidUntil: lic.ValidUntil, GraceDays: lic.GraceDays,
			}
			if lic.Status != "active" {
				st.HealthStatus = "license_disabled"
			} else if until, err := ParseTimeAny(lic.ValidUntil); err == nil && now.After(until) {
				if lic.GraceDays == 0 || now.After(until.Add(time.Duration(lic.GraceDays)*24*time.Hour)) {
					st.HealthStatus = "license_expired"
				}
			}
		}
		ov.Servers = append(ov.Servers, st)
	}
	return ov, nil
}
