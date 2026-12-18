package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读取 fixture %s: %v", name, err)
	}
	return string(b)
}

func TestFindRepoRoot(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "go.work"), []byte("go 1.26.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(tmp, "IDC", "cmd", "idcspider")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findRepoRoot(nested)
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	if got != tmp {
		t.Fatalf("findRepoRoot = %q, want %q", got, tmp)
	}
}

func TestParse4399List(t *testing.T) {
	items := parse4399List(fixture(t, "4399_list.html"), "动作")
	if len(items) != 3 {
		t.Fatalf("解析到 %d 条，want 3", len(items))
	}
	wantIDs := []string{"205551", "300001", "400001"}
	wantNames := []string{"测试动作游戏", "射击小游戏", "益智小游戏"}
	for i, it := range items {
		if it.ID != wantIDs[i] || it.Name != wantNames[i] {
			t.Errorf("items[%d] = (%s,%s), want (%s,%s)", i, it.ID, it.Name, wantIDs[i], wantNames[i])
		}
		if it.Category != "动作" {
			t.Errorf("items[%d].Category = %q", i, it.Category)
		}
	}
	if !strings.HasPrefix(items[0].ThumbURL, "https://img.5054399.com/") {
		t.Errorf("ThumbURL = %q", items[0].ThumbURL)
	}
	if items[2].ThumbURL != "" {
		t.Errorf("无图条目 ThumbURL = %q", items[2].ThumbURL)
	}
}

func TestParse4399Detail(t *testing.T) {
	it := gameItem{ID: "205551", Name: "旧名称", Category: "动作"}
	parse4399Detail(fixture(t, "4399_detail.html"), &it)
	if it.Name != "测试动作游戏正式版" {
		t.Errorf("Name = %q", it.Name)
	}
	if !strings.Contains(it.Intro, "点击开始即可游玩") || strings.Contains(it.Intro, "<b>") {
		t.Errorf("Intro = %q", it.Intro)
	}
	if it.GameFile != "https://www.4399.com/flash/game/205551.swf" || !it.IsFlash {
		t.Errorf("GameFile = %q, IsFlash = %v", it.GameFile, it.IsFlash)
	}
	if it.GameSize != "69.07MB" {
		t.Errorf("GameSize = %q", it.GameSize)
	}
	if !strings.Contains(it.CoverURL, "/upload_pic/") || !strings.HasSuffix(it.CoverURL, "big.jpg") {
		t.Errorf("CoverURL = %q", it.CoverURL)
	}
	if !strings.Contains(it.Keywords, "Flash") {
		t.Errorf("Keywords = %q", it.Keywords)
	}
	if !contains(it.Tags, "Flash") || !contains(it.Tags, "69.07MB") {
		t.Errorf("Tags = %v", it.Tags)
	}
}

func TestParse17yooList(t *testing.T) {
	items := parse17yooList(fixture(t, "17yoo_list.html"))
	if len(items) != 3 {
		t.Fatalf("解析到 %d 条（应去重），want 3", len(items))
	}
	if items[0].ID != "3681" || items[0].Name != "宠物连连看" {
		t.Errorf("items[0] = (%s,%s)", items[0].ID, items[0].Name)
	}
	if !strings.Contains(items[0].ThumbURL, "/a/1.jpg") {
		t.Errorf("items[0].ThumbURL = %q", items[0].ThumbURL)
	}
	if !strings.HasPrefix(items[1].ThumbURL, "https://static.17yoo.cn/") {
		t.Errorf("相对协议头未补全: %q", items[1].ThumbURL)
	}
	if items[2].Name != "无图游戏" || items[2].ThumbURL != "" {
		t.Errorf("items[2] = (%s,%q)", items[2].Name, items[2].ThumbURL)
	}
}

func TestParse17yooDetail(t *testing.T) {
	d := parse17yooDetail(fixture(t, "17yoo_detail.html"))
	if d.Name != "宠物连连看" {
		t.Errorf("Name = %q", d.Name)
	}
	if !strings.HasSuffix(d.Icon, "/a/icon.jpg") {
		t.Errorf("Icon = %q", d.Icon)
	}
	if !strings.Contains(d.Description, "经典休闲消除游戏") {
		t.Errorf("Description = %q", d.Description)
	}
	if d.Category != "休闲" {
		t.Errorf("Category = %q", d.Category)
	}
	wantTags := []string{"经典", "女生喜欢", "消除", "益智", "休闲"}
	if len(d.Tags) != len(wantTags) {
		t.Fatalf("Tags = %v", d.Tags)
	}
	for _, tag := range wantTags {
		if !contains(d.Tags, tag) {
			t.Errorf("Tags 缺少 %q: %v", tag, d.Tags)
		}
	}
	if !contains(d.Screenshots, "https://static.17yoo.cn/h5_game/a/cover.jpg") ||
		!contains(d.Screenshots, "https://static.17yoo.cn/h5_game/a/shot.jpg") {
		t.Errorf("Screenshots = %v", d.Screenshots)
	}
	if !strings.Contains(d.LaunchArgs, "cid=2A318B5E") ||
		!strings.Contains(d.LaunchArgs, "pid=PIDpSQkF1hkH") ||
		!strings.Contains(d.LaunchArgs, "platform=17yoo") {
		t.Errorf("LaunchArgs = %q", d.LaunchArgs)
	}
}

func TestBuild4399Tags(t *testing.T) {
	it := gameItem{Category: "动作", IsFlash: true, GameSize: "69.07MB"}
	tags := build4399Tags(&it)
	if len(tags) != 3 || tags[0] != "动作" || tags[1] != "Flash" || tags[2] != "69.07MB" {
		t.Fatalf("tags = %v", tags)
	}
	it = gameItem{Category: "休闲", GameFile: "https://example.com/game.swf"}
	if tags = build4399Tags(&it); !contains(tags, "在线游戏") {
		t.Errorf("非 Flash 应标记在线游戏: %v", tags)
	}
}

func TestGameResourceSerialization(t *testing.T) {
	g := GameResource{
		Code: "GAME-17YOO3681", Name: "宠物连连看", Icon: "assets/休闲/3681.jpg",
		Tags: []string{"休闲", "消除"}, Screenshots: []string{"assets/休闲/3681-1.jpg"},
		Description: "介绍", LaunchType: "url", Target: "https://www.17yoo.cn/detail/3681",
		LaunchArgs: "cid=2A318B5E", Category: "休闲", Version: "1", Developer: "17yoo",
		Size: "1MB", Requirements: "网页游戏，浏览器直接运行", Source: "17yoo",
		SourceURL: "https://www.17yoo.cn/detail/3681",
	}
	b, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	keys := []string{"code", "name", "icon", "tags", "screenshots", "description", "launch_type",
		"target", "launch_args", "category", "version", "developer", "size", "requirements", "source", "source_url"}
	if len(m) != len(keys) {
		t.Fatalf("字段数 = %d, want %d: %v", len(m), len(keys), m)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Errorf("缺少字段 %q", k)
		}
	}
	if _, ok := m["tags"].([]any); !ok {
		t.Errorf("tags 不是数组: %T", m["tags"])
	}
	if _, ok := m["screenshots"].([]any); !ok {
		t.Errorf("screenshots 不是数组: %T", m["screenshots"])
	}
}

func TestBuildResourceOffline(t *testing.T) {
	it := gameItem{
		ID: "3681", Name: "宠物连连看", Category: "休闲", DetailURL: "https://www.17yoo.cn/detail/3681",
		Tags: []string{"休闲"}, LaunchArgs: "platform=17yoo", Source: "17yoo", Developer: "17yoo",
	}
	res := buildResource(&it, t.TempDir())
	if res.Code != "GAME-17YOO3681" || res.LaunchType != "url" || res.Target != it.DetailURL {
		t.Errorf("resource = %+v", res)
	}
	if res.Source != "17yoo" || res.SourceURL != it.DetailURL || res.Version != "1" {
		t.Errorf("resource = %+v", res)
	}
	if res.Tags == nil || res.Screenshots == nil {
		t.Errorf("tags/screenshots 应为非 nil 空数组")
	}
}

func TestAssetRef(t *testing.T) {
	tmp := t.TempDir()
	rel := path.Join("assets", "休闲", "3681.jpg")
	full := filepath.Join(tmp, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := assetRef(rel, tmp); got != rel {
		t.Errorf("assetRef = %q, want %q", got, rel)
	}
	if got := assetRef("assets/missing.jpg", tmp); got != "" {
		t.Errorf("assetRef 下载失败必须返回空字符串，got %q", got)
	}
	if got := assetRef("", tmp); got != "" {
		t.Errorf("assetRef 空引用必须返回空字符串，got %q", got)
	}
}

func TestParse17yooDetailProps(t *testing.T) {
	d := parse17yooDetail(fixture(t, "17yoo_detail_props.html"))
	if d.Name != "测试游戏" || d.Category != "休闲" {
		t.Errorf("Name/Category = %q/%q", d.Name, d.Category)
	}
	if !strings.HasSuffix(d.Icon, "/h5_game/t/icon.gif") {
		t.Errorf("Icon 应取当前游戏 gif: %q", d.Icon)
	}
	want := []string{
		"/h5_game/t/cover.png", "/h5_game/t/shot1.png", "/h5_game/t/shot2.gif",
		"/h5_game/t/props-cover.png", "/h5_game/t/props-shot1.png", "/h5_game/t/props-shot2.gif",
	}
	for _, suffix := range want {
		if !containsWithSuffix(d.Screenshots, suffix) {
			t.Errorf("Screenshots 缺少 %q: %v", suffix, d.Screenshots)
		}
	}
	for _, u := range d.Screenshots {
		if strings.Contains(u, "rec-") {
			t.Errorf("推荐游戏图片混入当前游戏: %v", d.Screenshots)
		}
	}
	if len(d.Screenshots) != 9 {
		t.Errorf("去重后应有 9 张（含 JSON-LD 兜底与重复 props-shot1），got %d: %v", len(d.Screenshots), d.Screenshots)
	}
	if countSuffix(d.Screenshots, "props-shot1.png") != 1 {
		t.Errorf("重复图片未去重: %v", d.Screenshots)
	}
	if !strings.Contains(d.LaunchArgs, "cid=CIDX") || !strings.Contains(d.LaunchArgs, "pid=PIDX") {
		t.Errorf("LaunchArgs = %q", d.LaunchArgs)
	}
}

func TestExtract17yooImagesFallback(t *testing.T) {
	// No canonical id / title match: fall back to all static images on the page.
	doc := `<html><head><title>Other</title></head><body>
	<img src="https://static.17yoo.cn/a.png"><img src="//static.17yoo.cn/b.gif">
	<img src="https://static.17yoo.cn/a.png"></body></html>`
	icon, imgs, matched := extract17yooImages(doc)
	if matched {
		t.Error("无当前游戏块时不应标记为 matched")
	}
	if !strings.HasSuffix(icon, "b.gif") {
		t.Errorf("fallback 应 gif 优先，icon = %q", icon)
	}
	if len(imgs) != 2 {
		t.Errorf("fallback 应去重，imgs = %v", imgs)
	}
}

func containsWithSuffix(list []string, suffix string) bool {
	return countSuffix(list, suffix) > 0
}

func countSuffix(list []string, suffix string) int {
	n := 0
	for _, v := range list {
		if strings.HasSuffix(v, suffix) {
			n++
		}
	}
	return n
}

func TestAssetExt(t *testing.T) {
	cases := []struct {
		name, rawURL, contentType, want string
	}{
		{"gif content type", "https://x.test/icon", "image/gif", ".gif"},
		{"png content type", "https://x.test/icon.noext", "image/png; charset=utf-8", ".png"},
		{"webp content type", "https://x.test/i", "image/webp", ".webp"},
		{"jpeg content type", "https://x.test/i", "image/jpeg", ".jpg"},
		{"url path fallback", "https://x.test/a/b.GIF", "application/octet-stream", ".gif"},
		{"url path jpeg", "https://x.test/a/b.jpeg", "", ".jpeg"},
		{"unknown", "https://x.test/a/b.bin", "text/html", ".jpg"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := assetExt(c.rawURL, c.contentType); got != c.want {
				t.Errorf("assetExt(%q,%q) = %q, want %q", c.rawURL, c.contentType, got, c.want)
			}
		})
	}
}

func TestSaveAssetPreservesExtension(t *testing.T) {
	gif := append([]byte("GIF89a"), make([]byte, 120)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/gif")
		_, _ = w.Write(gif)
	}))
	defer srv.Close()

	base := filepath.Join(t.TempDir(), "icon")
	saved, err := saveAsset(srv.URL+"/icon-noext", base)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(saved, ".gif") {
		t.Errorf("无扩展名 URL 应按 Content-Type 写 .gif: %q", saved)
	}
	if b, err := os.ReadFile(saved); err != nil || len(b) != len(gif) {
		t.Errorf("写入内容不符: len=%d err=%v", len(b), err)
	}

	// Content-Type wins over a misleading URL extension.
	base2 := filepath.Join(t.TempDir(), "misleading")
	saved2, err := saveAsset(srv.URL+"/fake.png", base2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(saved2, ".gif") {
		t.Errorf("Content-Type 应优先，got %q", saved2)
	}
}

func TestBuildResourceLocalOnly(t *testing.T) {
	gif := append([]byte("GIF89a"), make([]byte, 120)...)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 120)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/icon":
			w.Header().Set("Content-Type", "image/gif")
			_, _ = w.Write(gif)
		case "/shot":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	it := gameItem{
		ID: "1234", Name: "测试", Category: "休闲", Source: "17yoo",
		DetailURL: "https://www.17yoo.cn/detail/1234",
		ThumbURL:  srv.URL + "/icon",
		ScreenshotURLs: []string{
			srv.URL + "/missing.png", // 404: must be dropped
			srv.URL + "/shot",        // ok
			srv.URL + "/icon",        // same as thumb: deduplicated
		},
	}
	res := buildResource(&it, root)
	if res.Icon != "assets/休闲/1234.gif" {
		t.Errorf("Icon = %q", res.Icon)
	}
	if len(res.Screenshots) != 1 || res.Screenshots[0] != "assets/休闲/1234-2.png" {
		t.Errorf("Screenshots = %v", res.Screenshots)
	}
	// No external image URL anywhere in the image fields.
	for _, u := range append([]string{res.Icon}, res.Screenshots...) {
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			t.Errorf("图片字段出现外链: %q", u)
		}
	}
	// Launch/target fields keep their external URLs by design.
	if res.Target != it.DetailURL || res.SourceURL != it.DetailURL {
		t.Errorf("启动地址应保留外链: target=%q source_url=%q", res.Target, res.SourceURL)
	}
	if _, err := os.Stat(filepath.Join(root, "spider", "17yoo", filepath.FromSlash(res.Icon))); err != nil {
		t.Errorf("图标文件未落盘: %v", err)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestRunImportOffline(t *testing.T) {
	type captured struct {
		values map[string][]string
	}
	got := make(chan captured, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
		}
		got <- captured{values: r.MultipartForm.Value}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	root := t.TempDir()
	dataRoot := filepath.Join(root, "data")
	sourceDir := filepath.Join(dataRoot, "spider", "17yoo")
	if err := os.MkdirAll(filepath.Join(sourceDir, "assets", "休闲"), 0o755); err != nil {
		t.Fatal(err)
	}
	assetName := filepath.Join(sourceDir, "assets", "休闲", "3681.jpg")
	if err := os.WriteFile(assetName, []byte("fake-image-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	games := []GameResource{{
		Code: "GAME-17YOO3681", Name: "宠物连连看",
		Icon: "assets/休闲/3681.jpg", Tags: []string{"休闲", "消除"},
		Screenshots: []string{}, Description: "介绍", LaunchType: "url",
		Target: "https://www.17yoo.cn/detail/3681", Category: "休闲",
		Version: "1", Developer: "17yoo", Source: "17yoo", SourceURL: "https://www.17yoo.cn/detail/3681",
	}}
	b, err := json.Marshal(games)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "games.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	s := &spider{idcBase: srv.URL, client: srv.Client()}
	if err := runImport(root, dataRoot, s); err != nil {
		t.Fatalf("runImport: %v", err)
	}
	copied := filepath.Join(root, "IDC", "output", "spider-assets", "17yoo", "assets", "休闲", "3681.jpg")
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("素材未复制: %v", err)
	}
	select {
	case c := <-got:
		check := func(k, want string) {
			if gotVal := firstValue(c.values, k); gotVal != want {
				t.Errorf("字段 %s = %q, want %q", k, gotVal, want)
			}
		}
		check("code", "GAME-17YOO3681")
		check("kind", "game")
		check("launch_type", "url")
		check("name", "宠物连连看")
		check("icon", path.Join("spider-assets", "17yoo", "assets", "休闲", "3681.jpg"))
		if len(c.values["tags"]) != 2 {
			t.Errorf("tags = %v", c.values["tags"])
		}
	case <-time.After(time.Second):
		t.Fatal("未收到 POST 请求")
	}
}

func firstValue(m map[string][]string, key string) string {
	if v := m[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// TestParse4399ListMergedAppendsOrder guards against the slice-header copy bug:
// crawl4399 passes a shared order slice; appends inside the parser must be visible
// to the caller, otherwise the crawl silently yields 0 games.
func TestParse4399ListMergedAppendsOrder(t *testing.T) {
	html, err := os.ReadFile("testdata/4399_list.html")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	byID := map[string]gameItem{}
	order := []string{}
	got := parse4399ListMerged(string(html), "动作", byID, &order)
	if len(got) == 0 || len(order) != len(got) {
		t.Fatalf("merged parse returned %d items / %d order entries", len(got), len(order))
	}
}
