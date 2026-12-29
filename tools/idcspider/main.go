// idcspider: mini-game crawler for 4399 and 17yoo (yiqiyoo).
//
// Crawl mode (default, local only — never talks to idcd):
//  1. Find the monorepo root by walking up from cwd until go.work is found.
//  2. Discover all categories (4399 /flash/ index; 17yoo homepage category links),
//     fetch every list page, then detail pages for each game. -pages 0 = all
//     pages, -limit 0 = unlimited; both default to 0 (full crawl).
//  3. Download exactly two images per game into tools/spider/<source>/assets/<category>/:
//     <id>.<ext> (icon) and <id>-cover.<ext> (cover). 17yoo games missing either
//     image are dropped (they are not written to games.json).
//  4. Write tools/spider/<source>/games.json (unified GameResource format) and
//     tools/spider/index.json (manifest). A source that yields nothing keeps its
//     previous games.json instead of being overwritten with an empty list.
//
// Import mode (-import, syncs to idcd):
//  1. Read tools/spider/*/games.json.
//  2. Hard-link (or copy) local assets to y-IDC/output/spider-assets/<source>/....
//  3. POST each game to idcd /api/resources as multipart, keyed by a stable code
//     so repeated imports update the same entry instead of creating duplicates.
//
// Politeness: every external request (pages and assets) shares one client and
// one interval (-sleep); a failed request is retried once. Only public page
// metadata and images are fetched, for menu demos and ops config.
// Use scripts/spider.sh {crawl|import|sync} instead of calling this directly.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// GameResource is the unified on-disk / API resource format for one game.
// games.json is a JSON array of these objects.
type GameResource struct {
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Icon         string   `json:"icon"`
	Tags         []string `json:"tags"`
	Screenshots  []string `json:"screenshots"`
	Description  string   `json:"description"`
	LaunchType   string   `json:"launch_type"`
	Target       string   `json:"target"`
	LaunchArgs   string   `json:"launch_args"`
	Category     string   `json:"category"`
	Version      string   `json:"version"`
	Developer    string   `json:"developer"`
	Size         string   `json:"size"`
	Requirements string   `json:"requirements"`
	Source       string   `json:"source"`
	SourceURL    string   `json:"source_url"`
}

// gameItem is the intermediate representation produced by the source parsers.
type gameItem struct {
	ID          string
	Name        string
	Category    string
	ThumbURL    string
	CoverURL    string
	Intro       string
	GameFile    string
	GameSize    string
	IsFlash     bool
	Keywords    string
	DetailURL   string
	Tags        []string // populated by 17yoo (genre); derived for 4399
	LaunchArgs  string   // platform launch parameters
	Developer   string
	Description string
	Source      string // "4399" or "17yoo"
}

type catPair struct {
	id   int
	name string
}

type spider struct {
	idcBase    string
	adminUser  string
	adminPass  string
	adminToken string
	sleep      time.Duration
	client     *http.Client
	workers    int // concurrent detail/asset workers; 0 = runtime.NumCPU()
}

// loginIDC obtains an admin session token for /api/resources upload.
func (s *spider) loginIDC() error {
	if s.adminToken != "" {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"username": s.adminUser, "password": s.adminPass})
	req, err := http.NewRequest(http.MethodPost, s.idcBase+"/api/login", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var out struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || !out.OK || out.Token == "" {
		return fmt.Errorf("IDC 登录失败: %s", out.Error)
	}
	s.adminToken = out.Token
	return nil
}

// ---------- regexes: 4399 (kept from the original crawler) ----------
var (
	reTextEntry = regexp.MustCompile(`<a class="tex"[^>]*href="/flash/(\d+)\.htm"[^>]*>([^<]+)</a>`)
	reImgEntry  = regexp.MustCompile(`<a class="img"[^>]*href="/flash/(\d+)\.htm"[^>]*><img[^>]*(?:lz_src|src)="([^"]+)"[^>]*alt="([^"]*)"`)
	reSmall     = regexp.MustCompile(`class="totalsmall"[^>]*>.*?<a href="/flash/(\d+)\.htm"[^>]*>([^<]+)</a>`)
	reTitle     = regexp.MustCompile(`game_title\s*=\s*"([^"]+)"`)
	reIntro     = regexp.MustCompile(`介绍：</STRONG>(.*?)</font>`)
	reIntro2    = regexp.MustCompile(`introduce">[^>]*介绍：\s*(.*?)</`)
	reTagStrip  = regexp.MustCompile(`<[^>]+>`)
	reGamePath  = regexp.MustCompile(`_strGamePath\s*=\s*"([^"]+)"`)
	reImg4399   = regexp.MustCompile(`(?:lz_src|src)="(//[^"]*\.5054399\.com/[^"]+\.(?:jpg|png))"`)
	reSize      = regexp.MustCompile(`游戏文件[^（]*[（(]([0-9.]+\s*[KMGkmg]+[Bb])`)
	reKeywords  = regexp.MustCompile(`name="keywords"\s+content="([^"]+)"`)
	reSpace     = regexp.MustCompile(`\s+`)
	reCat4399   = regexp.MustCompile(`<a\s+href="/flash_fl/(\d+)_1\.htm"[^>]*>(.*?)</a>`)
)

// ---------- regexes: 17yoo ----------
var (
	// A list card is <a ... href="/detail/<id>" ...> ... <img src="..."> ... </a>.
	reDetailCard = regexp.MustCompile(`(?s)<a\b([^>]*href="/detail/(\d+)"[^>]*)>(.*?)</a>`)
	reTitleAttr  = regexp.MustCompile(`title="([^"]*)"`)
	reImgsrc     = regexp.MustCompile(`(?s)<img\b[^>]*\bsrc="([^"]+)"`)
	// JSON-LD blocks embedded by the site; the first one is an ItemPage.
	reJSONLD     = regexp.MustCompile(`(?s)<script[^>]*application/ld\+json[^>]*>(.*?)</script>`)
	reJSConstant = regexp.MustCompile(`(?s)id="js-constant"[^>]*>(.*?)</script>`)
	reJSONObject = regexp.MustCompile(`\{[^{}]*\}`)
	reMetaDesc   = regexp.MustCompile(`(?s)<meta\s+name="description"\s+content="([^"]*)"`)
	rePageTitle  = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	// Next.js/Astro payloads on a 17yoo detail page. The current game's data is
	// embedded both in props="..." attributes (RSC) and in a #js-detailGame div,
	// HTML-escaped. Recommendations share the same fields, so the current game
	// must be located by id/name before its images are used.
	rePropsAttr     = regexp.MustCompile(`(?s)\bprops="([^"]*)"`)
	reDetailGameDiv = regexp.MustCompile(`(?s)id="js-detailGame"[^>]*>(.*?)</div>`)
	reCanonical17   = regexp.MustCompile(`(?s)<link[^>]*rel="canonical"[^>]*href="[^"]*?/detail/(\d+)"`)
	reStaticImg17   = regexp.MustCompile(`(?:https?:)?//static\.17yoo\.cn/[^\s"'<>\\]+?\.(?:png|jpg|jpeg|gif|webp)`)
	reAnchorTag     = regexp.MustCompile(`(?s)<a\b([^>]*)>`)
	reHrefAttr      = regexp.MustCompile(`href="([^"]+)"`)
	reCat17         = regexp.MustCompile(`href="/category/(\d+)"`)
)

// Full-crawl safety caps. 0 for -pages means "all"; these caps only stop an
// infinite loop if a site keeps returning the same or empty page forever.
const (
	maxAuto4399Pages      = 200
	max17yooCategoryPages = 1000 // 微信小游戏分类实测 286 页；上限只防翻页死循环
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

func main() {
	idc := flag.String("idc", "http://127.0.0.1:21000", "idcd 服务地址（仅 -import 使用）")
	adminUser := flag.String("admin-user", "admin", "IDC 管理员账号（仅 -import / -import-csv 使用）")
	adminPass := flag.String("admin-pass", "admin123", "IDC 管理员口令（可用 NETBAR_ADMIN_PASS 覆盖）")
	cats := flag.String("cats", "auto", "4399 分类：auto=自动发现全部分类；或 catID:中文名，逗号分隔")
	pages := flag.Int("pages", 0, "每个数据源的列表页上限；0=全部（4399 自动翻到无新内容；17yoo 每个分类全部页）")
	limit := flag.Int("limit", 0, "每个数据源（4399 为每个分类）最多入库条数；0=不限")
	out := flag.String("out", "", "数据根目录（默认 <仓库根>/tools，其下 spider/ 存放抓取结果）")
	sources := flag.String("source", "4399,17yoo", "要抓取的数据源，逗号分隔：4399、17yoo")
	sleepMs := flag.Int("sleep", 400, "每个 worker 的相邻请求间隔毫秒（礼貌限速，页面与素材共用）")
	timeout := flag.Int("timeout", 15, "单个请求超时秒数")
	workers := flag.Int("workers", 0, "并发抓取的 worker 数；0=CPU 核数（默认）")
	doImport := flag.Bool("import", false, "导入模式：读取 tools/spider/*/games.json，链接素材并上传 idcd")
	importCSV := flag.String("import-csv", "", "按 CSV 清单（如 docs/GAME-LIST.csv）把全部字段上传到 idcd；不抓取")
	repair := flag.Bool("repair", false, "修复模式：只重抓 17yoo games.json 中素材缺失/0 字节的游戏")
	flag.Parse()

	if err := validateOptions(*pages, *limit, *sleepMs, *timeout, *workers); err != nil {
		log.Fatalf("[idcspider] 参数错误: %v", err)
	}
	root, err := findRepoRoot(".")
	if err != nil {
		log.Fatalf("[idcspider] %v", err)
	}
	dataRoot := *out
	if dataRoot == "" {
		dataRoot = filepath.Join(root, "tools")
	}
	dataRoot, err = filepath.Abs(dataRoot)
	if err != nil {
		log.Fatalf("[idcspider] -out 路径错误: %v", err)
	}

	if *workers == 0 {
		*workers = runtime.NumCPU()
	}

	pass := *adminPass
	if env := os.Getenv("NETBAR_ADMIN_PASS"); env != "" {
		pass = env
	}
	s := &spider{
		idcBase:   strings.TrimRight(*idc, "/"),
		adminUser: *adminUser,
		adminPass: pass,
		sleep:     time.Duration(*sleepMs) * time.Millisecond,
		client:    &http.Client{Timeout: time.Duration(*timeout) * time.Second},
		workers:   *workers,
	}

	if *importCSV != "" || *doImport {
		if err := s.loginIDC(); err != nil {
			log.Fatalf("[idcspider] %v", err)
		}
	}

	if *importCSV != "" {
		if err := runImportCSV(root, *importCSV, s); err != nil {
			log.Fatalf("[idcspider] CSV 导入失败: %v", err)
		}
		return
	}

	if *doImport {
		if err := runImport(root, dataRoot, s); err != nil {
			log.Fatalf("[idcspider] 导入失败: %v", err)
		}
		return
	}

	if *repair {
		if err := repair17yoo(s, dataRoot); err != nil {
			log.Fatalf("[idcspider] 修复失败: %v", err)
		}
		return
	}

	srcList, err := parseSources(*sources)
	if err != nil {
		log.Fatalf("[idcspider] -source 参数错误: %v", err)
	}
	catList := []catPair{}
	if containsString(srcList, "4399") {
		if strings.EqualFold(strings.TrimSpace(*cats), "auto") || strings.TrimSpace(*cats) == "" {
			catList = discover4399Cats(s)
			if len(catList) == 0 {
				catList, _ = parseCats("2:动作,4:射击,5:益智,12:休闲,3:体育,6:冒险")
			}
		} else {
			catList, err = parseCats(*cats)
			if err != nil {
				log.Fatalf("[idcspider] -cats 参数错误: %v", err)
			}
		}
	}
	log.Printf("[idcspider] 数据源 %v；worker %d 个；输出 %s；仅写入本地 tools/spider/（同步请用 -import）", srcList, s.workers, dataRoot)

	all := []GameResource{}
	for _, src := range srcList {
		var games []GameResource
		switch src {
		case "4399":
			games = crawl4399(s, catList, *pages, *limit, dataRoot)
		case "17yoo":
			games = crawl17yoo(s, *pages, *limit, dataRoot)
		}
		all = append(all, games...)
	}

	if len(all) == 0 {
		log.Printf("[idcspider] 本次未抓到任何游戏，保留现有 data/ 内容")
		return
	}
	if err := writeManifest(dataRoot, all, srcList); err != nil {
		log.Printf("[idcspider] 写 manifest 失败: %v", err)
	}
	log.Printf("[idcspider] 完成：资源 %d 款，输出目录 %s", len(all), dataRoot)
}

// validateOptions rejects nonsensical crawl limits before any network access.
func validateOptions(pages, limit, sleepMs, timeout, workers int) error {
	switch {
	case pages < 0:
		return errors.New("-pages 不能为负（0 表示全部页）")
	case limit < 0:
		return errors.New("-limit 不能为负（0 表示不限条数）")
	case sleepMs < 0:
		return errors.New("-sleep 不能为负")
	case timeout < 1:
		return errors.New("-timeout 必须 >= 1")
	case workers < 0:
		return errors.New("-workers 不能为负（0 表示 CPU 核数）")
	}
	return nil
}

// parallelResources runs fn for n items with up to workers goroutines and
// returns the non-nil results in the original item order.
func parallelResources(workers, n int, label string, fn func(i int) *GameResource) []GameResource {
	if workers < 1 {
		workers = 1
	}
	if workers > n {
		workers = n
	}
	if n == 0 {
		return nil
	}
	res := make([]*GameResource, n)
	idx := make(chan int)
	var wg sync.WaitGroup
	var done int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				res[i] = fn(i)
				if c := atomic.AddInt64(&done, 1); c%25 == 0 || int(c) == n {
					log.Printf("[idcspider] %s 进度 %d/%d", label, c, n)
				}
			}
		}()
	}
	for i := 0; i < n; i++ {
		idx <- i
	}
	close(idx)
	wg.Wait()
	out := make([]GameResource, 0, n)
	for _, r := range res {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// findRepoRoot walks up from start until a directory containing go.work is found.
func findRepoRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "go.work")); err == nil && !st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("未找到 go.work，无法定位仓库根目录")
		}
		dir = parent
	}
}

func parseSources(s string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part != "4399" && part != "17yoo" {
			return nil, fmt.Errorf("未知数据源 %q（可选 4399、17yoo）", part)
		}
		if !seen[part] {
			seen[part] = true
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("至少需要一个数据源")
	}
	return out, nil
}

func parseCats(s string) ([]catPair, error) {
	out := []catPair{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		id, err := strconv.Atoi(strings.TrimSpace(kv[0]))
		if err != nil {
			return nil, fmt.Errorf("分类 ID 非法: %q", kv[0])
		}
		name := "4399游戏"
		if len(kv) == 2 && strings.TrimSpace(kv[1]) != "" {
			name = strings.TrimSpace(kv[1])
		}
		out = append(out, catPair{id: id, name: name})
	}
	if len(out) == 0 {
		return nil, errors.New("至少需要一个分类")
	}
	return out, nil
}

// safeName strips characters that are illegal in Windows file names.
func safeName(s string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return strings.TrimSpace(r.Replace(s))
}

// assetRef returns a path relative to the source directory when a local file
// exists, otherwise "". Remote URLs are never emitted: game resources must be
// fully local (the launch target / source_url are the only http(s) exceptions).
func assetRef(localRel, sourceDir string) string {
	if localRel == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(sourceDir, filepath.FromSlash(localRel))); err == nil {
		return localRel
	}
	return ""
}

// assetExt picks a real image extension from the response Content-Type first,
// then from the URL path. Unknown types fall back to .jpg. This keeps the file
// extension consistent with the downloaded bytes (17yoo serves gif/png icons).
func assetExt(rawURL, contentType string) string {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch ct {
	case "image/gif":
		return ".gif"
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	}
	if u, err := url.Parse(rawURL); err == nil {
		switch ext := strings.ToLower(path.Ext(u.Path)); ext {
		case ".gif", ".png", ".jpg", ".jpeg", ".webp":
			return ext
		}
	}
	return ".jpg"
}

// relToSource converts an absolute saved path into a slash-separated path
// relative to the source directory (the form stored in games.json).
func relToSource(sourceDir, saved string) string {
	rel, err := filepath.Rel(sourceDir, saved)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

// ---------- 4399 source (parsing logic preserved from the original crawler) ----------

// parse4399List parses one 4399 list page into game entries.
func parse4399List(html, catName string) []gameItem {
	byID := map[string]gameItem{}
	order := []string{}
	return parse4399ListMerged(html, catName, byID, &order)
}

// parse4399ListMerged is the shared implementation used by parse4399List and crawl4399.
// order is a pointer so appends are visible to the caller (slice headers are copies).
func parse4399ListMerged(html, catName string, byID map[string]gameItem, order *[]string) []gameItem {
	for _, m := range reImgEntry.FindAllStringSubmatch(html, -1) {
		id, name, thumb := m[1], strings.TrimSpace(m[3]), "https:"+m[2]
		if name == "" {
			continue
		}
		if _, ok := byID[id]; !ok {
			byID[id] = gameItem{ID: id, Name: name, Category: catName, ThumbURL: thumb}
			*order = append(*order, id)
		}
	}
	for _, m := range reTextEntry.FindAllStringSubmatch(html, -1) {
		id, name := m[1], strings.TrimSpace(m[2])
		it, ok := byID[id]
		if ok {
			if it.Name == "" {
				it.Name = name
				byID[id] = it
			}
			continue
		}
		byID[id] = gameItem{ID: id, Name: name, Category: catName}
		*order = append(*order, id)
	}
	for _, m := range reSmall.FindAllStringSubmatch(html, -1) {
		id, name := m[1], strings.TrimSpace(m[2])
		if _, ok := byID[id]; !ok {
			byID[id] = gameItem{ID: id, Name: name, Category: catName}
			*order = append(*order, id)
		}
	}
	out := make([]gameItem, 0, len(*order))
	for _, id := range *order {
		if byID[id].Name != "" {
			out = append(out, byID[id])
		}
	}
	return out
}

// parse4399Detail fills name, description, cover, game file and size from a detail page.
func parse4399Detail(html string, it *gameItem) {
	if m := reTitle.FindStringSubmatch(html); m != nil && strings.TrimSpace(m[1]) != "" {
		it.Name = strings.TrimSpace(m[1])
	}
	intro := ""
	if m := reIntro.FindStringSubmatch(html); m != nil {
		intro = m[1]
	} else if m := reIntro2.FindStringSubmatch(html); m != nil {
		intro = m[1]
	}
	intro = reSpace.ReplaceAllString(strings.TrimSpace(reTagStrip.ReplaceAllString(intro, "")), " ")
	it.Intro = intro
	it.Description = intro
	if m := reGamePath.FindStringSubmatch(html); m != nil {
		it.GameFile = "https://www.4399.com" + m[1]
		it.IsFlash = strings.HasSuffix(strings.ToLower(m[1]), ".swf")
	}
	if m := reSize.FindStringSubmatch(html); m != nil {
		it.GameSize = strings.TrimSpace(m[1])
	}
	if m := reKeywords.FindStringSubmatch(html); m != nil {
		it.Keywords = strings.TrimSpace(m[1])
	}
	for _, m := range reImg4399.FindAllStringSubmatch(html, -1) {
		u := "https:" + m[1]
		if strings.Contains(u, "/upload_pic/") {
			it.CoverURL = u
			break
		}
	}
	it.Tags = build4399Tags(it)
}

// build4399Tags derives display tags from category, format and file size.
func build4399Tags(it *gameItem) []string {
	tags := []string{}
	if it.Category != "" {
		tags = append(tags, it.Category)
	}
	if it.IsFlash {
		tags = append(tags, "Flash")
	} else if it.GameFile != "" {
		tags = append(tags, "在线游戏")
	}
	if it.GameSize != "" {
		tags = append(tags, it.GameSize)
	}
	return tags
}

// parse4399Categories extracts every 4399 category link on the /flash/ index.
func parse4399Categories(doc string) []catPair {
	seen := map[int]bool{}
	out := []catPair{}
	for _, m := range reCat4399.FindAllStringSubmatch(doc, -1) {
		id, err := strconv.Atoi(m[1])
		if err != nil || seen[id] {
			continue
		}
		name := strings.TrimSpace(htmlpkgUnescape(reTagStrip.ReplaceAllString(m[2], "")))
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			name = fmt.Sprintf("分类%d", id)
		}
		seen[id] = true
		out = append(out, catPair{id: id, name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// discover4399Cats fetches the 4399 flash index and returns all categories.
func discover4399Cats(s *spider) []catPair {
	s.sleepBetween()
	doc, err := s.fetch("https://www.4399.com/flash/")
	if err != nil {
		log.Printf("[idcspider] 4399 分类发现失败，回退默认分类: %v", err)
		return nil
	}
	cats := parse4399Categories(doc)
	if len(cats) == 0 {
		log.Printf("[idcspider] 4399 分类发现为空，回退默认分类")
		return nil
	}
	log.Printf("[idcspider] 4399 自动发现 %d 个分类", len(cats))
	return cats
}

func crawl4399(s *spider, cats []catPair, pages, limit int, dataRoot string) []GameResource {
	out := []GameResource{}
	for _, c := range cats {
		byID := map[string]gameItem{}
		order := []string{}
		maxPages := pages
		if maxPages <= 0 {
			maxPages = maxAuto4399Pages
		}
		fetched := 0
		for page := 1; page <= maxPages; page++ {
			s.sleepBetween()
			u := fmt.Sprintf("https://www.4399.com/flash_fl/%d_%d.htm", c.id, page)
			doc, err := s.fetch(u)
			if err != nil {
				log.Printf("[idcspider] 4399 列表页 %s 失败: %v", u, err)
				if pages <= 0 {
					break
				}
				continue
			}
			before := len(byID)
			parse4399ListMerged(doc, c.name, byID, &order)
			// A transient anti-bot / verification page can return HTTP 200 with no games.
			// Retry once after a short delay before accepting an empty page.
			if len(byID) == before {
				s.sleepBetween()
				if doc2, err2 := s.fetch(u); err2 == nil {
					parse4399ListMerged(doc2, c.name, byID, &order)
				} else {
					log.Printf("[idcspider] 4399 列表页 %s 重试失败: %v", u, err2)
				}
			}
			fetched = page
			// End of pagination (or still blocked after retry): stop this category.
			if len(byID) == before {
				break
			}
		}
		items := make([]gameItem, 0, len(order))
		for _, id := range order {
			items = append(items, byID[id])
		}
		if limit > 0 && len(items) > limit {
			items = items[:limit]
		}
		catOut := parallelResources(s.workers, len(items), "4399 "+c.name, func(i int) *GameResource {
			it := items[i]
			s.sleepBetween()
			it.DetailURL = fmt.Sprintf("https://www.4399.com/flash/%s.htm", it.ID)
			doc, err := s.fetch(it.DetailURL)
			if err != nil {
				log.Printf("[idcspider] 4399 详情 %s 失败: %v", it.ID, err)
				return nil
			}
			parse4399Detail(doc, &it)
			it.Source = "4399"
			it.Developer = "4399"
			it.LaunchArgs = it.GameFile
			res := buildResource(s, &it, dataRoot)
			return &res
		})
		out = append(out, catOut...)
		log.Printf("[idcspider] 4399 分类 %s：列表 %d 页，入库 %d 款", c.name, fetched, len(catOut))
	}
	writeGamesJSON(dataRoot, "4399", out)
	return out
}

// ---------- 17yoo source ----------

type ldImage struct {
	URL string `json:"url"`
}

type ldMainEntity struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Genre        []string `json:"genre"`
	GamePlatform string   `json:"gamePlatform"`
	Image        ldImage  `json:"image"`
	Screenshot   ldImage  `json:"screenshot"`
	Thumbnail    ldImage  `json:"thumbnail"`
	URL          string   `json:"url"`
}

type ldItemPage struct {
	Type        string       `json:"@type"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Image       ldImage      `json:"image"`
	Screenshot  ldImage      `json:"screenshot"`
	Thumbnail   ldImage      `json:"thumbnail"`
	MainEntity  ldMainEntity `json:"mainEntity"`
}

type detail17yoo struct {
	Name        string
	Icon        string
	Cover       string
	Description string
	Category    string
	LaunchArgs  string
	Tags        []string
}

// parse17yooList parses one list page into game entries (id, name, thumbnail).
func parse17yooList(html string) []gameItem {
	byID := map[string]gameItem{}
	order := []string{}
	for _, m := range reDetailCard.FindAllStringSubmatch(html, -1) {
		attrs, id, body := m[1], m[2], m[3]
		name := ""
		if t := reTitleAttr.FindStringSubmatch(attrs); t != nil {
			name = strings.TrimSpace(htmlpkgUnescape(t[1]))
		}
		if name == "" {
			name = strings.TrimSpace(htmlpkgUnescape(reTagStrip.ReplaceAllString(body, "")))
		}
		if name == "" {
			continue
		}
		thumb := ""
		if im := reImgsrc.FindStringSubmatch(body); im != nil {
			candidate := strings.TrimSpace(im[1])
			if !strings.HasPrefix(candidate, "data:") && !strings.HasSuffix(strings.ToLower(candidate), ".svg") {
				thumb = absolute17yoo(candidate)
			}
		}
		if _, ok := byID[id]; !ok {
			byID[id] = gameItem{ID: id, Name: name, ThumbURL: thumb}
			order = append(order, id)
		}
	}
	out := make([]gameItem, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

func absolute17yoo(u string) string {
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "/") {
		return "https://www.17yoo.cn" + u
	}
	return u
}

// parse17yooDetail extracts metadata from a 17yoo detail page, preferring JSON-LD.
func parse17yooDetail(doc string) detail17yoo {
	d := detail17yoo{Tags: []string{}}
	item := ldItemPage{}
	found := false
	for _, m := range reJSONLD.FindAllStringSubmatch(doc, -1) {
		var probe struct {
			Type string `json:"@type"`
		}
		if json.Unmarshal([]byte(m[1]), &probe) == nil && probe.Type == "ItemPage" {
			if json.Unmarshal([]byte(m[1]), &item) == nil {
				found = true
			}
			break
		}
	}
	if found {
		d.Name = strings.TrimSpace(item.Name)
		if d.Name == "" {
			d.Name = strings.TrimSpace(item.MainEntity.Name)
		}
		d.Description = strings.TrimSpace(item.Description)
		if d.Description == "" {
			d.Description = strings.TrimSpace(item.MainEntity.Description)
		}
		for _, t := range item.MainEntity.Genre {
			t = strings.TrimSpace(t)
			if t != "" {
				d.Tags = append(d.Tags, t)
			}
		}
		// JSON-LD: thumbnail = game icon, image = game cover. (The JSON-LD
		// screenshot field is ignored — 17yoo pages mix ads into screenshots.)
		for _, u := range []string{
			item.MainEntity.Thumbnail.URL, item.Thumbnail.URL,
		} {
			d.Icon = firstNonEmpty(d.Icon, absolute17yoo(u))
		}
		for _, u := range []string{
			item.MainEntity.Image.URL, item.Image.URL,
		} {
			d.Cover = firstNonEmpty(d.Cover, absolute17yoo(u))
		}
	}
	if d.Name == "" {
		if m := rePageTitle.FindStringSubmatch(doc); m != nil {
			parts := strings.Split(m[1], "_")
			d.Name = strings.TrimSpace(parts[0])
		}
	}
	if d.Description == "" {
		if m := reMetaDesc.FindStringSubmatch(doc); m != nil {
			d.Description = strings.TrimSpace(htmlpkgUnescape(m[1]))
		}
	}
	// Category from the breadcrumb JSON-LD (position 2).
	for _, m := range reJSONLD.FindAllStringSubmatch(doc, -1) {
		var bc struct {
			Type     string `json:"@type"`
			ItemList []struct {
				Position int    `json:"position"`
				Name     string `json:"name"`
			} `json:"itemListElement"`
		}
		if json.Unmarshal([]byte(m[1]), &bc) == nil && bc.Type == "BreadcrumbList" {
			for _, e := range bc.ItemList {
				if e.Position == 2 {
					d.Category = strings.TrimSpace(e.Name)
				}
			}
			break
		}
	}
	if d.Category == "" {
		d.Category = "17yoo游戏"
	}
	// Launch parameters: the site opens games through its own client API using
	// these constants. Capture them so ops can reproduce the launch context.
	if m := reJSConstant.FindStringSubmatch(doc); m != nil {
		if obj := reJSONObject.FindString(htmlpkgUnescape(m[1])); obj != "" {
			var c map[string]any
			if json.Unmarshal([]byte(obj), &c) == nil {
				parts := []string{}
				for _, k := range []string{"cid", "pid", "env"} {
					if v, ok := c[k].(string); ok && v != "" {
						parts = append(parts, k+"="+v)
					}
				}
				if p := item.MainEntity.GamePlatform; p != "" {
					parts = append(parts, "platform="+p)
				}
				d.LaunchArgs = strings.Join(parts, "&")
			}
		}
	}
	// Richer data lives in the page's embedded JSON (props RSC / #js-detailGame).
	// JSON-LD above stays as the fallback and fills any remaining slots.
	if icon, cover := extract17yooImages(doc); icon != "" || cover != "" {
		if icon != "" {
			d.Icon = icon
		}
		if cover != "" {
			d.Cover = cover
		}
	}
	return d
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func firstNonEmpty(current, candidate string) string {
	if current != "" {
		return current
	}
	return candidate
}

func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func htmlpkgUnescape(s string) string { return html.UnescapeString(s) }

// collectStaticImgs returns unique static.17yoo.cn image URLs found in s.
func collectStaticImgs(s string) []string {
	out := []string{}
	for _, m := range reStaticImg17.FindAllString(s, -1) {
		out = appendUnique(out, absolute17yoo(m))
	}
	return out
}

// preferGif moves gif URLs to the front, keeping the relative order of the rest.
func preferGif(urls []string) []string {
	gifs, others := []string{}, []string{}
	for _, u := range urls {
		if strings.EqualFold(path.Ext(u), ".gif") {
			gifs = append(gifs, u)
		} else {
			others = append(others, u)
		}
	}
	return append(gifs, others...)
}

// readBalanced returns s up to and including the bracket/brace matching the
// one at s[0]. Braces inside JSON strings are ignored.
func readBalanced(s string, open, close byte) string {
	depth, inStr, esc := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[:i+1]
			}
		}
	}
	return s
}

// valueAfterKey returns the raw JSON value following "key": in s. It handles
// plain values ("url") and React/RSC wrappers ([0,"url"], [1,[[0,"url"],...]]).
func valueAfterKey(s, key string) string {
	k := `"` + key + `"`
	i := strings.Index(s, k)
	if i < 0 {
		return ""
	}
	rest := s[i+len(k):]
	c := strings.Index(rest, ":")
	if c < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[c+1:])
	if rest == "" {
		return ""
	}
	switch rest[0] {
	case '"':
		for j := 1; j < len(rest); j++ {
			if rest[j] == '\\' {
				j++
				continue
			}
			if rest[j] == '"' {
				return rest[:j+1]
			}
		}
		return rest
	case '[':
		return readBalanced(rest, '[', ']')
	case '{':
		return readBalanced(rest, '{', '}')
	}
	if end := strings.IndexAny(rest, ",}] \t\r\n"); end > 0 {
		return rest[:end]
	}
	return rest
}

// jsonObjectsWith collects JSON object literals from s that mention all keys.
func jsonObjectsWith(s string, keys ...string) []string {
	out := []string{}
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		obj := readBalanced(s[i:], '{', '}')
		if obj == "" {
			continue
		}
		all := true
		for _, k := range keys {
			if !strings.Contains(obj, `"`+k+`"`) {
				all = false
				break
			}
		}
		if all {
			out = append(out, obj)
		}
	}
	return out
}

func currentGameIdentity(doc string) (id, name string) {
	if m := reCanonical17.FindStringSubmatch(doc); m != nil {
		id = m[1]
	}
	if m := rePageTitle.FindStringSubmatch(doc); m != nil {
		name = strings.TrimSpace(strings.Split(m[1], "_")[0])
	}
	return
}

// isCurrentGameBlock reports whether obj belongs to the game on this detail
// page (by canonical id, name or detail URL), not to a recommendation.
func isCurrentGameBlock(obj, id, name string) bool {
	if id != "" {
		if strings.Contains(obj, `"`+id+`"`) || strings.Contains(obj, `:[0,`+id+`]`) || strings.Contains(obj, `/detail/`+id) {
			return true
		}
	}
	return name != "" && strings.Contains(obj, `"`+name+`"`)
}

// extract17yooImages pulls the current game's icon and cover out of the
// embedded JSON payloads (#js-detailGame / props). Only the current game's own
// `icon` and `cover_url` are taken — the `screenshots` array and page-wide
// image scraping are ignored on purpose (they mix in ads / recommendations).
func extract17yooImages(doc string) (icon, cover string) {
	id, name := currentGameIdentity(doc)
	blocks := []string{}
	if m := reDetailGameDiv.FindStringSubmatch(doc); m != nil {
		blocks = append(blocks, html.UnescapeString(m[1]))
	}
	for _, m := range rePropsAttr.FindAllStringSubmatch(doc, -1) {
		blocks = append(blocks, html.UnescapeString(m[1]))
	}
	accepted := []string{}
	for _, b := range blocks {
		objects := jsonObjectsWith(b, "icon", "cover_url")
		// Smallest first, so a game object is accepted before the container
		// object that holds it (and its recommendation siblings).
		sort.Slice(objects, func(i, j int) bool { return len(objects[i]) < len(objects[j]) })
		for _, obj := range objects {
			container := false
			for _, a := range accepted {
				if strings.Contains(obj, a) {
					container = true
					break
				}
			}
			// A single game object has exactly one icon key; containers holding
			// many recommendations are skipped even if their name happens to match.
			if container || strings.Count(obj, `"icon"`) != 1 || !isCurrentGameBlock(obj, id, name) {
				continue
			}
			accepted = append(accepted, obj)
			if icon == "" {
				if c := preferGif(collectStaticImgs(valueAfterKey(obj, "icon"))); len(c) > 0 {
					icon = c[0]
				}
			}
			if cover == "" {
				if c := collectStaticImgs(valueAfterKey(obj, "cover_url")); len(c) > 0 {
					cover = c[0]
				}
			}
		}
	}
	return icon, cover
}

// parse17yooCategories collects all /category/<id> links (sorted ascending).
func parse17yooCategories(doc string) []string {
	seen := map[int]bool{}
	ids := []int{}
	for _, m := range reCat17.FindAllStringSubmatch(doc, -1) {
		id, err := strconv.Atoi(m[1])
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, strconv.Itoa(id))
	}
	return out
}

// parse17yooNext returns the absolute URL of the "下一页" link on a category
// page, or "" when this is the last page.
func parse17yooNext(doc string) string {
	for _, m := range reAnchorTag.FindAllStringSubmatch(doc, -1) {
		attrs := m[1]
		if !strings.Contains(attrs, `title="下一页"`) {
			continue
		}
		if hm := reHrefAttr.FindStringSubmatch(attrs); hm != nil {
			href := strings.TrimSpace(hm[1])
			if href != "" && !strings.HasPrefix(href, "javascript:") {
				return absolute17yoo(href)
			}
		}
	}
	return ""
}

func crawl17yoo(s *spider, pages, limit int, dataRoot string) []GameResource {
	byID := map[string]gameItem{}
	order := []string{}
	addItems := func(items []gameItem) int {
		added := 0
		for _, it := range items {
			if _, ok := byID[it.ID]; !ok {
				byID[it.ID] = it
				order = append(order, it.ID)
				added++
			}
		}
		return added
	}

	// Homepage: collects initial items and discovers all category IDs.
	s.sleepBetween()
	home := ""
	if doc, err := s.fetch("https://www.17yoo.cn/"); err != nil {
		log.Printf("[idcspider] 17yoo 首页失败: %v", err)
	} else {
		home = doc
		addItems(parse17yooList(doc))
	}
	cats := parse17yooCategories(home)
	if len(cats) == 0 {
		log.Printf("[idcspider] 17yoo 未发现分类链接，仅抓取首页")
	}

	catPageCap := pages
	if catPageCap <= 0 {
		catPageCap = max17yooCategoryPages
	}
	for _, cid := range cats {
		u := "https://www.17yoo.cn/category/" + cid
		visited := map[string]bool{}
		fetched := 0
		for page := 1; page <= catPageCap; page++ {
			if visited[u] {
				break
			}
			visited[u] = true
			s.sleepBetween()
			doc, err := s.fetch(u)
			if err != nil {
				log.Printf("[idcspider] 17yoo 分类 %s 第 %d 页失败: %v", cid, page, err)
				break
			}
			added := addItems(parse17yooList(doc))
			// Retry once on a transient empty/blocked first page.
			if added == 0 && page == 1 {
				s.sleepBetween()
				if doc2, err2 := s.fetch(u); err2 == nil {
					doc = doc2
					addItems(parse17yooList(doc2))
				}
			}
			fetched = page
			next := parse17yooNext(doc)
			if next == "" {
				break
			}
			u = next
		}
		log.Printf("[idcspider] 17yoo 分类 %s：%d 页", cid, fetched)
	}

	items := make([]gameItem, 0, len(order))
	for _, id := range order {
		items = append(items, byID[id])
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}

	// Resume: games already saved in games.json are skipped, and their
	// on-disk images are reused by saveAsset (no re-download). Completed
	// results are checkpointed every 100 games so a long crawl that is
	// interrupted (or only partially needed) can still be imported.
	existing := loadSourceGames(dataRoot, "17yoo")
	doneCodes := make(map[string]bool, len(existing))
	for _, g := range existing {
		doneCodes[g.Code] = true
	}
	pending := make([]gameItem, 0, len(items))
	for _, it := range items {
		if !doneCodes["GAME-17YOO"+strings.ToUpper(it.ID)] {
			pending = append(pending, it)
		}
	}
	if len(existing) > 0 {
		log.Printf("[idcspider] 17yoo 断点续抓：已完成 %d 款，本次待抓 %d 款", len(existing), len(pending))
	}

	var skipped404, skippedOther, skippedNoImg int64
	n := len(pending)
	res := make([]*GameResource, n)
	if n > 0 {
		var mu sync.Mutex      // guards res
		var writeMu sync.Mutex // serializes checkpoint writes
		var wg sync.WaitGroup
		idxCh := make(chan int)
		var done int64

		checkpoint := func() {
			mu.Lock()
			snapshot := make([]*GameResource, n)
			copy(snapshot, res)
			mu.Unlock()
			merged := mergeSourceGames(existing, snapshot)
			if len(merged) == len(existing) {
				return
			}
			writeMu.Lock()
			writeGamesJSON(dataRoot, "17yoo", merged)
			writeMu.Unlock()
		}

		process := func(it gameItem) *GameResource {
			r, reason := s.fetch17yooResource(it, dataRoot)
			switch reason {
			case "404":
				atomic.AddInt64(&skipped404, 1)
			case "noimg":
				atomic.AddInt64(&skippedNoImg, 1)
			case "other":
				atomic.AddInt64(&skippedOther, 1)
			}
			return r
		}

		for w := 0; w < s.workers && w < n; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range idxCh {
					r := process(pending[i])
					mu.Lock()
					res[i] = r
					mu.Unlock()
					c := atomic.AddInt64(&done, 1)
					if c%25 == 0 || int(c) == n {
						log.Printf("[idcspider] 17yoo 详情 进度 %d/%d", c, n)
					}
					if c%100 == 0 || int(c) == n {
						checkpoint()
					}
				}
			}()
		}
		for i := 0; i < n; i++ {
			idxCh <- i
		}
		close(idxCh)
		wg.Wait()
	}

	merged := mergeSourceGames(existing, res)
	newCount := len(merged) - len(existing)
	writeGamesJSON(dataRoot, "17yoo", merged)
	log.Printf("[idcspider] 17yoo：分类 %d 个，本次新增入库 %d 款，累计入库 %d 款，跳过失效卡片 %d 款（404），缺图标/封面丢弃 %d 款，其他失败 %d 款",
		len(cats), newCount, len(merged), skipped404, skippedNoImg, skippedOther)
	return merged
}

// known17yooCategories lists real 17yoo category names. It is only used as a
// fallback when a detail page lacks a category breadcrumb: pick the first tag
// that is itself a known category.
var known17yooCategories = []string{
	"休闲", "微信小游戏", "益智", "射击", "动作", "冒险", "体育", "网页游戏",
	"解谜", "双人", "男生喜欢", "女生喜欢", "端游", "云游戏", "模拟经营", "装扮",
	"策略", "敏捷篇", "战争", "竞速", "棋牌", "儿童", "跑酷", "棋盘", "塔防",
	"角色扮演", "经典", "卡牌", "多人", "消除",
}

func fallback17yooCategory(tags []string) string {
	for _, t := range tags {
		t = strings.TrimSpace(t)
		for _, c := range known17yooCategories {
			if t == c {
				return c
			}
		}
	}
	return "休闲"
}

// fetch17yooResource fetches one game's detail page and both images. The
// second return value classifies failures: "404" (removed/unlisted card),
// "noimg" (could not get both icon and cover), "other" (detail fetch error),
// or "" on success.
func (s *spider) fetch17yooResource(it gameItem, dataRoot string) (*GameResource, string) {
	s.sleepBetween()
	it.DetailURL = "https://www.17yoo.cn/detail/" + it.ID
	doc, err := s.fetch(it.DetailURL)
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			// 17yoo 首页轮播推荐卡片里混有已下架/未上线的游戏，详情返回 404；跳过即可。
			return nil, "404"
		}
		log.Printf("[idcspider] 17yoo 详情 %s 失败: %v", it.ID, err)
		return nil, "other"
	}
	d := parse17yooDetail(doc)
	// 个别 17yoo 详情页没有分类面包屑（position 2 直接是游戏名），此时沿用列表页
	// 分类；仍无法确定时用标签里第一个常见分类兜底，避免出现以游戏名命名的假分类。
	if d.Category == "" || d.Category == d.Name || d.Category == it.Name {
		fixed := it.Category
		if fixed == "" || fixed == it.Name || fixed == d.Name || fixed == "17yoo游戏" {
			fixed = fallback17yooCategory(d.Tags)
		}
		d.Category = fixed
	}
	it.Name = d.Name
	it.Intro = d.Description
	it.Description = d.Description
	it.Category = d.Category
	it.Tags = d.Tags
	it.LaunchArgs = d.LaunchArgs
	it.ThumbURL = d.Icon
	it.CoverURL = d.Cover
	it.Source = "17yoo"
	it.Developer = "17yoo"
	r := buildResource(s, &it, dataRoot)
	// 每个 17yoo 游戏必须有且只有两张有效图：图标 <id>.<ext> + 封面 <id>-cover.<ext>。
	// 拿不到两张图的游戏直接丢弃（不写入 games.json，也不导入 IDC）。
	if r.Icon == "" || len(r.Screenshots) != 1 {
		return nil, "noimg"
	}
	return &r, ""
}

// repair17yoo re-fetches only the 17yoo entries whose icon or cover file is
// missing or invalid (< 100 bytes). Entries that still cannot be rebuilt with
// both images are dropped, matching the crawl rule. Never widens the crawl.
func repair17yoo(s *spider, dataRoot string) error {
	existing := loadSourceGames(dataRoot, "17yoo")
	if len(existing) == 0 {
		return errors.New("没有可修复的 17yoo games.json")
	}
	srcDir := filepath.Join(dataRoot, "spider", "17yoo")
	valid := func(ref string) bool {
		if ref == "" {
			return false
		}
		st, err := os.Stat(filepath.Join(srcDir, filepath.FromSlash(ref)))
		return err == nil && st.Size() >= 100
	}
	type job struct {
		idx int
		it  gameItem
	}
	jobs := []job{}
	for i, g := range existing {
		if !(valid(g.Icon) && len(g.Screenshots) == 1 && valid(g.Screenshots[0])) {
			id := strings.TrimPrefix(g.Code, "GAME-17YOO")
			jobs = append(jobs, job{i, gameItem{ID: id, Source: "17yoo"}})
		}
	}
	if len(jobs) == 0 {
		log.Printf("[idcspider] 17yoo 修复检查：%d 款素材全部有效", len(existing))
		return nil
	}
	log.Printf("[idcspider] 17yoo 修复：%d/%d 款素材缺失或无效，仅重抓这些（不扩大抓取范围）", len(jobs), len(existing))
	n := len(jobs)
	res := make([]*GameResource, n)
	reasons := make([]string, n)
	var mu sync.Mutex
	var wg sync.WaitGroup
	idxCh := make(chan int)
	var done int64
	for w := 0; w < s.workers && w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range idxCh {
				r, reason := s.fetch17yooResource(jobs[j].it, dataRoot)
				mu.Lock()
				res[j] = r
				reasons[j] = reason
				mu.Unlock()
				if c := atomic.AddInt64(&done, 1); c%25 == 0 || int(c) == n {
					log.Printf("[idcspider] 17yoo 修复进度 %d/%d", c, n)
				}
			}
		}()
	}
	for j := 0; j < n; j++ {
		idxCh <- j
	}
	close(idxCh)
	wg.Wait()

	replaced := map[int]GameResource{}
	dropped := map[int]bool{} // only definitively removed cards (404)
	keptFailed := 0           // transient failure: keep entry so a later repair can retry
	for j, jb := range jobs {
		if res[j] != nil {
			replaced[jb.idx] = *res[j]
		} else if reasons[j] == "404" {
			dropped[jb.idx] = true
		} else {
			keptFailed++
		}
	}
	out := make([]GameResource, 0, len(existing))
	for i, g := range existing {
		if dropped[i] {
			continue
		}
		if r, ok := replaced[i]; ok {
			out = append(out, r)
		} else {
			out = append(out, g)
		}
	}
	writeGamesJSON(dataRoot, "17yoo", out)
	// Remove unreferenced broken (<100 byte) leftovers, e.g. an old icon whose
	// extension changed after re-download.
	refs := map[string]bool{}
	for _, g := range out {
		for _, p := range append([]string{g.Icon}, g.Screenshots...) {
			if p != "" {
				refs[filepath.Clean(filepath.Join(srcDir, filepath.FromSlash(p)))] = true
			}
		}
	}
	removed := 0
	_ = filepath.Walk(filepath.Join(srcDir, "assets"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		cp := filepath.Clean(p)
		if refs[cp] {
			return nil
		}
		if info.Size() < 100 && os.Remove(cp) == nil {
			removed++
		}
		return nil
	})
	_ = writeManifest(dataRoot, out, []string{"17yoo"})
	log.Printf("[idcspider] 17yoo 修复完成：修好 %d 款，404 移除 %d 款，暂时失败保留 %d 款（可再次运行 repair），累计 %d 款，清理无效文件 %d 个",
		len(replaced), len(dropped), keptFailed, len(out), removed)
	return nil
}

// loadSourceGames reads an existing spider/<source>/games.json for resume.
// Missing or unreadable files yield an empty slice.
func loadSourceGames(dataRoot, source string) []GameResource {
	raw, err := os.ReadFile(filepath.Join(dataRoot, "spider", source, "games.json"))
	if err != nil {
		return nil
	}
	var games []GameResource
	if err := json.Unmarshal(raw, &games); err != nil {
		log.Printf("[idcspider] 解析已有 %s/games.json 失败，忽略断点: %v", source, err)
		return nil
	}
	out := games[:0]
	for _, g := range games {
		if g.Code != "" {
			out = append(out, g)
		}
	}
	return out
}

// mergeSourceGames appends newly completed games (in crawl order, skipping
// dropped entries) to those carried over from an earlier run.
func mergeSourceGames(existing []GameResource, pending []*GameResource) []GameResource {
	out := make([]GameResource, 0, len(existing)+len(pending))
	out = append(out, existing...)
	for _, r := range pending {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// ---------- resource building and local assets ----------

func buildResource(s *spider, it *gameItem, dataRoot string) GameResource {
	source := it.Source
	if source == "" {
		source = "4399"
	}
	category := safeName(it.Category)
	if category == "" {
		category = source + "游戏"
	}
	sourceDir := filepath.Join(dataRoot, "spider", source)
	relDir := path.Join("assets", category)

	iconRef := ""
	shotRefs := []string{}
	// Download exactly two images per game, same naming for both sources:
	//   <id>.<ext>        game icon
	//   <id>-cover.<ext>  game cover (the only element of the screenshots list)
	// Failed downloads are dropped: no source-site URL is ever stored.
	if it.ThumbURL != "" {
		base := filepath.Join(sourceDir, filepath.FromSlash(path.Join(relDir, it.ID)))
		if saved, err := s.saveAsset(it.ThumbURL, base); err == nil {
			iconRef = relToSource(sourceDir, saved)
		} else {
			log.Printf("[idcspider]   %s 图标下载失败: %v", it.Name, err)
		}
	}
	if it.CoverURL != "" {
		base := filepath.Join(sourceDir, filepath.FromSlash(path.Join(relDir, it.ID+"-cover")))
		if saved, err := s.saveAsset(it.CoverURL, base); err == nil {
			shotRefs = append(shotRefs, relToSource(sourceDir, saved))
		} else {
			log.Printf("[idcspider]   %s 封面下载失败: %v", it.Name, err)
		}
	}

	icon := assetRef(iconRef, sourceDir)
	shots := []string{}
	for _, ref := range shotRefs {
		if local := assetRef(ref, sourceDir); local != "" {
			shots = append(shots, local)
		}
	}
	tags := append([]string{}, it.Tags...)
	if len(tags) == 0 {
		tags = build4399Tags(it)
	}
	desc := it.Description
	if desc == "" {
		desc = it.Intro
	}
	if len(desc) > 1000 {
		desc = desc[:1000]
	}
	requirements := "网页游戏，浏览器直接运行"
	return GameResource{
		Code:         "GAME-" + strings.ToUpper(source) + it.ID,
		Name:         it.Name,
		Icon:         icon,
		Tags:         tags,
		Screenshots:  shots,
		Description:  desc,
		LaunchType:   "url",
		Target:       it.DetailURL,
		LaunchArgs:   it.LaunchArgs,
		Category:     it.Category,
		Version:      "1",
		Developer:    it.Developer,
		Size:         it.GameSize,
		Requirements: requirements,
		Source:       source,
		SourceURL:    it.DetailURL,
	}
}

func writeGamesJSON(dataRoot, source string, games []GameResource) {
	if len(games) == 0 {
		log.Printf("[idcspider] %s 本次未抓到游戏，保留原 games.json", source)
		return
	}
	dir := filepath.Join(dataRoot, "spider", source)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("[idcspider] 创建 %s 失败: %v", dir, err)
		return
	}
	b, err := json.MarshalIndent(games, "", "  ")
	if err != nil {
		log.Printf("[idcspider] 序列化 %s/games.json 失败: %v", source, err)
		return
	}
	// Write to a sibling temp file then rename so a concurrent importer never
	// reads a half-written json, and an interrupted write keeps the last good copy.
	gp := filepath.Join(dir, "games.json")
	tmp := gp + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		log.Printf("[idcspider] 写 %s/games.json 失败: %v", source, err)
		return
	}
	if err := os.Rename(tmp, gp); err != nil {
		log.Printf("[idcspider] 替换 %s/games.json 失败: %v", source, err)
	}
}

type manifestSource struct {
	Source    string `json:"source"`
	GamesFile string `json:"games_file"`
	Count     int    `json:"count"`
	AssetsDir string `json:"assets_dir"`
}

type manifest struct {
	GeneratedAt string           `json:"generated_at"`
	Root        string           `json:"root"`
	Sources     []manifestSource `json:"sources"`
}

func writeManifest(dataRoot string, all []GameResource, srcs []string) error {
	// Rebuild the manifest from every spider/<source>/games.json on disk so
	// crawling one source at a time never drops the other from index.json.
	dir := filepath.Join(dataRoot, "spider")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	m := manifest{GeneratedAt: time.Now().Format(time.RFC3339), Root: "spider", Sources: []manifestSource{}}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		source := e.Name()
		raw, err := os.ReadFile(filepath.Join(dir, source, "games.json"))
		if err != nil {
			continue
		}
		var games []GameResource
		if err := json.Unmarshal(raw, &games); err != nil {
			continue
		}
		m.Sources = append(m.Sources, manifestSource{
			Source:    source,
			GamesFile: path.Join("spider", source, "games.json"),
			Count:     len(games),
			AssetsDir: path.Join("spider", source, "assets"),
		})
	}
	sort.Slice(m.Sources, func(i, j int) bool { return m.Sources[i].Source < m.Sources[j].Source })
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.json"), b, 0o644)
}

// ---------- HTTP: encoding detection, timeout, UA, retry ----------

func (s *spider) sleepBetween() {
	if s.sleep > 0 {
		time.Sleep(s.sleep)
	}
}

func (s *spider) fetch(rawURL string) (string, error) {
	body, _, err := s.fetchRetry(rawURL)
	if err != nil {
		return "", err
	}
	if utf8.Valid(body) {
		return string(body), nil
	}
	// UTF-8 decode failed: try GBK (GB18030 is a superset).
	dec := simplifiedchinese.GB18030.NewDecoder()
	out, derr := io.ReadAll(transform.NewReader(bytes.NewReader(body), dec))
	if derr != nil {
		return "", derr
	}
	return string(out), nil
}

// fetchRetry GETs rawURL and returns body + Content-Type, retrying once after
// -sleep. Callers sleep before the first attempt; every external request
// (pages and assets) goes through here so one interval and one timeout apply.
func (s *spider) fetchRetry(rawURL string) ([]byte, string, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			s.sleepBetween()
			// Upstream returns transient 502/429/503 bursts under load; wait a
			// little longer before retrying those so a brief throttle does not
			// turn into a dropped game.
			if msg := lastErr.Error(); strings.Contains(msg, "HTTP 502") ||
				strings.Contains(msg, "HTTP 429") || strings.Contains(msg, "HTTP 503") {
				time.Sleep(time.Duration(attempt) * 3 * time.Second)
			}
		}
		body, ct, err := s.fetchOnce(rawURL)
		if err == nil {
			return body, ct, nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

func (s *spider) fetchOnce(rawURL string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, "", err
	}
	return body, resp.Header.Get("Content-Type"), nil
}

// saveAsset downloads rawURL through the shared rate-limited client and writes
// it to basePath + inferred extension. basePath must not contain an extension;
// the returned path includes the real one (.gif/.png/.jpg/.jpeg/.webp) derived
// from Content-Type or the URL path.
func (s *spider) saveAsset(rawURL, basePath string) (string, error) {
	if p := existingAsset(basePath); p != "" {
		return p, nil
	}
	s.sleepBetween()
	data, contentType, err := s.fetchRetry(rawURL)
	if err != nil {
		return "", err
	}
	if len(data) < 100 {
		return "", errors.New("响应过小，疑似错误页")
	}
	filePath := basePath + assetExt(rawURL, contentType)
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filePath, data, 0o644); err != nil {
		return "", err
	}
	return filePath, nil
}

// assetExts matches the extensions assetExt can produce.
var assetExts = []string{".gif", ".png", ".jpg", ".jpeg", ".webp"}

// existingAsset returns an already-downloaded asset for basePath, letting a
// resumed crawl reuse local files instead of requesting them again.
func existingAsset(basePath string) string {
	for _, ext := range assetExts {
		p := basePath + ext
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() >= 100 {
			return p
		}
	}
	return ""
}

// ---------- upload to idcd ----------

// uploadResource POSTs one game to idcd. The code and target are stable across
// runs, so AddURL upserts the same entry (idempotent by code).
func (s *spider) uploadResource(g *GameResource) error {
	body := &strings.Builder{}
	w := multipart.NewWriter(body)
	set := func(k, v string) { _ = w.WriteField(k, v) }
	set("kind", "game")
	set("name", g.Name)
	set("version", g.Version)
	set("category", g.Category)
	set("launch_type", g.LaunchType)
	set("target", g.Target)
	set("code", g.Code)
	if g.Source != "" {
		set("source", g.Source)
	}
	set("developer", g.Developer)
	set("description", g.Description)
	set("requirements", g.Requirements)
	if g.Icon != "" {
		set("icon", g.Icon)
	}
	if g.LaunchArgs != "" {
		set("launch_args", g.LaunchArgs)
		// 4399 stores the real game file URL in launch_args; expose it as game_url too.
		if strings.HasPrefix(g.LaunchArgs, "http://") || strings.HasPrefix(g.LaunchArgs, "https://") {
			set("game_url", g.LaunchArgs)
		}
	}
	for _, sh := range g.Screenshots {
		set("screenshots", sh)
	}
	for _, t := range g.Tags {
		set("tags", t)
	}
	if err := w.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, s.idcBase+"/api/resources", strings.NewReader(body.String()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Admin-Token", s.adminToken)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(b), 160))
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

// ---------- import mode ----------

func runImport(root, dataRoot string, s *spider) error {
	spiderRoot := filepath.Join(dataRoot, "spider")
	entries, err := os.ReadDir(spiderRoot)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w（先运行抓取生成 games.json）", spiderRoot, err)
	}
	idcAssets := filepath.Join(root, "y-IDC", "output", "spider-assets")
	total, uploaded := 0, 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		source := e.Name()
		gp := filepath.Join(spiderRoot, source, "games.json")
		raw, err := os.ReadFile(gp)
		if err != nil {
			log.Printf("[idcspider] 跳过 %s: %v", source, err)
			continue
		}
		var games []GameResource
		if err := json.Unmarshal(raw, &games); err != nil {
			log.Printf("[idcspider] 解析 %s/games.json 失败: %v", source, err)
			continue
		}
		for i := range games {
			g := &games[i]
			g.Icon = importAsset(g.Icon, spiderRoot, source, idcAssets)
			for j := range g.Screenshots {
				g.Screenshots[j] = importAsset(g.Screenshots[j], spiderRoot, source, idcAssets)
			}
			total++
			if err := s.uploadResource(g); err != nil {
				log.Printf("[idcspider]   %s(%s) 上传失败: %v", g.Name, g.Code, err)
			} else {
				uploaded++
			}
		}
		log.Printf("[idcspider] 导入 %s：%d 款", source, len(games))
	}
	log.Printf("[idcspider] 导入完成：读取 %d 款，上传 %d 款；素材目录 %s", total, uploaded, idcAssets)
	return nil
}

// ---------- CSV catalogue import ----------

// parseGameCSV reads a GAME-LIST.csv-style catalogue. Columns are matched by
// header name (UTF-8 BOM tolerated); tags are "|"-separated, cover is the
// single screenshots entry, and duplicate codes are kept once.
func parseGameCSV(r io.Reader) ([]GameResource, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("CSV 为空")
	}
	header := rows[0]
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(strings.ToLower(h))] = i
	}
	get := func(row []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	for _, k := range []string{"code", "name", "target", "icon", "cover"} {
		if _, ok := col[k]; !ok {
			return nil, fmt.Errorf("CSV 缺少列 %q", k)
		}
	}
	out := make([]GameResource, 0, len(rows)-1)
	seen := map[string]bool{}
	for _, row := range rows[1:] {
		code := strings.ToUpper(get(row, "code"))
		name := get(row, "name")
		if code == "" && name == "" {
			continue
		}
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		tags := []string{}
		for _, t := range strings.Split(get(row, "tags"), "|") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
		shots := []string{}
		if cover := get(row, "cover"); cover != "" {
			shots = append(shots, cover)
		}
		out = append(out, GameResource{
			Code:         code,
			Name:         name,
			Icon:         get(row, "icon"),
			Tags:         tags,
			Screenshots:  shots,
			Description:  get(row, "description"),
			LaunchType:   "url",
			Target:       get(row, "target"),
			LaunchArgs:   get(row, "launch_args"),
			Category:     get(row, "category"),
			Version:      "1",
			Developer:    get(row, "developer"),
			Source:       get(row, "source"),
			Requirements: "网页游戏，浏览器直接运行",
		})
	}
	return out, nil
}

// runImportCSV uploads every row of a catalogue CSV to idcd (upsert by code;
// icons/covers are references already present under y-IDC/output).
func runImportCSV(root, csvPath string, s *spider) error {
	if !filepath.IsAbs(csvPath) {
		if _, err := os.Stat(csvPath); err != nil {
			csvPath = filepath.Join(root, csvPath)
		}
	}
	f, err := os.Open(csvPath)
	if err != nil {
		return fmt.Errorf("打开 CSV 失败: %w", err)
	}
	defer f.Close()
	games, err := parseGameCSV(f)
	if err != nil {
		return err
	}
	idcOutput := filepath.Join(root, "y-IDC", "output")
	uploaded, failed, missing := 0, 0, 0
	missingSample := []string{}
	for i := range games {
		g := &games[i]
		if g.Target == "" {
			failed++
			log.Printf("[idcspider]   %s 缺少 target，跳过", g.Code)
			continue
		}
		for _, p := range append([]string{g.Icon}, g.Screenshots...) {
			if p == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(idcOutput, filepath.FromSlash(p))); err != nil {
				missing++
				if len(missingSample) < 5 {
					missingSample = append(missingSample, g.Code+":"+p)
				}
			}
		}
		if err := s.uploadResource(g); err != nil {
			failed++
			log.Printf("[idcspider]   %s(%s) 上传失败: %v", g.Name, g.Code, err)
			continue
		}
		uploaded++
		if uploaded%1000 == 0 {
			log.Printf("[idcspider] CSV 导入进度 %d/%d", uploaded, len(games))
		}
	}
	log.Printf("[idcspider] CSV 导入完成：读取 %d 款，上传 %d 款，失败 %d 款，素材引用缺失 %d 处；文件 %s",
		len(games), uploaded, failed, missing, csvPath)
	if len(missingSample) > 0 {
		log.Printf("[idcspider] 素材缺失示例: %v", missingSample)
	}
	if failed > 0 {
		return fmt.Errorf("%d 款上传失败", failed)
	}
	return nil
}

// importAsset links (same volume) or copies a local dataRoot-relative asset into
// IDC output and returns the path stored in the resource. A hard link avoids
// keeping two copies of the same image on disk. Remote URLs and missing files
// pass through.
func importAsset(ref, spiderRoot, source, idcAssets string) string {
	if !strings.HasPrefix(ref, "assets/") {
		return ref
	}
	src := filepath.Join(spiderRoot, source, filepath.FromSlash(ref))
	dst := filepath.Join(idcAssets, source, filepath.FromSlash(ref))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		log.Printf("[idcspider] 复制素材 %s 失败: %v", src, err)
		return ref
	}
	if err := os.Link(src, dst); err == nil {
		return path.Join("spider-assets", source, filepath.ToSlash(ref))
	}
	// Link can fail because dst already exists (e.g. an earlier import created
	// this very hard link). Copying src onto an alias of itself would truncate
	// the shared inode, so detect that case and leave the file alone.
	if si, err := os.Stat(src); err == nil {
		if di, err := os.Stat(dst); err == nil && os.SameFile(si, di) {
			return path.Join("spider-assets", source, filepath.ToSlash(ref))
		}
	}
	if err := copyFile(src, dst); err != nil {
		log.Printf("[idcspider] 复制素材 %s 失败: %v", src, err)
		return ref
	}
	return path.Join("spider-assets", source, filepath.ToSlash(ref))
}

// copyFile writes through a temp file and renames it into place, so replacing
// an existing dst can never truncate a file that shares src's inode.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp-copy"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		_ = os.Remove(tmp)
		return cpErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
