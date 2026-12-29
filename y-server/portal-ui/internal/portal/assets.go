package portal

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"netbar-common/authkit"
)

// assetPrefix marks relative asset paths stored by idcd (e.g.
// "spider-assets/17yoo/assets/云游戏/17637.jpg"). Only paths with this prefix
// are image assets; glyph-style icon names (fire/game/...) are left untouched.
const assetPrefix = "spider-assets/"

// HTTPClient returns the portal's shared HTTP client so handlers can reuse its
// connection pool (e.g. the /api/assets image proxy).
func (p *Portal) HTTPClient() *http.Client {
	return p.httpClient
}

// RewriteBootAssets rewrites every relative asset path in the bootstrap
// response's image fields into an absolute URL served by portal-ui's /api/assets
// proxy: http://<host>/api/assets/<escaped-relative-path>. Non-asset values
// (glyph names, http(s) URLs, empty strings) are kept as-is. Launch fields such
// as Target and GameURL are never touched.
func RewriteBootAssets(resp *BootResponse, host string) {
	if resp == nil || host == "" {
		return
	}
	base := "http://" + host + "/api/assets/"
	fix := func(e *MenuEntry) {
		e.Icon = rewriteAssetURL(e.Icon, base)
		for i := range e.Screenshots {
			e.Screenshots[i] = rewriteAssetURL(e.Screenshots[i], base)
		}
	}
	for i := range resp.Games {
		fix(&resp.Games[i])
	}
	for i := range resp.Menu {
		fix(&resp.Menu[i])
	}
	for _, list := range resp.Categories {
		// The slice header is a copy, but its elements share the backing array
		// with resp.Categories' entry, so editing list[i] updates the map value.
		for i := range list {
			fix(&list[i])
		}
	}
	for i := range resp.UpdateList {
		fix(&resp.UpdateList[i])
	}
}

// SignBootAssetURLs appends short-lived HMAC signatures to rewritten /api/assets/
// URLs so browsers (<img> cannot send headers) can fetch images through the
// protected proxy. Unsigned URLs are left untouched.
func SignBootAssetURLs(resp *BootResponse, secret string) {
	if resp == nil || secret == "" {
		return
	}
	ts := time.Now().Unix()
	tsStr := strconv.FormatInt(ts, 10)
	const actor = "portal-assets"
	sign := func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			return s
		}
		const marker = "/api/assets/"
		escaped := u.EscapedPath()
		i := strings.Index(escaped, marker)
		if i < 0 {
			return s
		}
		rel := escaped[i+len(marker):]
		q := u.Query()
		q.Set("ts", tsStr)
		q.Set("machine_id", actor)
		q.Set("sig", authkit.MachineSign(secret, "assets:"+rel, actor, ts))
		u.RawQuery = q.Encode()
		return u.String()
	}
	fix := func(e *MenuEntry) {
		e.Icon = sign(e.Icon)
		for i := range e.Screenshots {
			e.Screenshots[i] = sign(e.Screenshots[i])
		}
	}
	for i := range resp.Games {
		fix(&resp.Games[i])
	}
	for i := range resp.Menu {
		fix(&resp.Menu[i])
	}
	for _, list := range resp.Categories {
		for i := range list {
			fix(&list[i])
		}
	}
	for i := range resp.UpdateList {
		fix(&resp.UpdateList[i])
	}
}

// rewriteAssetURL turns a relative "spider-assets/..." path into an absolute
// proxy URL, escaping each path segment so non-ASCII directory names (Chinese)
// survive the browser round trip. Anything else is returned unchanged.
func rewriteAssetURL(value, base string) string {
	if !strings.HasPrefix(value, assetPrefix) {
		return value
	}
	segments := strings.Split(value, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return base + strings.Join(segments, "/")
}
