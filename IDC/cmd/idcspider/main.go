// idcspider: a 4399 mini-game crawler that pulls menus, game lists, and game details into IDC.
//
// Data flow:
//  1. Fetch category list pages https://www.4399.com/flash_fl/{cat}_{page}.htm (GBK encoded)
//     Parse <a class="img"> (thumbnail + name) and <a class="tex"> (name) inside <li class="totalbig">,
//     plus supplemental names from <li class="totalsmall">, yielding {game ID, name, thumbnail} entries.
//  2. Fetch each detail page https://www.4399.com/flash/{id}.htm (GBK encoded):
//     game_title variable (name), introduce block (description), first large 5054399.com image (cover),
//     _strGamePath variable (game file path, H5/swf).
//  3. Download thumbnails and covers into the asset directory (-assets, default spider-assets/).
//  4. POST to idcd /api/resources: launch_type=url, target=detail page URL,
//     code=GAME-4399{id}, category=4399 category name, description/cover/screenshots passed through.
//     The id is derived from the target hash, so reruns update idempotently without duplicates.
//
// Politeness: global request interval (-sleep, default 400ms), browser UA, timeouts, and one retry on failure.
// Only public page metadata and thumbnails are fetched, for internet-cafe menu demos and ops configuration.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type spider struct {
	idcBase string
	assets  string
	sleep   time.Duration
	client  *http.Client
	// seen deduplicates within a run (each ID is stored once).
	seen map[string]bool
}

// gameItem is a game entry parsed from list/detail pages.
type gameItem struct {
	ID          string   `json:"id"`            // 4399 game ID (e.g. 205551)
	Name        string   `json:"name"`          // Game name
	Category    string   `json:"category"`      // 4399 category name (Chinese)
	ThumbURL    string   `json:"thumb_url"`     // List thumbnail
	CoverURL    string   `json:"cover_url"`     // Detail-page cover image
	Intro       string   `json:"intro"`         // Description (HTML tags stripped)
	GameFile    string   `json:"game_file"`     // Game file URL (_strGamePath, swf, etc.)
	GameSize    string   `json:"game_size"`     // Game file size (extracted from the notice, e.g. 69.07MB)
	IsFlash     bool     `json:"is_flash"`      // Whether the game file is Flash (swf)
	Keywords    string   `json:"keywords"`      // Detail-page meta keywords (usually repeated names, archived only)
	DetailURL   string   `json:"detail_url"`    // Detail page URL (stored as target)
}

var (
	reTextEntry = regexp.MustCompile(`<a class="tex"[^>]*href="/flash/(\d+)\.htm"[^>]*>([^<]+)</a>`)
	reImgEntry  = regexp.MustCompile(`<a class="img"[^>]*href="/flash/(\d+)\.htm"[^>]*><img[^>]*(?:lz_src|src)="([^"]+)"[^>]*alt="([^"]*)"`)
	reSmall     = regexp.MustCompile(`class="totalsmall"[^>]*>.*?<a href="/flash/(\d+)\.htm"[^>]*>([^<]+)</a>`)
	reTitle     = regexp.MustCompile(`game_title\s*=\s*"([^"]+)"`)
	reIntro     = regexp.MustCompile(`介绍：</STRONG>(.*?)</font>`)
	reIntro2    = regexp.MustCompile(`introduce">[^>]*介绍：\s*(.*?)</`)
	reTag       = regexp.MustCompile(`<[^>]+>`)
	reGamePath  = regexp.MustCompile(`_strGamePath\s*=\s*"([^"]+)"`)
	reImg       = regexp.MustCompile(`(?:lz_src|src)="(//[^"]*\.5054399\.com/[^"]+\.(?:jpg|png))"`)
	reSize      = regexp.MustCompile(`游戏文件[^（]*[（(]([0-9.]+\s*[KMGkmg]+[Bb])`)
	reKeywords  = regexp.MustCompile(`name="keywords"\s+content="([^"]+)"`)
	reSpace     = regexp.MustCompile(`\s+`)
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

func main() {
	idc := flag.String("idc", "http://127.0.0.1:19000", "idcd 服务地址")
	cats := flag.String("cats", "2:动作,4:射击,5:益智,12:休闲,3:体育,6:冒险", "要抓的分类，格式 catID:中文名,逗号分隔（分类 ID 见 4399 首页 /flash_fl/{id}_1.htm）")
	pages := flag.Int("pages", 1, "每个分类抓取的列表页数（每页约 40 款）")
	limit := flag.Int("limit", 15, "每个分类最多入库条数")
	assets := flag.String("assets", "spider-assets", "素材保存目录（缩略图/封面，相对工作目录）")
	sleepMs := flag.Int("sleep", 400, "相邻请求间隔毫秒（抓取礼貌性限速）")
	timeout := flag.Int("timeout", 15, "单个请求超时秒数")
	dryRun := flag.Bool("dry-run", false, "只解析与下载素材，不写入 IDC")
	flag.Parse()

	s := &spider{
		idcBase: strings.TrimRight(*idc, "/"),
		assets:  *assets,
		sleep:   time.Duration(*sleepMs) * time.Millisecond,
		client:  &http.Client{Timeout: time.Duration(*timeout) * time.Second},
		seen:    map[string]bool{},
	}

	cats2, err := parseCats(*cats)
	if err != nil {
		log.Fatalf("[idcspider] -cats 参数错误: %v", err)
	}
	log.Printf("[idcspider] 开始：分类 %v × 每分类 %d 页，每分类入库上限 %d，素材目录 %s", cats2, *pages, *limit, *assets)

	report := map[string]any{"started_at": time.Now().Format(time.RFC3339), "categories": map[string]any{}}
	total, uploaded := 0, 0

	for _, c := range cats2 {
		items := s.scrapeCategory(c.id, c.name, *pages)
		log.Printf("[idcspider] 分类 %s(%d)：解析到 %d 款", c.name, c.id, len(items))
		if len(items) > *limit {
			items = items[:*limit]
		}
		catUploaded := 0
		for _, it := range items {
			total++
			s.sleepBetween()
			if err := s.scrapeDetail(&it); err != nil {
				log.Printf("[idcspider]   %s(%s) 详情解析失败: %v", it.Name, it.ID, err)
				continue
			}
			s.sleepBetween()
			if err := s.downloadAssets(&it); err != nil {
				log.Printf("[idcspider]   %s(%s) 素材下载失败: %v", it.Name, it.ID, err)
			}
			if *dryRun {
				continue
			}
			if err := s.upload(&it); err != nil {
				log.Printf("[idcspider]   %s(%s) 写入 IDC 失败: %v", it.Name, it.ID, err)
			} else {
				uploaded++
				catUploaded++
			}
		}
		report["categories"].(map[string]any)[c.name] = map[string]any{
			"parsed": len(items), "uploaded": catUploaded,
		}
	}
	report["total_parsed"] = total
	report["total_uploaded"] = uploaded
	report["finished_at"] = time.Now().Format(time.RFC3339)

	// Local archive: keep a crawl report in the asset directory for auditing and replay.
	_ = os.MkdirAll(s.assets, 0o755)
	if b, err := json.MarshalIndent(report, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(s.assets, "spider-report.json"), b, 0o644)
	}
	log.Printf("[idcspider] 完成：解析 %d 款，写入 IDC %d 款（素材与报告在 %s）", total, uploaded, s.assets)
}

type catPair struct {
	id   int
	name string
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

// scrapeCategory fetches all list pages of a category and merges them with deduplication.
func (s *spider) scrapeCategory(catID int, catName string, pages int) []gameItem {
	byID := map[string]gameItem{}
	order := []string{}
	for page := 1; page <= pages; page++ {
		s.sleepBetween()
		url := fmt.Sprintf("https://www.4399.com/flash_fl/%d_%d.htm", catID, page)
		html, err := s.fetchGBK(url)
		if err != nil {
			log.Printf("[idcspider] 列表页 %s 失败: %v", url, err)
			continue
		}
		// Image+text entries (with thumbnails).
		for _, m := range reImgEntry.FindAllStringSubmatch(html, -1) {
			id, name, thumb := m[1], strings.TrimSpace(m[3]), "https:"+m[2]
			if name == "" {
				continue
			}
			if _, ok := byID[id]; !ok {
				byID[id] = gameItem{ID: id, Name: name, Category: catName, ThumbURL: thumb}
				order = append(order, id)
			}
		}
		// Text entries (fill in names and missing images).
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
			order = append(order, id)
		}
		// Small ranking entries.
		for _, m := range reSmall.FindAllStringSubmatch(html, -1) {
			id, name := m[1], strings.TrimSpace(m[2])
			if _, ok := byID[id]; !ok {
				byID[id] = gameItem{ID: id, Name: name, Category: catName}
				order = append(order, id)
			}
		}
	}
	out := make([]gameItem, 0, len(order))
	for _, id := range order {
		if byID[id].Name != "" {
			out = append(out, byID[id])
		}
	}
	return out
}

// scrapeDetail fetches the detail page: name, description, cover, and game file path.
func (s *spider) scrapeDetail(it *gameItem) error {
	it.DetailURL = fmt.Sprintf("https://www.4399.com/flash/%s.htm", it.ID)
	html, err := s.fetchGBK(it.DetailURL)
	if err != nil {
		return err
	}
	if m := reTitle.FindStringSubmatch(html); m != nil && strings.TrimSpace(m[1]) != "" {
		it.Name = strings.TrimSpace(m[1])
	}
	intro := ""
	if m := reIntro.FindStringSubmatch(html); m != nil {
		intro = m[1]
	} else if m := reIntro2.FindStringSubmatch(html); m != nil {
		intro = m[1]
	}
	intro = reSpace.ReplaceAllString(strings.TrimSpace(reTag.ReplaceAllString(intro, "")), " ")
	it.Intro = intro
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
	for _, m := range reImg.FindAllStringSubmatch(html, -1) {
		u := "https:" + m[1]
		// Skip UI decoration images; only /upload_pic/ holds game images.
		if strings.Contains(u, "/upload_pic/") {
			it.CoverURL = u
			break
		}
	}
	return nil
}

// buildTags assembles display tags: category, game format (Flash/online), and file size.
// 4399 pages have no separate tag block, so tags are derived from category and detail-page info.
func buildTags(it *gameItem) []string {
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

// downloadAssets saves thumbnails and covers to assets/{category}/{id}.jpg and {id}-cover.jpg.
func (s *spider) downloadAssets(it *gameItem) error {
	dir := filepath.Join(s.assets, it.Category)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if it.ThumbURL != "" {
		p := filepath.Join(dir, it.ID+".jpg")
		if err := s.download(it.ThumbURL, p); err != nil {
			return fmt.Errorf("缩略图: %w", err)
		}
	}
	if it.CoverURL != "" {
		p := filepath.Join(dir, it.ID+"-cover.jpg")
		_ = s.download(it.CoverURL, p)
	}
	return nil
}

// upload writes to IDC via POST /api/resources (multipart), with kind=game and launch_type=url.
// The id is derived from the target hash, so reruns update idempotently.
func (s *spider) upload(it *gameItem) error {
	body := &strings.Builder{}
	w := multipart.NewWriter(body)
	set := func(k, v string) { _ = w.WriteField(k, v) }
	set("kind", "game")
	set("name", it.Name)
	set("version", "1")
	set("category", it.Category)
	set("launch_type", "url")
	set("target", it.DetailURL)
	set("code", "GAME-4399"+it.ID)
	set("developer", "4399")
	if it.Intro != "" {
		desc := it.Intro
		if len(desc) > 1000 {
			desc = desc[:1000]
		}
		set("description", desc)
	}
	if it.CoverURL != "" {
		set("icon", it.CoverURL)
	}
	// Screenshots: cover + thumbnail; tags: category/format/size.
	if it.CoverURL != "" {
		set("screenshots", it.CoverURL)
	}
	if it.ThumbURL != "" {
		set("screenshots", it.ThumbURL)
	}
	for _, t := range buildTags(it) {
		set("tags", t)
	}
	// Append the game file URL (real swf path, etc.) to the last line of requirements for ops verification.
	if it.GameFile != "" {
		set("game_url", it.GameFile)
		req := "网页游戏，浏览器直接运行"
		set("requirements", req)
	} else {
		set("requirements", "网页游戏，浏览器直接运行")
	}
	w.Close()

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
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(b), 160))
	}
	return nil
}

// fetchGBK fetches and decodes GBK into UTF-8 text (4399 pages use gb2312).
func (s *spider) fetchGBK(url string) (string, error) {
	text, err := s.fetch(url)
	if err == nil {
		return text, nil
	}
	// Retry once on failure.
	time.Sleep(s.sleep)
	return s.fetch(url)
}

func (s *spider) fetch(url string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", "https://www.4399.com/")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	dec := simplifiedchinese.GBK.NewDecoder()
	out, err := dec.Bytes(raw)
	if err != nil {
		// On decode failure, fall back to the raw bytes (treated as UTF-8).
		return string(raw), nil
	}
	return string(out), nil
}

func (s *spider) download(url, path string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", "https://www.4399.com/")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if len(data) < 100 {
		return errors.New("响应过小，疑似错误页")
	}
	return os.WriteFile(path, data, 0o644)
}

func (s *spider) sleepBetween() { time.Sleep(s.sleep) }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}
