// uisnap：把 capture.mjs 输出的 PNG 帧序列组装成小体积循环 GIF
// （README 的服务端连接拓扑展示图）。纯标准库实现：盒式下采样 + 统一 RGB 网格调色板。
//
// 用法：
//   go run ./tools/uisnap -frames /tmp/frames -out docs/images/portal-topology.gif \
//     [-delay 150] [-max-width 640] [-levels 5,5,5] [-loop 0]
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	framesDir := flag.String("frames", "", "PNG 帧所在目录（必填）")
	out := flag.String("out", "", "输出 GIF 路径（必填）")
	delayMS := flag.Int("delay", 150, "每帧停留毫秒数")
	maxWidth := flag.Int("max-width", 640, "输出宽度上限（0 = 不缩放）")
	levels := flag.String("levels", "5,5,5", "统一调色板的 R,G,B 分级数（各 2..8，乘积 ≤ 256）")
	loop := flag.Int("loop", 0, "循环次数（0 = 无限循环）")
	flag.Parse()

	if *framesDir == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "需要 -frames 与 -out")
		os.Exit(2)
	}
	pal, idx := buildPalette(*levels)

	paths, err := filepath.Glob(filepath.Join(*framesDir, "*.png"))
	must(err)
	if len(paths) < 2 {
		fmt.Fprintf(os.Stderr, "%s 下不足 2 帧，无法组成动画\n", *framesDir)
		os.Exit(1)
	}
	sort.Strings(paths)

	anim := &gif.GIF{LoopCount: *loop}
	var firstW, firstH int
	for i, p := range paths {
		src := decodePNG(p)
		if i == 0 {
			firstW, firstH = src.Bounds().Dx(), src.Bounds().Dy()
		}
		frame := toPaletted(resizeBox(src, *maxWidth), pal, idx)
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, *delayMS/10) // GIF delay 单位为 1/100 秒
	}
	must(writeGIF(*out, anim))
	info, _ := os.Stat(*out)
	fmt.Printf("saved %s: %d 帧 %dx%d, %d B\n", *out, len(anim.Image), firstW, firstH, info.Size())
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func decodePNG(path string) image.Image {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	img, _, err := image.Decode(f)
	must(err)
	return img
}

func writeGIF(path string, g *gif.GIF) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := gif.EncodeAll(f, g); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// resizeBox 盒式平均下采样：每个目标像素取源图对应矩形区域的均值，仅在需要缩小时生效。
func resizeBox(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxWidth <= 0 || w <= maxWidth {
		return src
	}
	nw, nh := maxWidth, h*maxWidth/w
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	sx := float64(w) / float64(nw)
	sy := float64(h) / float64(nh)
	for y := 0; y < nh; y++ {
		y0, y1 := int(float64(y)*sy), int(float64(y+1)*sy)
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < nw; x++ {
			x0, x1 := int(float64(x)*sx), int(float64(x+1)*sx)
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, cnt float64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					c := src.At(b.Min.X+xx, b.Min.Y+yy)
					rr, gg, bb, _ := c.RGBA()
					r += float64(rr >> 8)
					g += float64(gg >> 8)
					bl += float64(bb >> 8)
					cnt++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(r / cnt), G: uint8(g / cnt), B: uint8(bl / cnt), A: 255,
			})
		}
	}
	return dst
}

// buildPalette 构建 R,G,B 均匀分级的统一调色板，并返回像素到调色板下标的映射。
func buildPalette(spec string) (color.Palette, func(r, g, b uint8) uint8) {
	parts := strings.Split(spec, ",")
	if len(parts) != 3 {
		parts = []string{"5", "5", "5"}
	}
	lv := make([]int, 3)
	for i, s := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		must(err)
		if n < 2 {
			n = 2
		}
		if n > 8 {
			n = 8
		}
		lv[i] = n
	}
	total := lv[0] * lv[1] * lv[2]
	if total > 256 {
		fmt.Fprintf(os.Stderr, "调色板 %v 超过 256 色\n", lv)
		os.Exit(2)
	}
	pal := make(color.Palette, 0, total)
	for r := 0; r < lv[0]; r++ {
		for g := 0; g < lv[1]; g++ {
			for b := 0; b < lv[2]; b++ {
				pal = append(pal, color.RGBA{
					R: uint8(r * 255 / (lv[0] - 1)),
					G: uint8(g * 255 / (lv[1] - 1)),
					B: uint8(b * 255 / (lv[2] - 1)),
					A: 255,
				})
			}
		}
	}
	idx := func(r, g, b uint8) uint8 {
		ri := int(r) * lv[0] / 256
		gi := int(g) * lv[1] / 256
		bi := int(b) * lv[2] / 256
		return uint8(ri*lv[1]*lv[2] + gi*lv[2] + bi)
	}
	return pal, idx
}

func toPaletted(img image.Image, pal color.Palette, idx func(r, g, b uint8) uint8) *image.Paletted {
	b := img.Bounds()
	p := image.NewPaletted(b, pal)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			p.SetColorIndex(x, y, idx(uint8(r16>>8), uint8(g16>>8), uint8(b16>>8)))
		}
	}
	return p
}
