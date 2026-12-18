// idcspider: mini-game crawler for 4399 and 17yoo (yiqiyoo).
//
// Crawl mode (default):
//  1. Find the monorepo root by walking up from cwd until go.work is found.
//  2. Fetch category/list pages, then detail pages for each game.
//  3. Download icons and screenshots into data/spider/<source>/assets/<category>/.
//  4. Write data/spider/<source>/games.json (unified GameResource format) and
//     data/spider/index.json (manifest). Nothing is sent to idcd unless -upload is set.
//
// Import mode (-import):
//  1. Read data/spider/*/games.json.
//  2. Copy local assets to IDC/output/spider-assets/<source>/....
//  3. POST each game to idcd /api/resources as multipart, keyed by a stable code
//     so repeated imports update the same entry instead of creating duplicates.
//
// Politeness: request interval, browser UA, timeouts and one retry on failure.
// Only public page metadata and images are fetched, for menu demos and ops config.
package main

import (
	"bytes"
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
	"sort"
	"strconv"
	"strings"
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
	Tags            []string // populated by 17yoo (genre); derived for 4399
	LaunchArgs      string   // platform launch parameters
	Developer       string
	Description     string
	ScreenshotURLs  []string // 17yoo display images from JSON-LD
	Source          string   // "4399" or "17yoo"
}

type catPair struct {
	id   int
	name string
}

type spider struct {
	idcBase string
	sleep   time.Duration
	client  *http.Client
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
)

const max17yooScreenshots = 12

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

func main() {
	idc := flag.String("idc", "http://127.0.0.1:19000", "idcd 服务地址")
	cats := flag.String("cats", "2:动作,4:射击,5:益智,12:休闲,3:体育,6:冒险", "4399 分类，格式 catID:中文名，逗号分隔")
	pages := flag.Int("pages", 1, "每个数据源抓取的列表页数")
	limit := flag.Int("limit", 15, "每个数据源（4399 为每个分类）最多入库条数")
	out := flag.String("out", "", "数据输出根目录（默认 <仓库根>/data）")
	assetsAlias := flag.String("assets", "", "兼容旧参数：等价于 -out")
	sources := flag.String("source", "4399,17yoo", "要抓取的数据源，逗号分隔：4399、17yoo")
	sleepMs := flag.Int("sleep", 400, "相邻请求间隔毫秒（礼貌限速）")
	timeout := flag.Int("timeout", 15, "单个请求超时秒数")
	upload := flag.Bool("upload", false, "抓取后同时 POST 到 idcd（默认只写 data/）")
	dryRun := flag.Bool("dry-run", false, "兼容旧参数：等价于不上传")
	doImport := flag.Bool("import", false, "导入模式：读取 games.json、复制素材并上传 idcd")
	flag.Parse()

	root, err := findRepoRoot(".")
	if err != nil {
		log.Fatalf("[idcspider] %v", err)
	}
	dataRoot := *out
	if dataRoot == "" {
		dataRoot = *assetsAlias
	}
	if dataRoot == "" {
		dataRoot = filepath.Join(root, "data")
	}
	dataRoot, err = filepath.Abs(dataRoot)
	if err != nil {
		log.Fatalf("[idcspider] -out 路径错误: %v", err)
	}

	s := &spider{
		idcBase: strings.TrimRight(*idc, "/"),
		sleep:   time.Duration(*sleepMs) * time.Millisecond,
		client:  &http.Client{Timeout: time.Duration(*timeout) * time.Second},
	}

	if *doImport {
		if err := runImport(root, dataRoot, s); err != nil {
			log.Fatalf("[idcspider] 导入失败: %v", err)
		}
		return
	}

	srcList, err := parseSources(*sources)
	if err != nil {
		log.Fatalf("[idcspider] -source 参数错误: %v", err)
	}
	catList := []catPair{}
	if containsString(srcList, "4399") {
		catList, err = parseCats(*cats)
		if err != nil {
			log.Fatalf("[idcspider] -cats 参数错误: %v", err)
		}
	}
	doUpload := *upload && !*dryRun
	log.Printf("[idcspider] 数据源 %v；输出 %s；上传 idcd=%v", srcList, dataRoot, doUpload)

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

	if err := writeManifest(dataRoot, all, srcList); err != nil {
		log.Printf("[idcspider] 写 manifest 失败: %v", err)
	}
	uploaded := 0
	if doUpload {
		for i := range all {
			if err := s.uploadResource(&all[i]); err != nil {
				log.Printf("[idcspider]   %s(%s) 上传失败: %v", all[i].Name, all[i].Code, err)
			} else {
				uploaded++
			}
		}
	} else {
		log.Printf("[idcspider] 仅写入 data/，未上传 idcd（需要上传请加 -upload）")
	}
	log.Printf("[idcspider] 完成：资源 %d 款，写入 idcd %d 款，输出目录 %s", len(all), uploaded, dataRoot)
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

func crawl4399(s *spider, cats []catPair, pages, limit int, dataRoot string) []GameResource {
	out := []GameResource{}
	for _, c := range cats {
		byID := map[string]gameItem{}
		order := []string{}
		for page := 1; page <= pages; page++ {
			s.sleepBetween()
			u := fmt.Sprintf("https://www.4399.com/flash_fl/%d_%d.htm", c.id, page)
			doc, err := s.fetch(u)
			if err != nil {
				log.Printf("[idcspider] 4399 列表页 %s 失败: %v", u, err)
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
		}
		items := make([]gameItem, 0, len(order))
		for _, id := range order {
			items = append(items, byID[id])
		}
		if len(items) > limit {
			items = items[:limit]
		}
		for _, it := range items {
			s.sleepBetween()
			it.DetailURL = fmt.Sprintf("https://www.4399.com/flash/%s.htm", it.ID)
			doc, err := s.fetch(it.DetailURL)
			if err != nil {
				log.Printf("[idcspider] 4399 详情 %s 失败: %v", it.ID, err)
				continue
			}
			parse4399Detail(doc, &it)
			it.Source = "4399"
			it.Developer = "4399"
			it.LaunchArgs = it.GameFile
			res := buildResource(&it, dataRoot)
			out = append(out, res)
		}
		log.Printf("[idcspider] 4399 分类 %s：解析 %d 款", c.name, len(items))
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
	Type        string      `json:"@type"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Image       ldImage     `json:"image"`
	Screenshot  ldImage     `json:"screenshot"`
	Thumbnail   ldImage     `json:"thumbnail"`
	MainEntity  ldMainEntity `json:"mainEntity"`
}

type detail17yoo struct {
	Name        string
	Icon        string
	Description string
	Category    string
	LaunchArgs  string
	Tags        []string
	Screenshots []string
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
	d := detail17yoo{Tags: []string{}, Screenshots: []string{}}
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
		// The square thumbnail is the best icon; the remaining images are display shots.
		for _, u := range []string{
			item.MainEntity.Thumbnail.URL, item.MainEntity.Image.URL,
			item.Thumbnail.URL, item.Image.URL, item.MainEntity.Screenshot.URL, item.Screenshot.URL,
		} {
			d.Icon = firstNonEmpty(d.Icon, absolute17yoo(u))
		}
		for _, u := range []string{
			item.MainEntity.Image.URL, item.MainEntity.Screenshot.URL, item.MainEntity.Thumbnail.URL,
			item.Image.URL, item.Screenshot.URL, item.Thumbnail.URL,
		} {
			d.Screenshots = appendUnique(d.Screenshots, absolute17yoo(u))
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
			Type string `json:"@type"`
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
	if icon, imgs, matched := extract17yooImages(doc); icon != "" || len(imgs) > 0 {
		// A whole-document fallback must not clobber the JSON-LD icon; the
		// current-game block, however, is the more authoritative source.
		if icon != "" && (matched || d.Icon == "") {
			d.Icon = icon
		}
		if len(imgs) > 0 {
			merged := []string{}
			for _, u := range append(imgs, d.Screenshots...) {
				merged = appendUnique(merged, u)
				if len(merged) == max17yooScreenshots {
					break
				}
			}
			d.Screenshots = merged
		}
	}
	if len(d.Screenshots) > max17yooScreenshots {
		d.Screenshots = d.Screenshots[:max17yooScreenshots]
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

// extract17yooImages pulls the current game's icon and display images out of
// the embedded JSON payloads. When the current game block cannot be located,
// it falls back to every static.17yoo.cn image on the page (deduplicated).
func extract17yooImages(doc string) (icon string, imgs []string, matched bool) {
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
		objects := jsonObjectsWith(b, "icon", "screenshots")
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
			matched = true
			candidates := preferGif(collectStaticImgs(valueAfterKey(obj, "icon")))
			if icon == "" && len(candidates) > 0 {
				icon = candidates[0]
			}
			for _, u := range collectStaticImgs(valueAfterKey(obj, "cover_url")) {
				imgs = appendUnique(imgs, u)
			}
			for _, u := range collectStaticImgs(valueAfterKey(obj, "screenshots")) {
				imgs = appendUnique(imgs, u)
			}
			for _, u := range candidates {
				imgs = appendUnique(imgs, u)
			}
		}
	}
	if matched {
		return icon, imgs, true
	}
	all := preferGif(collectStaticImgs(doc))
	if len(all) > 0 {
		return all[0], all, false
	}
	return "", nil, false
}

func crawl17yoo(s *spider, pages, limit int, dataRoot string) []GameResource {
	byID := map[string]gameItem{}
	order := []string{}
	for page := 1; page <= pages; page++ {
		s.sleepBetween()
		// Page 1 is the homepage; later pages use the site's category listings.
		u := "https://www.17yoo.cn/"
		if page > 1 {
			u = fmt.Sprintf("https://www.17yoo.cn/category/%d", page-1)
		}
		doc, err := s.fetch(u)
		if err != nil {
			log.Printf("[idcspider] 17yoo 列表页 %s 失败: %v", u, err)
			continue
		}
		before := len(byID)
		for _, it := range parse17yooList(doc) {
			if _, ok := byID[it.ID]; !ok {
				byID[it.ID] = it
				order = append(order, it.ID)
			}
		}
		// Retry a transient empty/blocked page once before accepting it.
		if len(byID) == before {
			s.sleepBetween()
			if doc2, err2 := s.fetch(u); err2 == nil {
				for _, it := range parse17yooList(doc2) {
					if _, ok := byID[it.ID]; !ok {
						byID[it.ID] = it
						order = append(order, it.ID)
					}
				}
			}
		}
	}
	items := make([]gameItem, 0, len(order))
	for _, id := range order {
		items = append(items, byID[id])
	}
	if len(items) > limit {
		items = items[:limit]
	}
	out := []GameResource{}
	for _, it := range items {
		s.sleepBetween()
		it.DetailURL = "https://www.17yoo.cn/detail/" + it.ID
		doc, err := s.fetch(it.DetailURL)
		if err != nil {
			log.Printf("[idcspider] 17yoo 详情 %s 失败: %v", it.ID, err)
			continue
		}
		d := parse17yooDetail(doc)
		it.Name = d.Name
		it.Intro = d.Description
		it.Description = d.Description
		it.Category = d.Category
		it.Tags = d.Tags
		it.LaunchArgs = d.LaunchArgs
		it.ThumbURL = d.Icon
		it.Source = "17yoo"
		it.Developer = "17yoo"
		it.ScreenshotURLs = d.Screenshots
		res := buildResource(&it, dataRoot)
		out = append(out, res)
	}
	writeGamesJSON(dataRoot, "17yoo", out)
	log.Printf("[idcspider] 17yoo：解析 %d 款", len(items))
	return out
}

// ---------- resource building and local assets ----------

func buildResource(it *gameItem, dataRoot string) GameResource {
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
	// Download icon (thumbnail for 17yoo, thumb for 4399) and screenshots.
	// Failed downloads are dropped: no source-site URL is ever stored.
	if it.ThumbURL != "" {
		base := filepath.Join(sourceDir, filepath.FromSlash(path.Join(relDir, it.ID)))
		if saved, err := saveAsset(it.ThumbURL, base); err == nil {
			iconRef = relToSource(sourceDir, saved)
		} else {
			log.Printf("[idcspider]   %s 图标下载失败: %v", it.Name, err)
		}
	}
	if it.CoverURL != "" && it.Source != "17yoo" {
		base := filepath.Join(sourceDir, filepath.FromSlash(path.Join(relDir, it.ID+"-cover")))
		if saved, err := saveAsset(it.CoverURL, base); err == nil {
			shotRefs = append(shotRefs, relToSource(sourceDir, saved))
		} else {
			log.Printf("[idcspider]   %s 展示图下载失败: %v", it.Name, err)
		}
	}
	if it.Source == "17yoo" {
		seen := map[string]bool{}
		if it.ThumbURL != "" {
			seen[it.ThumbURL] = true
		}
		for i, u := range it.ScreenshotURLs {
			if strings.TrimSpace(u) == "" || seen[u] {
				continue
			}
			seen[u] = true
			base := filepath.Join(sourceDir, filepath.FromSlash(path.Join(relDir, fmt.Sprintf("%s-%d", it.ID, i+1))))
			if saved, err := saveAsset(u, base); err == nil {
				shotRefs = append(shotRefs, relToSource(sourceDir, saved))
			} else {
				log.Printf("[idcspider]   %s 展示图下载失败: %v", it.Name, err)
			}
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
	if err := os.WriteFile(filepath.Join(dir, "games.json"), b, 0o644); err != nil {
		log.Printf("[idcspider] 写 %s/games.json 失败: %v", source, err)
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
	dir := filepath.Join(dataRoot, "spider")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m := manifest{GeneratedAt: time.Now().Format(time.RFC3339), Root: "spider", Sources: []manifestSource{}}
	for _, src := range srcs {
		count := 0
		for _, g := range all {
			if g.Source == src {
				count++
			}
		}
		m.Sources = append(m.Sources, manifestSource{
			Source: src,
			GamesFile: path.Join("spider", src, "games.json"),
			Count: count,
			AssetsDir: path.Join("spider", src, "assets"),
		})
	}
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
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			s.sleepBetween()
		}
		body, err := s.fetchOnce(rawURL)
		if err == nil {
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
		lastErr = err
	}
	return "", lastErr
}

func (s *spider) fetchOnce(rawURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

// saveAsset downloads rawURL and writes it to basePath + inferred extension.
// basePath must not contain an extension; the returned path includes the real
// one (.gif/.png/.jpg/.jpeg/.webp) derived from Content-Type or the URL path.
func saveAsset(rawURL, basePath string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", err
	}
	if len(data) < 100 {
		return "", errors.New("响应过小，疑似错误页")
	}
	filePath := basePath + assetExt(rawURL, resp.Header.Get("Content-Type"))
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filePath, data, 0o644); err != nil {
		return "", err
	}
	return filePath, nil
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
	idcAssets := filepath.Join(root, "IDC", "output", "spider-assets")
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

// importAsset copies a local data/-relative asset into IDC output and returns
// the path stored in the resource. Remote URLs and missing files pass through.
func importAsset(ref, spiderRoot, source, idcAssets string) string {
	if !strings.HasPrefix(ref, "assets/") {
		return ref
	}
	src := filepath.Join(spiderRoot, source, filepath.FromSlash(ref))
	dst := filepath.Join(idcAssets, source, filepath.FromSlash(ref))
	if err := copyFile(src, dst); err != nil {
		log.Printf("[idcspider] 复制素材 %s 失败: %v", src, err)
		return ref
	}
	return path.Join("spider-assets", source, filepath.ToSlash(ref))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

