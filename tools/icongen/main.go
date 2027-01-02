// Command icongen 生成全站统一的品牌图标（PC 客户端、服务端看板、收银台、IDC、H5、Windows 任务栏、小程序头像）。
//
// 设计目标：
//  1. 以 tools/icongen/favicon.png（实际是含 256px PNG 的 ICO）为唯一图形源，基于抗锯齿覆盖率重建矢量级轮廓，
//     输出 8bit 真彩+Alpha 的 PNG，不再使用调色板量化，彻底消除毛刺与色带。
//  2. 图标自带渐变底板 + 三叶图形（默认白叶，可换叶色、可调叶片大小）：在浅色界面（白底/浅色任务栏）
//     和深色界面（深色主题/深色任务栏/深色壁纸）上都有足够对比度，无需按主题切换。
//  3. 按场景区分：透明圆角底板（favicon / ico / 应用内 logo）、满版不透明（iOS/Android/PWA/磁贴/小程序头像）、
//     maskable（Android 自适应图标，图形收进安全区）；16~32px 小尺寸自动放大图形并略微加粗，保证任务栏清晰。
//
// 用法：
//
//	go run ./tools/icongen                 # 生成到 icons/
//	go run ./tools/icongen -sync           # 生成后同步到各应用图标目录
//	(cd tools/icongen && go run . -src favicon.png -out icons -sync)
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// glyph 保存 256×256 图形源的覆盖率与"纯叶色"（边缘像素已还原为内部颜色，避免缩放时出现白边）。
type glyph struct {
	n       int
	cov     []float32
	r, g, b []float32
	bboxX0  int
	bboxY0  int
	bboxX1  int
	bboxY1  int
	centerX float64
	centerY float64
	bboxW   float64
}

func main() {
	srcPath := flag.String("src", "favicon.png", "图形源（支持 ICO 或 PNG，取最大尺寸）")
	outDir := flag.String("out", "icons", "图标输出目录")
	theme := flag.String("theme", "green", "配色方案，可用 -list-themes 查看全部")
	leafColor := flag.String("leaf-color", "", "覆盖叶片颜色：#RRGGBB 或 #TOP,#BOTTOM")
	leafScale := flag.Float64("leaf-scale", 0, "覆盖叶片大小比例，如 0.8 小叶 / 1.2 大叶")
	syncDirs := flag.Bool("sync", false, "生成后同步到各应用图标目录")
	syncApps := flag.Bool("sync-apps", false, "按端分配主题同步：ruby 客户端 / royal 服务端 / slate IDC / amber 收银端 / sprout 移动端")
	previewOnly := flag.Bool("preview-only", false, "只生成预览图 preview.png（用于对比配色）")
	previewAll := flag.Bool("preview-all", false, "生成全部主题的分组多图预览到 <out>/<theme>/ 与 icon-themes.html")
	banner := flag.Bool("banner", false, "生成三叶芽横向横幅 banner.png（官网风格 1200×400，GitHub README 展示）")
	listThemes := flag.Bool("list-themes", false, "列出全部主题并退出")
	flag.Parse()

	if *listThemes {
		for _, grp := range groups {
			fmt.Printf("[%s] %s\n", grp.name, grp.desc)
			for _, name := range grp.themes {
				if p, ok := findPalette(name); ok {
					fmt.Printf("  %-12s %-10s %s\n", p.name, p.label, p.desc)
				}
			}
		}
		return
	}

	p, ok := findPalette(*theme)
	if !ok {
		names := make([]string, 0, len(palettes))
		for _, pp := range palettes {
			names = append(names, pp.name+"("+pp.label+")")
		}
		log.Fatalf("未知配色 %q，可选：%s", *theme, strings.Join(names, " / "))
	}
	if *leafColor != "" {
		top, bottom, err := parseLeafColor(*leafColor)
		if err != nil {
			log.Fatalf("解析 -leaf-color 失败: %v", err)
		}
		p.glyphTop, p.glyphBot = top, bottom
	}
	if *leafScale > 0 {
		p.leafScale = *leafScale
	}
	pal = p

	if *previewAll {
		applyOverrides(*leafColor, *leafScale)
		if err := generateAllPreviews(gMustLoad(*srcPath), *outDir); err != nil {
			log.Fatalf("生成分组预览失败: %v", err)
		}
		return
	}

	g, err := loadGlyph(*srcPath)
	if err != nil {
		log.Fatalf("读取图形源失败: %v", err)
	}

	if *syncApps {
		if err := syncAppsByTheme(g); err != nil {
			log.Fatalf("按端同步图标失败: %v", err)
		}
		if err := syncAndroidLauncher(g); err != nil {
			log.Fatalf("同步 Android 启动图标失败: %v", err)
		}
		return
	}

	if *previewOnly {
		// -out 以 .png 结尾时直接写到该文件，否则写到 <out>/preview.png。
		dst := filepath.Join(*outDir, "preview.png")
		if strings.HasSuffix(strings.ToLower(*outDir), ".png") {
			dst = *outDir
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			log.Fatalf("创建输出目录失败: %v", err)
		}
		if err := writePNG(dst, buildPreview(g)); err != nil {
			log.Fatalf("写入预览图失败: %v", err)
		}
		fmt.Printf("预览图已生成：%s（配色 %s %s）\n", dst, pal.name, pal.label)
		return
	}

	if *banner {
		// 横幅写入 <out>/banner.png，并同步到 docs/images/ 供 README 引用。
		dst := filepath.Join(*outDir, "banner.png")
		if strings.HasSuffix(strings.ToLower(*outDir), ".png") {
			dst = *outDir
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			log.Fatalf("创建输出目录失败: %v", err)
		}
		img, err := buildBanner(g)
		if err != nil {
			log.Fatalf("生成横幅失败: %v", err)
		}
		if err := writePNG(dst, img); err != nil {
			log.Fatalf("写入横幅失败: %v", err)
		}
		if root, err := findRepoRoot(); err == nil {
			docPath := filepath.Join(root, "docs", "images", "banner.png")
			if data, err := os.ReadFile(dst); err == nil {
				if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err == nil {
					if err := os.WriteFile(docPath, data, 0o644); err == nil {
						fmt.Printf("已同步：%s\n", docPath)
					}
				}
			}
		}
		fmt.Printf("横幅已生成：%s（配色 %s %s）\n", dst, pal.name, pal.label)
		return
	}

	written, err := writeIconSet(g, *outDir, true)
	if err != nil {
		log.Fatalf("生成图标失败: %v", err)
	}
	if *syncDirs {
		if err := syncToDirs(written, *outDir, []string{
			"y-client/nbclient/c-ui/icons",
			"y-server/portal-ui/icons",
			"y-client/cashier/cmd/cashierd/web/icons",
			"y-IDC/web/public/icons",
			"y-IDC/web/dist/icons",
			"y-mobile/src/icons",
		}); err != nil {
			log.Fatalf("同步图标失败: %v", err)
		}
		if err := syncAndroidLauncher(g); err != nil {
			log.Fatalf("同步 Android 启动图标失败: %v", err)
		}
	}
}

// writeIconSet 生成一套完整图标到 outDir，返回写入的文件名（含 preview.png）。
func writeIconSet(g *glyph, outDir string, verbose bool) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	written := []string{}
	write := func(name string, img image.Image) error {
		if err := writePNG(filepath.Join(outDir, name), img); err != nil {
			return err
		}
		written = append(written, name)
		if verbose {
			fmt.Printf("  %-34s %s\n", name, describe(img))
		}
		return nil
	}
	if verbose {
		fmt.Printf("配色：%s（%s）- %s\n", pal.name, pal.label, pal.desc)
		fmt.Println("生成图标：")
	}
	for _, item := range []struct {
		name string
		size int
	}{
		{"favicon-16x16.png", 16},
		{"favicon-32x32.png", 32},
		{"favicon-48x48.png", 48},
		{"favicon-96x96.png", 96},
		{"favicon-128x128.png", 128},
		{"icon-source.png", 256},
	} {
		if err := write(item.name, renderIcon(g, item.size, modeTile)); err != nil {
			return nil, err
		}
	}
	ico := buildICO(g, []int{16, 20, 24, 32, 40, 48, 64, 128, 256})
	if err := os.WriteFile(filepath.Join(outDir, "favicon.ico"), ico, 0o644); err != nil {
		return nil, err
	}
	written = append(written, "favicon.ico")
	if verbose {
		fmt.Printf("  %-34s %d 字节（16/20/24/32/40/48/64/128/256）\n", "favicon.ico", len(ico))
	}
	for _, item := range []struct {
		name string
		size int
		mode iconMode
	}{
		{"apple-touch-icon.png", 180, modeFull},
		{"android-chrome-192x192.png", 192, modeFull},
		{"android-chrome-512x512.png", 512, modeFull},
		{"msapplication-icon-150x150.png", 150, modeFull},
		{"miniprogram-icon-144x144.png", 144, modeFull},
		{"maskable-icon-192x192.png", 192, modeMaskable},
		{"maskable-icon-512x512.png", 512, modeMaskable},
	} {
		if err := write(item.name, renderIcon(g, item.size, item.mode)); err != nil {
			return nil, err
		}
	}
	if err := write("preview.png", buildPreview(g)); err != nil {
		return nil, err
	}
	return written, nil
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("未找到仓库根目录（go.work）")
}

func syncToDirs(written []string, srcDir string, rels []string) error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	fmt.Println("同步到应用图标目录：")
	for _, rel := range rels {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			fmt.Printf(" 跳过（目录不存在）: %s\n", rel)
			continue
		}
		n := 0
		for _, name := range written {
			if name == "preview.png" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(srcDir, name))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				return err
			}
			n++
		}
		fmt.Printf(" %s（%d 个文件）\n", rel, n)
	}
	return nil
}

// androidDensities 定义 Android 启动图标密度（遵循 developer.android.com 官方图标规范）：
// legacy 启动图标 48dp 基准、自适应图标前景 108dp 基准（maskable 图形收进 66dp 安全区）。
var androidDensities = []struct {
	dir    string
	legacy int
	fg     int
}{
	{"mipmap-mdpi", 48, 108},
	{"mipmap-hdpi", 72, 162},
	{"mipmap-xhdpi", 96, 216},
	{"mipmap-xxhdpi", 144, 324},
	{"mipmap-xxxhdpi", 192, 432},
}

// syncAndroidLauncher 用同一图形源（与小程序头像同源同款）覆盖 Capacitor 生成的默认
// Android 启动图标：各密度 ic_launcher / ic_launcher_round / 自适应前景 + 品牌底色。
func syncAndroidLauncher(g *glyph) error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	res := filepath.Join(root, filepath.FromSlash("y-mobile/android/app/src/main/res"))
	bg := pal.stops[0]
	hex := fmt.Sprintf("#%02X%02X%02X", int(bg[0]*255+0.5), int(bg[1]*255+0.5), int(bg[2]*255+0.5))
	for _, d := range androidDensities {
		dir := filepath.Join(res, d.dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		write := func(name string, img image.Image) error {
			return writePNG(filepath.Join(dir, name), img)
		}
		if err := write("ic_launcher.png", renderIcon(g, d.legacy, modeFull)); err != nil {
			return err
		}
		if err := write("ic_launcher_round.png", circleCrop(renderIcon(g, d.legacy, modeFull))); err != nil {
			return err
		}
		if err := write("ic_launcher_foreground.png", renderIcon(g, d.fg, modeMaskable)); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(res, "values"), 0o755); err != nil {
		return err
	}
	values := "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<resources>\n    <color name=\"ic_launcher_background\">" + hex + "</color>\n</resources>\n"
	if err := os.WriteFile(filepath.Join(res, "values", "ic_launcher_background.xml"), []byte(values), 0o644); err != nil {
		return err
	}
	fmt.Printf(" Android 启动图标已写入 y-mobile/android/app/src/main/res（底色 %s，与小程序头像同源）\n", hex)
	return nil
}

// circleCrop 把满版方图裁成圆形（ic_launcher_round，Android 官方圆形启动图标）。
func circleCrop(src image.Image) image.Image {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	r := float64(w) / 2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= r*r {
				dst.Set(x, y, color.NRGBAModel.Convert(src.At(x, y)))
			}
		}
	}
	return dst
}

// appTheme 定义每个端使用的图标主题；IDC 的 public 与 dist 是同一端的两份副本。
type appTheme struct {
	label string
	theme string
	dirs  []string
	// extras 额外拷贝：生成文件名 → 仓库相对目标路径（如 Wails 窗口图标）。
	extras map[string]string
}

// mobileTheme 是移动端的专属主题（与主副本/横幅的 green 区分）。
const mobileTheme = "sprout"

var appThemes = []appTheme{
	{label: "客户端", theme: "ruby", dirs: []string{"y-client/nbclient/c-ui/icons"}},
	{label: "服务端", theme: "royal", dirs: []string{"y-server/portal-ui/icons"}},
	{label: "IDC", theme: "slate", dirs: []string{"y-IDC/web/public/icons", "y-IDC/web/dist/icons"}},
	{label: "收银端", theme: "amber", dirs: []string{"y-client/cashier/cmd/cashier/web/icons"},
		extras: map[string]string{
			"favicon.ico":     "y-client/cashier/ui/icon.ico",
			"icon-source.png": "y-client/cashier/ui/icon.png",
		}},
	{label: "移动端", theme: mobileTheme, dirs: []string{"y-mobile/src/icons"}},
}

// syncAppsByTheme 一次生成四套主题，分别同步到各端；tools/icongen/icons/ 为 green 默认主副本。
func syncAppsByTheme(g *glyph) error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	if p, ok := findPalette("green"); ok {
		pal = p
	}
	if _, err := writeIconSet(g, filepath.Join(root, "tools", "icongen", "icons"), false); err != nil {
		return err
	}
	fmt.Println("主副本 tools/icongen/icons/：green 三叶青")
	for _, at := range appThemes {
		p, ok := findPalette(at.theme)
		if !ok {
			return fmt.Errorf("未知主题 %q", at.theme)
		}
		pal = p
		tmp, err := os.MkdirTemp("", "icongen-"+at.theme+"-")
		if err != nil {
			return err
		}
		written, err := writeIconSet(g, tmp, false)
		if err != nil {
			_ = os.RemoveAll(tmp)
			return err
		}
		for _, rel := range at.dirs {
			dir := filepath.Join(root, filepath.FromSlash(rel))
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				fmt.Printf(" 跳过（目录不存在）: %s\n", rel)
				continue
			}
			n := 0
			for _, name := range written {
				if name == "preview.png" {
					continue
				}
				data, err := os.ReadFile(filepath.Join(tmp, name))
				if err != nil {
					_ = os.RemoveAll(tmp)
					return err
				}
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
					_ = os.RemoveAll(tmp)
					return err
				}
				n++
			}
			fmt.Printf(" %s ← %s %s（%d 个文件）\n", rel, at.theme, at.label, n)
		}
		for src, dest := range at.extras {
			data, err := os.ReadFile(filepath.Join(tmp, src))
			if err != nil {
				_ = os.RemoveAll(tmp)
				return err
			}
			destPath := filepath.Join(root, filepath.FromSlash(dest))
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				_ = os.RemoveAll(tmp)
				return err
			}
			if err := os.WriteFile(destPath, data, 0o644); err != nil {
				_ = os.RemoveAll(tmp)
				return err
			}
			fmt.Printf(" %s ← %s %s\n", dest, src, at.label)
		}
		_ = os.RemoveAll(tmp)
	}
	// Android 启动图标使用移动端主题（循环结束时 pal 停在收银端，需切回移动端配色）。
	if p, ok := findPalette(mobileTheme); ok {
		pal = p
	}
	return nil
}

func describe(img image.Image) string {
	b := img.Bounds()
	alpha := false
	if nrgba, ok := img.(*image.NRGBA); ok {
		for i := 3; i < len(nrgba.Pix); i += 4 {
			if nrgba.Pix[i] != 255 {
				alpha = true
				break
			}
		}
	}
	kind := "不透明"
	if alpha {
		kind = "透明圆角"
	}
	return fmt.Sprintf("%4d×%-4d %s", b.Dx(), b.Dy(), kind)
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// ---------- 图形源读取与覆盖率重建 ----------

func loadGlyph(path string) (*glyph, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := decodeSource(raw)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	n := b.Dx()
	if b.Dy() != n {
		return nil, fmt.Errorf("图形源需为正方形，实际 %dx%d", b.Dx(), b.Dy())
	}
	g := &glyph{n: n, cov: make([]float32, n*n), r: make([]float32, n*n), g: make([]float32, n*n), b: make([]float32, n*n)}

	type px struct{ r, g, b, a float32 }
	pix := make([]px, n*n)
	hasAlpha := false
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			pix[y*n+x] = px{float32(c.R), float32(c.G), float32(c.B), float32(c.A)}
			if c.A < 250 {
				hasAlpha = true
			}
		}
	}

	if hasAlpha {
		// 带透明通道的源：覆盖率取 alpha；颜色向邻近不透明像素外扩，避免采样白边。
		queue := make([]int, 0, n*n)
		seen := make([]bool, n*n)
		for i, p := range pix {
			g.cov[i] = p.a / 255
			if p.a > 0 {
				g.r[i], g.g[i], g.b[i] = p.r, p.g, p.b
				if p.a > 240 {
					queue = append(queue, i)
					seen[i] = true
				}
			}
		}
		bfs(n, queue, seen, func(i, j int) {
			g.r[j], g.g[j], g.b[j] = g.r[i], g.g[i], g.b[i]
		})
	} else {
		// 白底抗锯齿源：把每个像素还原为覆盖率和纯叶色。
		// 1) 背景判定：接近纯白。
		isBG := make([]bool, n*n)
		ink := make([]float32, n*n)
		for i, p := range pix {
			d := math.Max(float64(255-p.r), math.Max(float64(255-p.g), float64(255-p.b)))
			ink[i] = float32(d)
			if d < 12 {
				isBG[i] = true
			}
		}
		// 2) 内部像素：自身及 8 邻域都不在背景。
		interior := make([]bool, n*n)
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				i := y*n + x
				if isBG[i] {
					continue
				}
				ok := true
				for dy := -1; dy <= 1 && ok; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= n || ny >= n {
							continue
						}
						if isBG[ny*n+nx] {
							ok = false
							break
						}
					}
				}
				interior[i] = ok
			}
		}
		// 3) 从内部像素 BFS，为每个像素找最近的纯叶色。
		queue := make([]int, 0, n*n)
		seen := make([]bool, n*n)
		for i := range pix {
			if interior[i] {
				g.cov[i] = 1
				g.r[i], g.g[i], g.b[i] = pix[i].r, pix[i].g, pix[i].b
				queue = append(queue, i)
				seen[i] = true
			}
		}
		bfs(n, queue, seen, func(i, j int) {
			g.r[j], g.g[j], g.b[j] = g.r[i], g.g[i], g.b[i]
		})
		// 4) 边缘像素：P = (1-a)W + aC 反解覆盖率 a。
		for i, p := range pix {
			if interior[i] || isBG[i] {
				continue
			}
			wr, wg, wb := 255-g.r[i], 255-g.g[i], 255-g.b[i]
			den := wr*wr + wg*wg + wb*wb
			if den < 1 {
				continue
			}
			num := (255-p.r)*wr + (255-p.g)*wg + (255-p.b)*wb
			a := num / den
			if a < 0 {
				a = 0
			} else if a > 1 {
				a = 1
			}
			g.cov[i] = a
		}
	}

	// 包围盒（按覆盖率 50% 轮廓计算）。
	g.bboxX0, g.bboxY0, g.bboxX1, g.bboxY1 = n, n, -1, -1
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if g.cov[y*n+x] >= 0.5 {
				if x < g.bboxX0 {
					g.bboxX0 = x
				}
				if x > g.bboxX1 {
					g.bboxX1 = x
				}
				if y < g.bboxY0 {
					g.bboxY0 = y
				}
				if y > g.bboxY1 {
					g.bboxY1 = y
				}
			}
		}
	}
	if g.bboxX1 < g.bboxX0 {
		return nil, fmt.Errorf("图形源中没有找到有效图形")
	}
	g.centerX = float64(g.bboxX0+g.bboxX1+1) / 2
	g.centerY = float64(g.bboxY0+g.bboxY1+1) / 2
	g.bboxW = float64(g.bboxX1 - g.bboxX0 + 1)
	return g, nil
}

// bfs 8 邻域广度优先，把 i 的数据传播到 j。
func bfs(n int, queue []int, seen []bool, copyFrom func(i, j int)) {
	dirs := [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		cx, cy := cur%n, cur/n
		for _, d := range dirs {
			nx, ny := cx+d[0], cy+d[1]
			if nx < 0 || ny < 0 || nx >= n || ny >= n {
				continue
			}
			ni := ny*n + nx
			if seen[ni] {
				continue
			}
			seen[ni] = true
			copyFrom(cur, ni)
			queue = append(queue, ni)
		}
	}
}

func decodeSource(raw []byte) (image.Image, error) {
	// ICO: 00 00 01 00，选最大尺寸条目。
	if len(raw) > 6 && raw[0] == 0 && raw[1] == 0 && raw[2] == 1 && raw[3] == 0 {
		count := int(binary.LittleEndian.Uint16(raw[4:6]))
		bestOff, bestSize, bestArea := 0, 0, -1
		for i := 0; i < count; i++ {
			o := 6 + i*16
			if o+16 > len(raw) {
				break
			}
			w := int(raw[o])
			if w == 0 {
				w = 256
			}
			h := int(raw[o+1])
			if h == 0 {
				h = 256
			}
			size := int(binary.LittleEndian.Uint32(raw[o+8 : o+12]))
			off := int(binary.LittleEndian.Uint32(raw[o+12 : o+16]))
			if off+size <= len(raw) && w*h > bestArea {
				bestArea, bestOff, bestSize = w*h, off, size
			}
		}
		if bestArea > 0 {
			data := raw[bestOff : bestOff+bestSize]
			if bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
				return png.Decode(bytes.NewReader(data))
			}
		}
	}
	if bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'}) {
		return png.Decode(bytes.NewReader(raw))
	}
	return nil, fmt.Errorf("不支持的源文件格式（需要 ICO 或 PNG）")
}

// ---------- 采样 ----------

func catmull(p0, p1, p2, p3, t float32) float32 {
	t2, t3 := t*t, t*t*t
	return 0.5 * ((2 * p1) + (-p0+p2)*t + (2*p0-5*p1+4*p2-p3)*t2 + (-p0+3*p1-3*p2+p3)*t3)
}

// sampleCubic 在字段上做 Catmull-Rom 采样，fx/fy 以"像素中心在 i+0.5"的坐标传入。
func sampleCubic(f []float32, n int, fx, fy float32, clamp01 bool) float32 {
	x := fx - 0.5
	y := fy - 0.5
	ix, iy := int(math.Floor(float64(x))), int(math.Floor(float64(y)))
	tx, ty := x-float32(ix), y-float32(iy)
	at := func(xx, yy int) float32 {
		if xx < 0 {
			xx = 0
		} else if xx >= n {
			xx = n - 1
		}
		if yy < 0 {
			yy = 0
		} else if yy >= n {
			yy = n - 1
		}
		return f[yy*n+xx]
	}
	rows := [4]float32{}
	for r := 0; r < 4; r++ {
		yy := iy - 1 + r
		rows[r] = catmull(at(ix-1, yy), at(ix, yy), at(ix+1, yy), at(ix+2, yy), tx)
	}
	v := catmull(rows[0], rows[1], rows[2], rows[3], ty)
	if clamp01 {
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
	}
	return v
}

// glyphAlpha 计算画布坐标 (u,v) 处的图形覆盖率（0..1），边缘做锐化重建，得到矢量级抗锯齿轮廓。
// frac 为图形宽度占画布的比例；grow 为轮廓外扩量（小尺寸加粗用）。
func glyphAlpha(g *glyph, u, v, frac, grow float64) float32 {
	span := g.bboxW / frac // 每单位画布对应的源像素数
	sx := g.centerX + (u-0.5)*span
	sy := g.centerY + (v-0.5)*span
	if sx < -2 || sy < -2 || sx > float64(g.n)+2 || sy > float64(g.n)+2 {
		return 0
	}
	c := sampleCubic(g.cov, g.n, float32(sx), float32(sy), true)
	thr := float32(0.5 - grow)
	const band = float32(0.055)
	t := (c - (thr - band)) / (2 * band)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// ---------- 底板与合成 ----------

type iconMode int

const (
	modeTile     iconMode = iota // 透明圆角底板
	modeFull                     // 满版不透明方图（平台裁切）
	modeMaskable                 // 满版不透明，图形收进安全区
)

type rgb [3]float64

func hexRGB(v uint32) rgb {
	return rgb{float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255}
}

// palette 描述一套图标配色：三段对角渐变底板 + 叶片上下微渐变颜色。
// leafScale 控制叶片相对底板的占比（1 为默认），用于小叶/大叶变体。
// 叶色不再限定白色：深底板配浅叶，浅底板配深叶，均保证足够对比度。
type palette struct {
	name      string
	label     string
	desc      string
	stops     [3]rgb
	glyphTop  rgb
	glyphBot  rgb
	sheen     float64
	leafScale float64
}

var palettes = []palette{
	// —— 自然绿系 ——
	{
		name: "green", label: "三叶青",
		desc:     "嫩叶绿 → 翡翠绿 → 青碧，清新自然（当前应用）",
		stops:    [3]rgb{hexRGB(0x1FA55E), hexRGB(0x119B7A), hexRGB(0x0C8F96)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xEEFFF4), sheen: 0.16,
	},
	{
		name: "sprout", label: "嫩叶绿",
		desc:     "深翠底板 + 嫩芽黄绿叶片，叶子更鲜嫩，春天的第一抹新绿",
		stops:    [3]rgb{hexRGB(0x2E8B57), hexRGB(0x1F9D6B), hexRGB(0x138A80)},
		glyphTop: hexRGB(0xE6FFA8), glyphBot: hexRGB(0xA8E86A), sheen: 0.18,
	},
	{
		name: "forest", label: "深森绿",
		desc:     "墨绿 → 深林 → 暗松绿底板，配雾白叶片，沉稳有质感",
		stops:    [3]rgb{hexRGB(0x0B5D3B), hexRGB(0x0A4F3C), hexRGB(0x073B36)},
		glyphTop: hexRGB(0xF2FFF0), glyphBot: hexRGB(0xC9F2BE), sheen: 0.12,
	},
	{
		name: "mint", label: "薄荷青",
		desc:     "薄荷绿 → 青碧 → 海蓝，清凉通透，适合清爽的界面风格",
		stops:    [3]rgb{hexRGB(0x35C9A0), hexRGB(0x16B398), hexRGB(0x0B8F96)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xE6FFF9), sheen: 0.20,
	},
	// —— 科技风 ——
	{
		name: "tech", label: "深空科技",
		desc:     "深空蓝 → 宝石蓝 → 电光蓝，冰蓝叶片，克制而有未来感",
		stops:    [3]rgb{hexRGB(0x0F2A5C), hexRGB(0x123E7A), hexRGB(0x0B6FA8)},
		glyphTop: hexRGB(0xF2FAFF), glyphBot: hexRGB(0x8CE4FF), sheen: 0.22,
	},
	{
		name: "blue", label: "蓝青科技",
		desc:     "沿用原 logo 的深蓝→青蓝基因，稳重专业，偏企业后台气质",
		stops:    [3]rgb{hexRGB(0x2F66DB), hexRGB(0x1E7FC8), hexRGB(0x1497B0)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xECF9FF), sheen: 0.16,
	},
	{
		name: "cyber", label: "赛博霓虹",
		desc:     "午夜紫 → 电光紫 → 霓虹青，荧光青叶片，电竞与夜间场景更出挑",
		stops:    [3]rgb{hexRGB(0x1B0B4A), hexRGB(0x4B1D9E), hexRGB(0x0E7BA6)},
		glyphTop: hexRGB(0xF4ECFF), glyphBot: hexRGB(0x71F5E4), sheen: 0.24,
	},
	{
		name: "neon", label: "霓虹酷炫",
		desc:     "紫罗兰 → 电光蓝 → 霓虹青，白叶高对比，年轻有个性",
		stops:    [3]rgb{hexRGB(0x7C3AED), hexRGB(0x4A46E0), hexRGB(0x0D97BC)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xEAF2FF), sheen: 0.20,
	},
	{
		name: "aurora", label: "极光幻彩",
		desc:     "深海蓝 → 青碧 → 紫罗兰，冰青叶片，像极光一样的冷色调渐变",
		stops:    [3]rgb{hexRGB(0x103C6B), hexRGB(0x1E8C87), hexRGB(0x6B46A8)},
		glyphTop: hexRGB(0xF0FDFF), glyphBot: hexRGB(0xA8EAFF), sheen: 0.22,
	},
	// —— 温馨暖色 ——
	{
		name: "warm", label: "暖阳温馨",
		desc:     "琥珀橙 → 珊瑚 → 莓红，温暖亲切，适合前台/收银等顾客场景",
		stops:    [3]rgb{hexRGB(0xDB742A), hexRGB(0xD4593F), hexRGB(0xC64A6E)},
		glyphTop: hexRGB(0xFFFDF8), glyphBot: hexRGB(0xFFF0DE), sheen: 0.18,
	},
	{
		name: "sunset", label: "落日橘",
		desc:     "暖金 → 橘红 → 玫瑰紫，奶白叶片，明亮友好不沉闷",
		stops:    [3]rgb{hexRGB(0xF2A03D), hexRGB(0xE4654B), hexRGB(0xA83C7A)},
		glyphTop: hexRGB(0xFFFBF2), glyphBot: hexRGB(0xFFE7D0), sheen: 0.22,
	},
	// —— 叶片换色（底板不变，叶子改色）——
	{
		name: "leaf-gold", label: "金叶",
		desc:     "深绿底板 + 金色叶片，精致高级，适合会员/尊享版视觉",
		stops:    [3]rgb{hexRGB(0x2F6E5B), hexRGB(0x1D5C55), hexRGB(0x114B4A)},
		glyphTop: hexRGB(0xFFF0BE), glyphBot: hexRGB(0xF2C24E), sheen: 0.16,
	},
	{
		name: "leaf-ice", label: "冰叶",
		desc:     "深蓝底板 + 冰晶蓝叶片，清透冷冽，科技感更强",
		stops:    [3]rgb{hexRGB(0x0B6E8C), hexRGB(0x0B5A8A), hexRGB(0x16427A)},
		glyphTop: hexRGB(0xEAFDFF), glyphBot: hexRGB(0x8FDCFF), sheen: 0.20,
	},
	{
		name: "leaf-coral", label: "珊瑚叶",
		desc:     "深莓紫底板 + 珊瑚粉叶片，柔和有温度，适合女性向/生活化产品",
		stops:    [3]rgb{hexRGB(0x7A3B56), hexRGB(0x6A2F4A), hexRGB(0x4C254A)},
		glyphTop: hexRGB(0xFFEAE0), glyphBot: hexRGB(0xFF9E8A), sheen: 0.16,
	},
	// —— 叶片尺寸（配色沿用三叶青，只改变叶子占比）——
	{
		name: "leaf-small", label: "小叶",
		desc:     "叶片缩到约 78%，底板留白更多，更精致克制",
		stops:    [3]rgb{hexRGB(0x1FA55E), hexRGB(0x119B7A), hexRGB(0x0C8F96)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xEEFFF4), sheen: 0.16, leafScale: 0.78,
	},
	{
		name: "leaf-large", label: "大叶",
		desc:     "叶片放大到约 118%，视觉更饱满有力，远看更醒目",
		stops:    [3]rgb{hexRGB(0x1FA55E), hexRGB(0x119B7A), hexRGB(0x0C8F96)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xEEFFF4), sheen: 0.16, leafScale: 1.18,
	},
	// —— 纯色底板（统一白叶）——
	{
		name: "ruby", label: "宝石红",
		desc:     "深酒红 → 玫红 → 绯红，白色叶片，热烈醒目",
		stops:    [3]rgb{hexRGB(0x8E1B3F), hexRGB(0xB32450), hexRGB(0xD13A63)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xFFECF1), sheen: 0.18,
	},
	{
		name: "royal", label: "皇家紫",
		desc:     "深紫 → 亮紫 → 薰衣草紫，白色叶片，优雅有辨识度",
		stops:    [3]rgb{hexRGB(0x4A2A8C), hexRGB(0x6B3FB5), hexRGB(0x8A5BD6)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xF1E9FF), sheen: 0.20,
	},
	{
		name: "slate", label: "石墨蓝灰",
		desc:     "深石板灰 → 钢蓝灰 → 雾蓝，白色叶片，低调耐看",
		stops:    [3]rgb{hexRGB(0x2F4054), hexRGB(0x42566E), hexRGB(0x5E7896)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xECF3FA), sheen: 0.14,
	},
	{
		name: "amber", label: "琥珀棕",
		desc:     "深琥珀 → 焦糖金 → 古铜，白色叶片，复古温暖",
		stops:    [3]rgb{hexRGB(0x7A3F05), hexRGB(0x9A5A08), hexRGB(0xB8700C)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xFFF3DC), sheen: 0.18,
	},
	{
		name: "ink", label: "墨夜黑",
		desc:     "近黑 → 深青灰 → 蓝灰，白色叶片，极简沉稳",
		stops:    [3]rgb{hexRGB(0x111820), hexRGB(0x1E2A38), hexRGB(0x33475C)},
		glyphTop: hexRGB(0xFFFFFF), glyphBot: hexRGB(0xE6F1FA), sheen: 0.12,
	},
}

// groups 决定 icon-themes.html 的分组展示顺序。
type themeGroup struct {
	name   string
	desc   string
	themes []string
}

var groups = []themeGroup{
	{name: "nature", desc: "自然绿系 · 嫩叶与深森绿，最贴近「三叶芽」的品牌语义", themes: []string{"green", "sprout", "forest", "mint"}},
	{name: "tech", desc: "科技风 · 深空蓝、赛博霓虹与极光，冷色调更有未来感", themes: []string{"tech", "blue", "cyber", "neon", "aurora"}},
	{name: "warm", desc: "温馨暖色 · 面向顾客场景，亲切明亮", themes: []string{"warm", "sunset"}},
	{name: "leaf-color", desc: "叶片换色 · 底板不变，只把三叶换成金、冰、珊瑚色", themes: []string{"leaf-gold", "leaf-ice", "leaf-coral"}},
	{name: "leaf-size", desc: "叶片尺寸 · 同一配色下的小叶与大叶，改变留白比例", themes: []string{"leaf-small", "leaf-large"}},
	{name: "solid", desc: "纯色底板 · 统一白色叶片，底色换成红/紫/灰/棕/黑", themes: []string{"ruby", "royal", "slate", "amber", "ink"}},
}

// 当前生效的配色，由 -theme 选择。
var pal = palettes[0]

func findPalette(name string) (palette, bool) {
	for _, p := range palettes {
		if p.name == name {
			return p, true
		}
	}
	return palette{}, false
}

func gMustLoad(path string) *glyph {
	g, err := loadGlyph(path)
	if err != nil {
		log.Fatalf("读取图形源失败: %v", err)
	}
	return g
}

// applyOverrides 把命令行的叶色/叶大小覆盖应用到全部主题（-preview-all 时用于批量对比）。
func applyOverrides(colorArg string, scale float64) {
	if colorArg == "" && scale <= 0 {
		return
	}
	top, bottom := rgb{}, rgb{}
	if colorArg != "" {
		var err error
		top, bottom, err = parseLeafColor(colorArg)
		if err != nil {
			log.Fatalf("解析 -leaf-color 失败: %v", err)
		}
	}
	for i := range palettes {
		if colorArg != "" {
			palettes[i].glyphTop, palettes[i].glyphBot = top, bottom
		}
		if scale > 0 {
			palettes[i].leafScale = scale
		}
	}
}

// parseLeafColor 接受 #RRGGBB 或 #RRGGBB,#RRGGBB（顶色,底色）。
func parseLeafColor(arg string) (rgb, rgb, error) {
	parts := strings.Split(arg, ",")
	if len(parts) > 2 {
		return rgb{}, rgb{}, fmt.Errorf("格式应为 #RRGGBB 或 #RRGGBB,#RRGGBB")
	}
	parse := func(s string) (rgb, error) {
		s = strings.TrimSpace(s)
		if !strings.HasPrefix(s, "#") || len(s) != 7 {
			return rgb{}, fmt.Errorf("颜色 %q 应为 #RRGGBB", s)
		}
		var v uint32
		if _, err := fmt.Sscanf(s[1:], "%06X", &v); err != nil {
			return rgb{}, fmt.Errorf("颜色 %q 无效: %v", s, err)
		}
		return hexRGB(v), nil
	}
	top, err := parse(parts[0])
	if err != nil {
		return rgb{}, rgb{}, err
	}
	bottom := top
	if len(parts) == 2 {
		bottom, err = parse(parts[1])
		if err != nil {
			return rgb{}, rgb{}, err
		}
	}
	return top, bottom, nil
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

// tileColor 计算底板颜色（含 135° 渐变与左上柔光）。
func tileColor(u, v float64) (r, g, b float64) {
	stops := pal.stops
	t := clamp01(((u-0.5)+(v-0.5))/1.25 + 0.5)
	// 柔和曲线，避免中段发灰。
	t = t*t*(3-2*t)*0.35 + t*0.65
	if t < 0.5 {
		k := t / 0.5
		r = lerp(stops[0][0], stops[1][0], k)
		g = lerp(stops[0][1], stops[1][1], k)
		b = lerp(stops[0][2], stops[1][2], k)
	} else {
		k := (t - 0.5) / 0.5
		r = lerp(stops[1][0], stops[2][0], k)
		g = lerp(stops[1][1], stops[2][1], k)
		b = lerp(stops[1][2], stops[2][2], k)
	}
	// 左上角柔光，让底板更通透有层次。
	dx, dy := u-0.18, v-0.10
	d := math.Sqrt(dx*dx+dy*dy) / 0.72
	if d < 1 {
		a := (1 - d) * (1 - d) * pal.sheen
		r = lerp(r, 1, a)
		g = lerp(g, 1, a)
		b = lerp(b, 1, a)
	}
	return
}

// roundedRectAlpha 返回像素级圆角矩形覆盖（抗锯齿）。
func roundedRectAlpha(u, v float64, size int, radiusFrac float64) float64 {
	px := (u - 0.5) * float64(size)
	py := (v - 0.5) * float64(size)
	half := float64(size) / 2
	rr := radiusFrac * float64(size)
	qx, qy := math.Abs(px)-(half-rr), math.Abs(py)-(half-rr)
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	dist := math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(qx, qy), 0) - rr // 负值在内部
	return clamp01(0.5 - dist)
}

func renderIcon(g *glyph, size int, mode iconMode) *image.NRGBA {
	frac := 0.66
	grow := 0.0
	switch mode {
	case modeFull:
		frac = 0.64
	case modeMaskable:
		frac = 0.60
	case modeTile:
		// 小尺寸光学补偿：放大图形、略微加粗，保证 16/24/32px 任务栏与标签页清晰。
		switch {
		case size <= 24:
			frac, grow = 0.75, -0.01
		case size <= 40:
			frac, grow = 0.71, 0.02
		case size <= 64:
			frac, grow = 0.68, 0.01
		}
	}

	// 叶形变体：按比例整体缩放叶片，保持各模式原有光学补偿。
	scale := pal.leafScale
	if scale <= 0 {
		scale = 1
	}
	frac *= scale

	const radiusFrac = 0.225
	borderW := math.Max(0.75, float64(size)*0.006) // 内侧描边宽度（像素）
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	// 4×4 超采样：图形轮廓在子像素处求值后平均，得到平滑抗锯齿。
	const ss = 4
	const invSamples = 1.0 / float64(ss*ss)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var ar, ag, ab float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/ss) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)/ss) / float64(size)
					r, gg, b := tileColor(u, v)
					ga := float64(glyphAlpha(g, u, v, frac, grow))
					if ga > 0 {
						// 图形用近白色微渐变：顶部纯白、底部略带主题冷/暖调，保持通透不发灰。
						tr := lerp(pal.glyphTop[0], pal.glyphBot[0], v)
						tg := lerp(pal.glyphTop[1], pal.glyphBot[1], v)
						tb := lerp(pal.glyphTop[2], pal.glyphBot[2], v)
						r = lerp(r, tr, ga)
						gg = lerp(gg, tg, ga)
						b = lerp(b, tb, ga)
					}
					ar += r
					ag += gg
					ab += b
				}
			}
			ar *= invSamples
			ag *= invSamples
			ab *= invSamples

			alpha := 1.0
			if mode == modeTile {
				u := (float64(x) + 0.5) / float64(size)
				v := (float64(y) + 0.5) / float64(size)
				alpha = roundedRectAlpha(u, v, size, radiusFrac)
				// 内侧细描边：浅色背景上也能看清底板边界。
				px := (u - 0.5) * float64(size)
				py := (v - 0.5) * float64(size)
				half := float64(size) / 2
				rr := radiusFrac * float64(size)
				qx, qy := math.Abs(px)-(half-rr), math.Abs(py)-(half-rr)
				ox, oy := math.Max(qx, 0), math.Max(qy, 0)
				d := math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(qx, qy), 0) - rr
				bc := clamp01((d+borderW+0.5)/1.0) * (1 - clamp01(d+0.5)) // 仅内侧
				if bc > 0 {
					// 上半偏白高光、下半偏深压边，形成克制的立体边。
					hi := clamp01(1 - v)
					br := lerp(0.04, 1.0, hi)
					bg := lerp(0.16, 1.0, hi)
					bb := lerp(0.32, 1.0, hi)
					ba := lerp(0.22, 0.26, hi)
					ar = lerp(ar, br, bc*ba)
					ag = lerp(ag, bg, bc*ba)
					ab = lerp(ab, bb, bc*ba)
				}
			}

			i := (y*size + x) * 4
			img.Pix[i] = uint8(clamp01(ar)*255 + 0.5)
			img.Pix[i+1] = uint8(clamp01(ag)*255 + 0.5)
			img.Pix[i+2] = uint8(clamp01(ab)*255 + 0.5)
			img.Pix[i+3] = uint8(clamp01(alpha)*255 + 0.5)
		}
	}
	return img
}

// ---------- 三叶芽横幅（GitHub README） ----------

// loadCJKFonts 依次尝试系统中文字体，返回 (常规, 粗体) 字体；找不到返回 nil（横幅退化为纯图形）。
func loadCJKFonts() (regular, bold *opentype.Font) {
	load := func(paths []string) *opentype.Font {
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if strings.HasSuffix(strings.ToLower(p), ".ttc") {
				col, err := opentype.ParseCollection(data)
				if err != nil {
					continue
				}
				f, err := col.Font(0)
				if err != nil {
					continue
				}
				return f
			}
			f, err := opentype.Parse(data)
			if err != nil {
				continue
			}
			return f
		}
		return nil
	}
	regular = load([]string{
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\simhei.ttf`,
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/System/Library/Fonts/PingFang.ttc",
	})
	bold = load([]string{
		`C:\Windows\Fonts\msyhbd.ttc`,
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
		"/System/Library/Fonts/PingFang.ttc",
	})
	if bold == nil {
		bold = regular
	}
	return
}

// blendIcon 把渲染好的图标（含透明背景）按 Over 模式合成到横幅上。
func blendIcon(dst *image.RGBA, src *image.NRGBA, x0, y0 int) {
	r := image.Rect(x0, y0, x0+src.Bounds().Dx(), y0+src.Bounds().Dy())
	draw.Draw(dst, r, src, image.Point{}, draw.Over)
}

// buildBanner 生成三叶芽横向横幅（官网风格，1200×400）：深藏青 → 青绿对角渐变底板、
// 左侧发光浅色图标卡（绿→蓝渐变叶片）+ 品牌大标题、青色副标题与一行产品描述、
// 右侧网络节点点缀，简约大方，用于 GitHub README 顶部展示。
func buildBanner(g *glyph) (image.Image, error) {
	const w, h = 1200, 400
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	// 官网配色：左上深藏青 → 中段深青 → 右下青绿，右上荧光青柔光。
	navy := [3]float64{0x0a / 255.0, 0x14 / 255.0, 0x28 / 255.0}     // #0A1428
	deepTeal := [3]float64{0x0e / 255.0, 0x3c / 255.0, 0x4a / 255.0} // #0E3C4A
	teal := [3]float64{0x21 / 255.0, 0x7d / 255.0, 0x72 / 255.0}     // #217D72
	mint := [3]float64{0x35, 0xe8, 0xc8}                             // 荧光青薄荷绿
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / w
			v := (float64(y) + 0.5) / h
			// 对角三段渐变。
			t := clamp01(u*0.62 + v*0.52 - 0.08)
			var r, gg, b float64
			if t < 0.5 {
				k := t / 0.5
				r = lerp(navy[0], deepTeal[0], k)
				gg = lerp(navy[1], deepTeal[1], k)
				b = lerp(navy[2], deepTeal[2], k)
			} else {
				k := (t - 0.5) / 0.5
				r = lerp(deepTeal[0], teal[0], k)
				gg = lerp(deepTeal[1], teal[1], k)
				b = lerp(deepTeal[2], teal[2], k)
			}
			// 右上角荧光青柔光泛光。
			dx, dy := u-0.88, v-0.08
			d := math.Sqrt(dx*dx+dy*dy) / 0.55
			if d < 1 {
				k := (1 - d) * (1 - d) * 0.30
				r = lerp(r, mint[0]/255, k)
				gg = lerp(gg, mint[1]/255, k)
				b = lerp(b, mint[2]/255, k)
			}
			// 图标后方柔光晕，让浅色图标卡从深色底上「浮」出来。
			hx, hy := (u*w-210)/190, (v*h-198)/190
			hd := math.Sqrt(hx*hx + hy*hy)
			if hd < 1 {
				k := (1 - hd) * (1 - hd) * 0.10
				r = lerp(r, 0.86, k)
				gg = lerp(gg, 0.99, k)
				b = lerp(b, 0.95, k)
			}
			// 左下角压暗，增强层次。
			dx, dy = u-0.02, v-1.1
			d = math.Sqrt(dx*dx+dy*dy) / 0.75
			if d < 1 {
				k := (1 - d) * (1 - d) * 0.30
				r = lerp(r, 0, k)
				gg = lerp(gg, 0.02, k)
				b = lerp(b, 0.06, k)
			}
			img.SetRGBA(x, y, color.RGBA{
				uint8(clamp01(r)*255 + 0.5),
				uint8(clamp01(gg)*255 + 0.5),
				uint8(clamp01(b)*255 + 0.5),
				255,
			})
		}
	}

	// 局部混色小工具：把 (x,y) 像素向目标色按系数 k 混合。
	mix := func(x, y int, tr, tg, tb, k float64) {
		c := img.RGBAAt(x, y)
		img.SetRGBA(x, y, color.RGBA{
			uint8(clamp01(lerp(float64(c.R)/255, tr, k))*255 + 0.5),
			uint8(clamp01(lerp(float64(c.G)/255, tg, k))*255 + 0.5),
			uint8(clamp01(lerp(float64(c.B)/255, tb, k))*255 + 0.5),
			c.A,
		})
	}

	// 右上角网络节点点缀：细连线 + 发光圆点（低透明度，不抢主体）。
	type netPt struct{ x, y float64 }
	nodes := []netPt{{760, 74}, {905, 98}, {985, 58}, {1066, 40}, {1148, 92}, {1034, 134}, {1184, 164}, {1106, 196}}
	edges := [][2]int{{2, 1}, {1, 0}, {2, 3}, {3, 4}, {2, 5}, {5, 6}, {6, 4}, {5, 7}, {7, 6}}
	for _, e := range edges {
		a, bpt := nodes[e[0]], nodes[e[1]]
		vx, vy := bpt.x-a.x, bpt.y-a.y
		l2 := vx*vx + vy*vy
		minx, maxx := math.Min(a.x, bpt.x), math.Max(a.x, bpt.x)
		miny, maxy := math.Min(a.y, bpt.y), math.Max(a.y, bpt.y)
		for y := int(miny) - 1; y <= int(maxy)+1; y++ {
			for x := int(minx) - 1; x <= int(maxx)+1; x++ {
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				px, py := float64(x)+0.5, float64(y)+0.5
				tt := clamp01(((px-a.x)*vx + (py-a.y)*vy) / l2)
				cx, cy := a.x+tt*vx, a.y+tt*vy
				if math.Sqrt((px-cx)*(px-cx)+(py-cy)*(py-cy)) <= 0.7 {
					mix(x, y, 1, 1, 1, 0.10)
				}
			}
		}
	}
	for i, npt := range nodes {
		r := 2.6
		col := [3]float64{1, 1, 1}
		k := 0.42
		if i%3 == 0 {
			col = [3]float64{mint[0] / 255, mint[1] / 255, mint[2] / 255}
			k = 0.62
		}
		for y := int(npt.y) - 5; y <= int(npt.y)+5; y++ {
			for x := int(npt.x) - 5; x <= int(npt.x)+5; x++ {
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				dx, dy := float64(x)+0.5-npt.x, float64(y)+0.5-npt.y
				d := math.Sqrt(dx*dx + dy*dy)
				if d <= r {
					mix(x, y, col[0], col[1], col[2], k)
				} else if d <= r+2.2 { // 柔光外圈
					mix(x, y, col[0], col[1], col[2], (1-(d-r)/2.2)*0.18)
				}
			}
		}
	}

	// 左侧主图标：浅青白圆角底板 + 绿→蓝渐变叶片（官网卡片样式），置于柔光晕中心。
	saved := pal
	pal = palette{
		name: "banner", label: "横幅图标",
		stops:    [3]rgb{hexRGB(0xF4FFFC), hexRGB(0xE2F8F2), hexRGB(0xD6F1EA)},
		glyphTop: hexRGB(0x82D96B), glyphBot: hexRGB(0x3E9FD8), sheen: 0.22,
	}
	iconImg := renderIcon(g, 220, modeTile)
	pal = saved
	blendIcon(img, iconImg, 100, 88)

	// 品牌文字：主名称「三叶芽」+ 副标题「三叶工坊软件套件」+ 一行产品描述。
	reg, bold := loadCJKFonts()
	if reg == nil {
		fmt.Println("未找到系统中文字体，横幅仅含图形（无文字）")
		return img, nil
	}
	titleFace, err := opentype.NewFace(bold, &opentype.FaceOptions{Size: 104, DPI: 72})
	if err != nil {
		return nil, err
	}
	subFace, err := opentype.NewFace(reg, &opentype.FaceOptions{Size: 40, DPI: 72})
	if err != nil {
		return nil, err
	}
	descFace, err := opentype.NewFace(reg, &opentype.FaceOptions{Size: 21, DPI: 72})
	if err != nil {
		return nil, err
	}
	title := &font.Drawer{Dst: img, Src: image.NewUniform(color.RGBA{R: 242, G: 251, B: 255, A: 255}), Face: titleFace}
	title.Dot = fixed.P(400, 193)
	title.DrawString("三叶芽")
	sub := &font.Drawer{Dst: img, Src: image.NewUniform(color.RGBA{R: 124, G: 242, B: 220, A: 255}), Face: subFace}
	sub.Dot = fixed.P(404, 255)
	sub.DrawString("三叶工坊软件套件")
	desc := &font.Drawer{Dst: img, Src: image.NewUniform(color.RGBA{R: 191, G: 217, B: 230, A: 255}), Face: descFace}
	desc.Dot = fixed.P(404, 292)
	desc.DrawString("面向网咖、网吧与电竞场馆的一体化软件套件 · 三层更新架构全链路")
	return img, nil
}

// ---------- ICO / 预览图 ----------

func buildICO(g *glyph, sizes []int) []byte {
	type entry struct {
		size int
		data []byte
	}
	entries := make([]entry, 0, len(sizes))
	for _, sz := range sizes {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, renderIcon(g, sz, modeTile)); err != nil {
			log.Fatalf("编码 ICO %d 失败: %v", sz, err)
		}
		entries = append(entries, entry{size: sz, data: buf.Bytes()})
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(entries)))
	offset := 6 + 16*len(entries)
	for _, e := range entries {
		w := e.size
		if w >= 256 {
			w = 0
		}
		out.WriteByte(byte(w))
		out.WriteByte(byte(w))
		out.WriteByte(0)
		out.WriteByte(0)
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(e.data)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(e.data)
	}
	for _, e := range entries {
		out.Write(e.data)
	}
	return out.Bytes()
}

// buildPreview 生成浅色/深色背景对照与任务栏、多尺寸预览图。
func buildPreview(g *glyph) *image.NRGBA {
	W, H := 1280, 720
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	light := [3]float64{0xf2, 0xf5, 0xfa}
	dark := [3]float64{0x1e, 0x1f, 0x23}
	taskDark := [3]float64{0x20, 0x20, 0x20}
	taskLight := [3]float64{0xef, 0xef, 0xef}

	fill := func(x0, y0, x1, y1 int, c [3]float64) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x < 0 || y < 0 || x >= W || y >= H {
					continue
				}
				i := (y*W + x) * 4
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), 255
			}
		}
	}
	// 左列浅色背景，右列深色背景。
	fill(0, 0, W/2, H, light)
	fill(W/2, 0, W, H, dark)
	// 任务栏模拟条。
	fill(40, 540, W/2-40, 596, taskDark)
	fill(W/2+40, 540, W-40, 596, taskLight)

	// 将图标按不同模式贴到指定位置。
	blend := func(x0, y0 int, icon *image.NRGBA) {
		b := icon.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				if x0+x < 0 || y0+y < 0 || x0+x >= W || y0+y >= H {
					continue
				}
				i := (y*b.Dx() + x) * 4
				a := float64(icon.Pix[i+3]) / 255
				if a == 0 {
					continue
				}
				di := ((y0+y)*W + (x0 + x)) * 4
				for k := 0; k < 3; k++ {
					img.Pix[di+k] = uint8(float64(icon.Pix[i+k])*a + float64(img.Pix[di+k])*(1-a) + 0.5)
				}
			}
		}
	}

	for col := 0; col < 2; col++ {
		ox := col * (W / 2)
		// 大图：圆角底板 192、maskable 128、满版 160 模拟平台圆角。
		blend(ox+56, 60, renderIcon(g, 192, modeTile))
		blend(ox+290, 92, renderIcon(g, 128, modeMaskable))
		blend(ox+460, 92, renderIcon(g, 112, modeFull))

		// 多尺寸横排。
		x := ox + 56
		for _, sz := range []int{128, 96, 64, 48, 32, 24, 16} {
			ic := renderIcon(g, sz, modeTile)
			blend(x, 300+(128-sz)/2, ic)
			x += sz + 26
		}

		// 任务栏条内的小尺寸。
		tx := ox + 70
		for _, sz := range []int{32, 24, 20, 16} {
			blend(tx, 568-sz/2, renderIcon(g, sz, modeTile))
			tx += sz + 28
		}
		// 浅色面板里的任务栏用深色图标条已在上面绘制；右列同理。
	}
	return img
}

// ---------- 分组多图预览 ----------

type previewScene int

const (
	sceneLight   previewScene = iota // 浅色背景 + 多尺寸
	sceneDark                        // 深色背景 + 多尺寸
	sceneTaskbar                     // 深/浅任务栏小尺寸
	sceneFull                        // 满版 / maskable / 小程序
)

func sceneSize(s previewScene) (int, int) {
	switch s {
	case sceneTaskbar:
		return 720, 220
	case sceneFull:
		return 720, 300
	default:
		return 720, 360
	}
}

func sceneName(s previewScene) string {
	switch s {
	case sceneLight:
		return "浅色背景"
	case sceneDark:
		return "深色背景"
	case sceneTaskbar:
		return "任务栏"
	default:
		return "满版 / 小程序"
	}
}

func buildScene(g *glyph, scene previewScene) *image.NRGBA {
	w, h := sceneSize(scene)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fill := func(x0, y0, x1, y1 int, c [3]float64) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				i := (y*w + x) * 4
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), 255
			}
		}
	}
	blend := func(x0, y0 int, icon *image.NRGBA) {
		b := icon.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				if x0+x < 0 || y0+y < 0 || x0+x >= w || y0+y >= h {
					continue
				}
				si := (y*b.Dx() + x) * 4
				a := float64(icon.Pix[si+3]) / 255
				if a == 0 {
					continue
				}
				di := ((y0+y)*w + (x0 + x)) * 4
				for k := 0; k < 3; k++ {
					img.Pix[di+k] = uint8(float64(icon.Pix[si+k])*a + float64(img.Pix[di+k])*(1-a) + 0.5)
				}
			}
		}
	}
	light := [3]float64{0xf2, 0xf5, 0xfa}
	dark := [3]float64{0x1e, 0x1f, 0x23}
	white := [3]float64{0xff, 0xff, 0xff}

	switch scene {
	case sceneLight, sceneDark:
		bg := light
		if scene == sceneDark {
			bg = dark
		}
		fill(0, 0, w, h, bg)
		blend(40, 48, renderIcon(g, 208, modeTile))
		blend(292, 64, renderIcon(g, 128, modeMaskable))
		blend(452, 64, renderIcon(g, 128, modeFull))
		blend(604, 64, renderIcon(g, 96, modeTile))
		x := 44
		for _, sz := range []int{96, 64, 48, 32, 24, 16} {
			blend(x, 276+(96-sz)/2, renderIcon(g, sz, modeTile))
			x += sz + 26
		}
	case sceneTaskbar:
		fill(0, 0, w, 110, light)
		fill(0, 58, w, 106, [3]float64{0x20, 0x20, 0x20})
		fill(0, 110, w, h, dark)
		fill(0, 166, w, 214, [3]float64{0xef, 0xef, 0xef})
		x := 44
		for _, sz := range []int{32, 24, 20, 16} {
			blend(x, 70-sz/2, renderIcon(g, sz, modeTile))
			x += sz + 34
		}
		x = 44
		for _, sz := range []int{32, 24, 20, 16} {
			blend(x, 178-sz/2, renderIcon(g, sz, modeTile))
			x += sz + 34
		}
	case sceneFull:
		fill(0, 0, w, h, white)
		blend(36, 58, renderIcon(g, 180, modeFull))
		blend(252, 58, renderIcon(g, 180, modeMaskable))
		blend(468, 58, renderIcon(g, 180, modeTile))
		// 底部展示小尺寸满版图，模拟平台裁切后的效果。
		blend(64, 246, renderIcon(g, 48, modeFull))
		blend(160, 246, renderIcon(g, 48, modeMaskable))
		blend(256, 246, renderIcon(g, 48, modeTile))
	}
	return img
}

func generateAllPreviews(g *glyph, outDir string) error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	// 预览产物固定在 tools/icongen/ 下：场景图 tools/icongen/icon-themes/<主题>/，
	// 预览页 tools/icongen/icon-themes.html（docs 不存放预览产物）。
	stdDir := filepath.Join(root, "tools", "icongen", "icon-themes")
	if outDir == "" || outDir == "icons" {
		outDir = stdDir // 未显式指定 -out 时归位到固定预览目录
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	// 顶部横幅（green 主副本配色）。
	if p, ok := findPalette("green"); ok {
		pal = p
	}
	bannerImg, err := buildBanner(g)
	if err != nil {
		return err
	}
	if err := writePNG(filepath.Join(outDir, "banner.png"), bannerImg); err != nil {
		return err
	}
	// 各端应用实际图标（favicon-128x128）复制到 apps/<端>.png，供「各端应用展现」使用。
	appsDir := filepath.Join(outDir, "apps")
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return err
	}
	for _, at := range appThemes {
		src := filepath.Join(root, filepath.FromSlash(at.dirs[0]), "favicon-128x128.png")
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("读取 %s 应用图标失败（先执行 go run . -sync-apps）: %w", at.label, err)
		}
		if err := os.WriteFile(filepath.Join(appsDir, at.label+".png"), data, 0o644); err != nil {
			return err
		}
	}
	scenes := []previewScene{sceneLight, sceneDark, sceneTaskbar, sceneFull}
	for _, grp := range groups {
		for _, name := range grp.themes {
			p, ok := findPalette(name)
			if !ok {
				return fmt.Errorf("分组引用了未知主题 %q", name)
			}
			pal = p
			dir := filepath.Join(outDir, p.name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			for _, s := range scenes {
				dst := filepath.Join(dir, sceneFile(s))
				if err := writePNG(dst, buildScene(g, s)); err != nil {
					return err
				}
			}
			for _, ic := range singleIcons() {
				dst := filepath.Join(dir, ic.file)
				if err := writePNG(dst, renderIcon(g, ic.size, ic.mode)); err != nil {
					return err
				}
			}
			fmt.Printf("  %-12s %-10s 4 场景图 + %d 独立图标 → %s/\n", p.name, p.label, len(singleIcons()), p.name)
		}
	}
	htmlPath := filepath.Join(root, "tools", "icongen", "icon-themes.html")
	if err := os.WriteFile(htmlPath, []byte(buildThemesHTML(filepath.Base(outDir))), 0o644); err != nil {
		return err
	}
	fmt.Printf("分组预览页已生成：%s\n", htmlPath)
	return nil
}

// singleIcons 是每个主题目录下可直接取用的独立图标文件，按使用场景分别输出。
type singleIcon struct {
	file string
	size int
	mode iconMode
}

func singleIcons() []singleIcon {
	return []singleIcon{
		{"icon-32.png", 32, modeTile},
		{"icon-64.png", 64, modeTile},
		{"icon-128.png", 128, modeTile},
		{"icon-256.png", 256, modeTile},
		{"icon-512.png", 512, modeFull},
		{"maskable-512.png", 512, modeMaskable},
	}
}

func sceneFile(s previewScene) string {
	switch s {
	case sceneLight:
		return "light.png"
	case sceneDark:
		return "dark.png"
	case sceneTaskbar:
		return "taskbar.png"
	default:
		return "full.png"
	}
}

func buildThemesHTML(imageBase string) string {
	// 各端使用状态由 appThemes 动态生成：green 主副本 + 各端主题（客户端/服务端/IDC/收银端/移动端）。
	usedParts := []string{"<code>green 主副本</code>"}
	usage := map[string]string{"green": "主副本"}
	usedCount := 1
	for _, at := range appThemes {
		usage[at.theme] = at.label
		usedParts = append(usedParts, fmt.Sprintf("<code>%s %s</code>", at.theme, at.label))
		usedCount++
	}
	usedInline := strings.Join(usedParts, "、")
	var b strings.Builder
	b.WriteString(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>三叶芽 品牌图标 · 主题分组预览</title>
<style>
  :root { --bg:#f4f6fa; --surface:#fff; --text:#172033; --sub:#5b667a; --border:#e3e8f0; --accent:#0c8f96; }
  * { box-sizing:border-box; }
  body { margin:0; background:var(--bg); color:var(--text); font-family:"PingFang SC","Microsoft YaHei","Segoe UI",system-ui,sans-serif; line-height:1.6; }
  .wrap { max-width:1280px; margin:0 auto; padding:40px 24px 64px; }
  header h1 { margin:0 0 8px; font-size:28px; letter-spacing:.5px; }
  header p { margin:0; color:var(--sub); font-size:14px; max-width:920px; }
  .hint { margin-top:18px; padding:12px 16px; border-radius:12px; background:#eaf7f6; color:#0b5f66; font-size:13px; border:1px solid #c9ebe8; }
  .hint code { background:#ffffffaa; padding:1px 6px; border-radius:5px; font-family:Consolas,Menlo,monospace; }
  .group { margin-top:36px; }
  .group-head { display:flex; align-items:baseline; gap:12px; padding-bottom:10px; border-bottom:2px solid var(--border); }
  .group-head .num { font-size:12px; font-weight:700; color:#fff; background:var(--accent); border-radius:6px; padding:2px 8px; }
  .group-head h2 { margin:0; font-size:20px; }
  .group-head span { color:var(--sub); font-size:13px; }
  .cards { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:22px; margin-top:20px; }
  @media (max-width:900px) { .cards { grid-template-columns:1fr; } }
  .card { background:var(--surface); border:1px solid var(--border); border-radius:18px; overflow:hidden; box-shadow:0 8px 24px rgba(23,32,51,.05); }
  .shots { display:grid; grid-template-columns:1fr 1fr; gap:2px; background:var(--border); }
  .shots a { display:block; background:#f2f5fa; }
  .shots img { display:block; width:100%; height:auto; }
  .icon-strip { display:flex; gap:14px; flex-wrap:wrap; margin:18px 0 2px; }
  .icon-strip a { width:92px; padding:10px 6px; text-align:center; text-decoration:none; background:var(--surface); border:1px solid var(--border); border-radius:12px; color:var(--sub); font-size:11px; }
  .icon-strip img { display:block; width:56px; height:56px; margin:0 auto 5px; }
  .assets { display:flex; gap:10px; flex-wrap:wrap; align-items:center; margin:0 0 12px; }
  .assets a { display:block; width:52px; height:52px; border:1px solid var(--border); border-radius:10px; background:#f2f5fa; padding:4px; }
  .assets img { display:block; width:100%; height:100%; object-fit:contain; }
  .body { padding:16px 20px 20px; }
  .title { display:flex; align-items:center; gap:10px; flex-wrap:wrap; margin-bottom:6px; }
  .title h3 { margin:0; font-size:17px; }
  .tag { font-size:11px; padding:2px 8px; border-radius:999px; background:#eaf7f6; color:#0b6a70; font-weight:600; }
  .tag.current { background:#172033; color:#fff; }
  .tag.leaf { background:#fff6df; color:#8a5a12; }
  .tag.unused { background:#eef1f6; color:#8a94a6; }
  .banner-box { margin-top:20px; background:var(--surface); border:1px solid var(--border); border-radius:18px; padding:18px; box-shadow:0 8px 24px rgba(23,32,51,.05); }
  .banner-box img { display:block; width:100%; height:auto; border-radius:12px; }
  .apps { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:16px; margin-top:16px; }
  @media (max-width:900px) { .apps { grid-template-columns:1fr 1fr; } }
  .app-card { background:var(--surface); border:1px solid var(--border); border-radius:14px; padding:16px; text-align:center; }
  .app-card img { width:64px; height:64px; }
  .app-card b { display:block; font-size:14px; margin-top:8px; }
  .app-card span { color:var(--sub); font-size:12px; }
  .cmd { margin-top:20px; background:#111b2e; color:#dbe7f5; border-radius:14px; padding:16px 18px; font-family:Consolas,Menlo,monospace; font-size:12.5px; line-height:1.9; overflow-x:auto; white-space:pre; }
  .cmd .c { color:#7cf2dc; }
  .cmd .cm { color:#7d8ca6; }
  .desc { margin:0 0 12px; color:var(--sub); font-size:13px; }
  .meta { display:flex; gap:14px; flex-wrap:wrap; margin-bottom:12px; font-size:12px; color:var(--sub); }
  .swatches { display:flex; gap:8px; align-items:center; }
  .sw { flex:1; height:30px; border-radius:8px; border:1px solid rgba(0,0,0,.06); display:flex; align-items:flex-end; padding:4px 7px; color:#fff; font-size:10px; font-family:Consolas,Menlo,monospace; text-shadow:0 1px 2px rgba(0,0,0,.4); }
  .sw.leaf { color:#172033; text-shadow:0 1px 2px rgba(255,255,255,.5); }
  footer { margin-top:32px; color:var(--sub); font-size:12px; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <h1>三叶芽 品牌图标 · 主题分组预览</h1>
    <p>每个主题拆成四张独立场景图：浅色背景、深色背景、任务栏、满版/小程序，点击图片可看大图。每组顶部还有该组所有主题的独立图标条，每张主题卡片下是可直接取用的单张图标文件（32/64/128/256/512/maskable）。主题按「自然绿系 / 科技风 / 温馨暖色 / 叶片换色 / 叶片尺寸 / 纯色底板」分组，方便逐组对比与取用。</p>
    <div class="hint">
      各端当前使用：{{USED_APPS}}；<code>tools/icongen/icons/</code> 为 green 主副本（官网横幅与项目本身）。按端重新生成：<code>cd tools/icongen &amp;&amp; go run . -sync-apps</code>；单独切换某主题：<code>go run . -theme &lt;主题名&gt; -sync</code>；<br />
      只改叶片颜色：<code>-leaf-color #FFD76A</code>（可写两个颜色 <code>#TOP,#BOTTOM</code>）；只改叶片大小：<code>-leaf-scale 0.8</code>（小叶）或 <code>1.2</code>（大叶）。<br />
      用 <code>cd tools/icongen &amp;&amp; go run . -list-themes</code> 查看全部主题；<code>make icons-preview</code> 重新生成本页与全部场景图（固定输出到 <code>tools/icongen/icon-themes/</code>）。
    </div>
  </header>
`)
	unused := []string{}
	for _, p := range palettes {
		if _, ok := usage[p.name]; !ok {
			unused = append(unused, p.name+"（"+p.label+"）")
		}
	}
	fmt.Fprintf(&b, `  <div class="hint">配色使用状态：已使用 <b>%d</b> 个 —— %s；未使用 <b>%d</b> 个（%s）。下方每张主题卡片均标注「使用中 / 未使用」。</div>
`, usedCount, usedInline, len(unused), strings.Join(unused, "、"))
	fmt.Fprintf(&b, `  <section class="group" id="banner">
    <div class="group-head"><span class="num">◆</span><h2>品牌横幅</h2><span>官网风格 · 主副本为 tools/icongen/icons/banner.png，README 展示 docs/images/banner.png</span></div>
    <div class="banner-box"><img src="%s/banner.png" alt="三叶芽品牌横幅" /></div>
  </section>
`, imageBase)
	b.WriteString(`  <section class="group" id="apps">
    <div class="group-head"><span class="num">◆</span><h2>各端应用展现</h2><span>各端当前实际使用的图标（favicon-128x128）</span></div>
    <div class="apps">
`)
	for _, at := range appThemes {
		p, _ := findPalette(at.theme)
		fmt.Fprintf(&b, "      <div class=\"app-card\"><img src=\"%s/apps/%s.png\" alt=\"%s 图标\" loading=\"lazy\" /><b>三叶芽 · %s</b><span>主题 %s · %s</span></div>\n", imageBase, at.label, at.label, at.label, at.theme, p.label)
	}
	b.WriteString("    </div>\n  </section>\n")
	for gi, grp := range groups {
		fmt.Fprintf(&b, "  <section class=\"group\" id=\"%s\">\n", grp.name)
		fmt.Fprintf(&b, "    <div class=\"group-head\"><span class=\"num\">%02d</span><h2>%s</h2><span>%s</span></div>\n", gi+1, groupLabel(grp.name), grp.desc)
		b.WriteString("    <div class=\"icon-strip\">\n")
		for _, name := range grp.themes {
			p, ok := findPalette(name)
			if !ok {
				continue
			}
			src := imageBase + "/" + p.name + "/icon-256.png"
			fmt.Fprintf(&b, "      <a href=\"%s\" target=\"_blank\" rel=\"noopener\" title=\"%s · %s\"><img src=\"%s\" alt=\"%s 独立图标\" loading=\"lazy\" />%s</a>\n", src, p.label, p.name, src, p.label, p.name)
		}
		b.WriteString("    </div>\n    <div class=\"cards\">\n")
		for _, name := range grp.themes {
			p, ok := findPalette(name)
			if !ok {
				continue
			}
			tagClass, tagText := "tag unused", "未使用"
			if by, ok := usage[p.name]; ok {
				tagClass, tagText = "tag current", "使用中 · "+by
			}
			fmt.Fprintf(&b, "      <article class=\"card\">\n        <div class=\"shots\">\n")
			for _, s := range []previewScene{sceneLight, sceneDark, sceneTaskbar, sceneFull} {
				src := imageBase + "/" + p.name + "/" + sceneFile(s)
				fmt.Fprintf(&b, "          <a href=\"%s\" target=\"_blank\" rel=\"noopener\"><img src=\"%s\" alt=\"%s · %s\" loading=\"lazy\" /></a>\n", src, src, p.label, sceneName(s))
			}
			b.WriteString("        </div>\n        <div class=\"assets\">\n")
			for _, ic := range singleIcons() {
				src := imageBase + "/" + p.name + "/" + ic.file
				fmt.Fprintf(&b, "          <a href=\"%s\" target=\"_blank\" rel=\"noopener\" title=\"%s\"><img src=\"%s\" alt=\"%s %s\" loading=\"lazy\" /></a>\n", src, ic.file, src, p.label, ic.file)
			}
			fmt.Fprintf(&b, "        </div>\n        <div class=\"body\">\n          <div class=\"title\"><h3>%s</h3><span class=\"%s\">%s</span>", p.label, tagClass, tagText)
			if p.leafScale > 0 || strings.HasPrefix(p.name, "leaf-") {
				fmt.Fprintf(&b, "<span class=\"tag leaf\">叶片 %s</span>", leafSizeLabel(p.leafScale))
			}
			b.WriteString("</div>\n")
			fmt.Fprintf(&b, "          <p class=\"desc\">%s</p>\n", p.desc)
			scale := p.leafScale
			if scale <= 0 {
				scale = 1
			}
			fmt.Fprintf(&b, "          <div class=\"meta\"><span>叶片占比 %.0f%%</span><span>%s</span></div>\n", scale*100, leafColorHex(p.glyphTop)+" → "+leafColorHex(p.glyphBot))
			b.WriteString("          <div class=\"swatches\">\n")
			for _, c := range p.stops {
				fmt.Fprintf(&b, "            <div class=\"sw\" style=\"background:%s\">%s</div>\n", hexOf(c), hexOf(c))
			}
			fmt.Fprintf(&b, "            <div class=\"sw leaf\" style=\"background:%s\">%s</div>\n", hexOf(p.glyphBot), hexOf(p.glyphBot))
			b.WriteString("          </div>\n        </div>\n      </article>\n")
		}
		b.WriteString("    </div>\n  </section>\n")
	}
	b.WriteString(`  <section class="group" id="exe">
    <div class="group-head"><span class="num">◆</span><h2>icongen.exe 命令使用说明</h2><span>图标生成器命令行用法（等价 make 入口：make icons / make icons-preview / make icons-banner）</span></div>
    <div class="cmd"><span class="cm"># 编译（在 tools/icongen 下）</span>
go build -o icongen.exe .

<span class="cm"># 查看全部主题</span>
<span class="c">icongen.exe</span> -list-themes

<span class="cm"># 以指定主题生成图标到 -out 目录，并同步到各应用图标目录</span>
<span class="c">icongen.exe</span> -theme ruby -sync [-out icons] [-src tools/icongen/favicon.png]

<span class="cm"># 按端分配主题一键同步：ruby 客户端 / royal 服务端 / slate IDC / amber 收银端 / sprout 移动端（green 写入主副本 tools/icongen/icons/）</span>
<span class="c">icongen.exe</span> -sync-apps

<span class="cm"># 生成 README 横幅（1200×400）并同步 docs/images/banner.png</span>
<span class="c">icongen.exe</span> -banner

<span class="cm"># 生成全部主题场景图与本预览页（tools/icongen/icon-themes/）</span>
<span class="c">icongen.exe</span> -preview-all

<span class="cm"># 临时换色 / 换叶片大小（可与任意命令组合）</span>
<span class="c">icongen.exe</span> -theme amber -leaf-color #FFD76A    <span class="cm"># 单色；#TOP,#BOTTOM 双色渐变</span>
<span class="c">icongen.exe</span> -theme amber -leaf-scale 0.8         <span class="cm"># 0.8 小叶 / 1.2 大叶</span>

<span class="cm"># 单主题对比预览图</span>
<span class="c">icongen.exe</span> -preview-only -out preview.png</div>
  </section>
  <footer>由 <code>tools/icongen</code> 生成 · 场景图保存在 tools/icongen/icon-themes/&lt;主题&gt;/ · 预览页 tools/icongen/icon-themes.html · 图形源为 tools/icongen/favicon.png</footer>
</div>
</body>
</html>
`)
	return strings.ReplaceAll(b.String(), "{{USED_APPS}}", usedInline)
}

func groupLabel(name string) string {
	switch name {
	case "nature":
		return "自然绿系"
	case "tech":
		return "科技风"
	case "warm":
		return "温馨暖色"
	case "leaf-color":
		return "叶片换色"
	case "leaf-size":
		return "叶片尺寸"
	case "solid":
		return "纯色底板（白叶）"
	default:
		return name
	}
}

func leafSizeLabel(scale float64) string {
	switch {
	case scale > 0 && scale < 1:
		return "小"
	case scale > 1:
		return "大"
	default:
		return "标准"
	}
}

func hexOf(c rgb) string {
	r := uint8(clamp01(c[0])*255 + 0.5)
	g := uint8(clamp01(c[1])*255 + 0.5)
	b := uint8(clamp01(c[2])*255 + 0.5)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func leafColorHex(c rgb) string { return hexOf(c) }
