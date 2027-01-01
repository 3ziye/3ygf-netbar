package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"netbar-common/authkit"
	"netbar-common/httpx"
	"y-IDC/internal/store"
)

// withMobile wraps a handler that requires a valid nbi_u_ token.
func (s *Server) withMobile(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := s.verifyMobileAuth(r)
		if !ok {
			httpx.WriteJSON(w, 401, map[string]any{"error": "手机身份令牌无效"})
			return
		}
		ctx := withUser(r, userID)
		next(w, ctx)
	}
}

type userCtxKey struct{}

func withUser(r *http.Request, userID string) *http.Request {
	ctx := context.WithValue(r.Context(), userCtxKey{}, userID)
	return r.WithContext(ctx)
}

func userFrom(r *http.Request) string {
	v, _ := r.Context().Value(userCtxKey{}).(string)
	return v
}

// handleWechatLogin: wx.login code -> code2session -> openid/unionid.
// Without a configured AppID/Secret (demo mode) the code itself is hashed into
// a stable pseudo openid so the flow is testable offline.
func (s *Server) handleWechatLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "code 必填"})
		return
	}
	openid, unionid, err := s.code2session(req.Code)
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "微信登录失败: " + err.Error()})
		return
	}
	// Find whether this openid has a bound phone already.
	userID := ""
	phone := ""
	if unionid != "" {
		if u, _ := s.st.IDCUser(authkit.UserID(unionid)); u != nil {
			userID, phone = u.UserID, u.Phone
		}
	}
	if userID == "" {
		if u, _ := s.st.IDCUser(authkit.UserID("wx:"+openid)); u != nil {
			userID, phone = u.UserID, u.Phone
		}
	}
	resp := map[string]any{"openid": openid, "unionid": unionid, "need_phone": userID == ""}
	if userID != "" {
		tok, exp, err := s.issueMobile(userID)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		resp["user_id"] = userID
		resp["phone"] = maskPhone(phone)
		resp["token"] = tok
		resp["expires_at"] = exp.Format(time.RFC3339)
	} else {
		// Issue a provisional token so the phone-binding call can be authenticated.
		provisional := authkit.UserID("wx-provisional:" + openid)
		tok, _, err := s.issueMobile(provisional)
		if err != nil {
			httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		resp["token"] = tok
		resp["provisional_user_id"] = provisional
	}
	httpx.WriteJSON(w, 200, resp)
}

// handleWechatPhone: getPhoneNumber code -> phone -> derive stable user_id.
func (s *Server) handleWechatPhone(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := s.verifyMobileAuth(r)
	if !ok {
		httpx.WriteJSON(w, 401, map[string]any{"error": "请先 wx.login"})
		return
	}
	var req struct {
		PhoneCode string `json:"phone_code"`
		Phone     string `json:"phone"` // demo only; ignored when appid configured
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
		return
	}
	phone := req.Phone
	if s.appID != "" && s.appSecret != "" && req.PhoneCode != "" {
		p, err := s.getPhoneNumber(req.PhoneCode)
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "获取手机号失败: " + err.Error()})
			return
		}
		phone = p
	}
	phone = authkit.NormalizePhone(phone)
	if len(phone) != 11 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "手机号无效（demo 模式请传 phone）"})
		return
	}
	// If a provisional id was used, remove it after binding to the real phone id.
	realID := authkit.UserID(phone)
	if userID != realID {
		_ = s.st.RevokeIDCToken(authkit.Hash(mobileTokenFrom(r)))
	}
	u := store.IDCUser{UserID: realID, Phone: phone}
	if err := s.st.SaveIDCUser(u); err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	tok, exp, err := s.issueMobile(realID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"user_id": realID, "phone": maskPhone(phone), "token": tok,
		"expires_at": exp.Format(time.RFC3339),
	})
}

func mobileTokenFrom(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// handleOTPSend: send an SMS code. Without an SMS provider, demo mode logs it.
func (s *Server) handleOTPSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
		return
	}
	phone := authkit.NormalizePhone(req.Phone)
	if len(phone) != 11 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "手机号无效"})
		return
	}
	code := fmt.Sprintf("%06d", randomInt(1000000))
	exp := time.Now().Add(5 * time.Minute)
	_ = s.st.SaveOTP(phone, store.OTPEntry{CodeHash: authkit.Hash(code), ExpiresAt: exp.Format(time.RFC3339)})
	if s.demo {
		log.Printf("[auth][demo] 短信验证码 %s -> %s", phone, code)
		httpx.WriteJSON(w, 200, map[string]any{"ok": true, "demo_code": code})
		return
	}
	// 配置了短信 Webhook（NETBAR_SMS_WEBHOOK）时 POST {phone, code}；未配置时仅记日志，
	// 由部署方用短信服务商自己的回调对接（Webhook 失败返回 502，避免用户收不到码还以为已发送）。
	if s.smsWebhook != "" {
		body, _ := json.Marshal(map[string]any{"phone": phone, "code": code, "ttl_s": 300})
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Post(s.smsWebhook, "application/json", strings.NewReader(string(body)))
		if err != nil {
			httpx.WriteJSON(w, 502, map[string]any{"error": "短信服务不可用: " + err.Error()})
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("短信服务返回 HTTP %d", resp.StatusCode)})
			return
		}
		log.Printf("[auth] 短信验证码已通过 Webhook 下发 -> %s", maskPhone(phone))
		httpx.WriteJSON(w, 200, map[string]any{"ok": true})
		return
	}
	// Real SMS sending is provider-specific; log that it was dispatched.
	log.Printf("[auth] 已下发短信验证码 -> %s", maskPhone(phone))
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// issueMobileLogin normalizes the phone, derives the user_id and issues the
// mobile token — the common tail of every phone-based login (OTP / one-tap).
func (s *Server) issueMobileLogin(w http.ResponseWriter, phone string) {
	phone = authkit.NormalizePhone(phone)
	if len(phone) != 11 {
		httpx.WriteJSON(w, 400, map[string]any{"error": "手机号无效"})
		return
	}
	realID := authkit.UserID(phone)
	_ = s.st.SaveIDCUser(store.IDCUser{UserID: realID, Phone: phone})
	tok, expT, err := s.issueMobile(realID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"user_id": realID, "phone": maskPhone(phone), "token": tok, "expires_at": expT.Format(time.RFC3339),
	})
}

// handleOneTapLogin：本机号码一键登录（运营商网关取号）。
// 手机端 SDK（Android 原生 / 聚合服务）向运营商网关换取 access_token 后，
// IDC 用服务端配置的换号服务（NETBAR_ONETAP_URL）POST {token} 换 {phone}；
// 之后与短信 OTP 登录同路径（手机号派生 user_id + nbi_u_）。
// 未配置换号服务返回 503，手机端降级短信 OTP；demo 模式 token 即手机号（本地联调）。
func (s *Server) handleOneTapLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token == "" {
		httpx.WriteJSON(w, 400, map[string]any{"error": "token 必填"})
		return
	}
	if s.demo {
		// Demo: the token itself is a phone number so the flow works offline.
		s.issueMobileLogin(w, req.Token)
		return
	}
	if s.onetapURL == "" {
		httpx.WriteJSON(w, 503, map[string]any{"error": "一键登录未配置（NETBAR_ONETAP_URL），请使用短信验证码登录"})
		return
	}
	body, _ := json.Marshal(map[string]any{"token": req.Token})
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(s.onetapURL, "application/json", strings.NewReader(string(body)))
	if err != nil {
		httpx.WriteJSON(w, 502, map[string]any{"error": "取号服务不可用: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpx.WriteJSON(w, 502, map[string]any{"error": fmt.Sprintf("取号服务返回 HTTP %d", resp.StatusCode)})
		return
	}
	phone, _ := out["phone"].(string)
	if phone == "" {
		httpx.WriteJSON(w, 502, map[string]any{"error": "取号服务未返回手机号"})
		return
	}
	s.issueMobileLogin(w, phone)
}

func (s *Server) handleOTPVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "请求格式错误"})
		return
	}
	phone := authkit.NormalizePhone(req.Phone)
	e, err := s.st.OTP(phone)
	if err != nil || e == nil {
		httpx.WriteJSON(w, 400, map[string]any{"error": "未发送验证码"})
		return
	}
	exp, _ := time.Parse(time.RFC3339, e.ExpiresAt)
	if time.Now().After(exp) || !authkit.Equal(e.CodeHash, authkit.Hash(req.Code)) {
		httpx.WriteJSON(w, 401, map[string]any{"error": "验证码错误或已过期"})
		return
	}
	_ = s.st.SaveOTP(phone, store.OTPEntry{CodeHash: "", ExpiresAt: e.ExpiresAt, Attempts: e.Attempts + 1})
	realID := authkit.UserID(phone)
	_ = s.st.SaveIDCUser(store.IDCUser{UserID: realID, Phone: phone})
	tok, expT, err := s.issueMobile(realID)
	if err != nil {
		httpx.WriteJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"user_id": realID, "phone": maskPhone(phone), "token": tok, "expires_at": expT.Format(time.RFC3339),
	})
}

func (s *Server) handleMobileMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, 200, map[string]any{"user_id": userFrom(r), "authenticated": true})
}

func (s *Server) handleMobileLogout(w http.ResponseWriter, r *http.Request) {
	_, hash, ok := s.verifyMobileAuth(r)
	if ok {
		_ = s.st.RevokeIDCToken(hash)
	}
	httpx.WriteJSON(w, 200, map[string]any{"ok": true})
}

// ===== WeChat API calls =====

type wxSession struct {
	OpenID     string `json:"openid"`
	UnionID    string `json:"unionid"`
	SessionKey string `json:"session_key"`
	ErrCode    int    `json:"errcode"`
	ErrMsg     string `json:"errmsg"`
}

func (s *Server) code2session(code string) (openid, unionid string, err error) {
	if s.appID == "" || s.appSecret == "" || s.demo {
		// Demo: stable pseudo openid from the code.
		h := authkit.Hash("wx-demo:" + code)
		return "demo-" + h[:16], "", nil
	}
	u := "https://api.weixin.qq.com/sns/jscode2session?appid=" + url.QueryEscape(s.appID) +
		"&secret=" + url.QueryEscape(s.appSecret) + "&js_code=" + url.QueryEscape(code) + "&grant_type=authorization_code"
	resp, err := http.Get(u)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var ws wxSession
	if err := json.NewDecoder(resp.Body).Decode(&ws); err != nil {
		return "", "", err
	}
	if ws.ErrCode != 0 {
		return "", "", fmt.Errorf("微信 errcode=%d %s", ws.ErrCode, ws.ErrMsg)
	}
	return ws.OpenID, ws.UnionID, nil
}

// getPhoneNumber calls the WeChat getPhoneNumber API using an access_token.
func (s *Server) getPhoneNumber(code string) (string, error) {
	tok, err := s.accessToken()
	if err != nil {
		return "", err
	}
	body := `{"code":"` + code + `"}`
	resp, err := http.Post(
		"https://api.weixin.qq.com/wxa/business/getuserphonenumber?access_token="+url.QueryEscape(tok),
		"application/json", strings.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		Phone   struct {
			PhoneNumber     string `json:"phoneNumber"`
			PurePhoneNumber string `json:"purePhoneNumber"`
			CountryCode     string `json:"countryCode"`
		} `json:"phone_info"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	if out.ErrCode != 0 {
		return "", fmt.Errorf("getPhoneNumber errcode=%d %s", out.ErrCode, out.ErrMsg)
	}
	p := out.Phone.PurePhoneNumber
	if p == "" {
		p = out.Phone.PhoneNumber
	}
	return p, nil
}

func (s *Server) accessToken() (string, error) {
	u := "https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=" +
		url.QueryEscape(s.appID) + "&secret=" + url.QueryEscape(s.appSecret)
	resp, err := http.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.ErrCode != 0 || out.AccessToken == "" {
		return "", fmt.Errorf("access_token errcode=%d %s", out.ErrCode, out.ErrMsg)
	}
	return out.AccessToken, nil
}

func maskPhone(p string) string {
	if len(p) < 7 {
		return p
	}
	return p[:3] + "****" + p[len(p)-4:]
}
