package ui

// Font loading: Ebitengine's text/v2 needs a TTF/OTF font and ships no CJK glyphs.
// Currently loaded from Windows system fonts; TODO: go:embed an open-source CJK font (Source Han Sans)
// so missing fonts on the target machine or non-Windows systems don't render as tofu boxes.

import (
	"bytes"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

var fontCandidates = []string{
	`C:\Windows\Fonts\simhei.ttf`, // SimHei
	`C:\Windows\Fonts\Deng.ttf`,   // DengXian
	`C:\Windows\Fonts\msyh.ttf`,
	`C:\Windows\Fonts\simfang.ttf`,
}

func loadFontSource() *text.GoTextFaceSource {
	for _, p := range fontCandidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		src, err := text.NewGoTextFaceSource(bytes.NewReader(data))
		if err != nil {
			log.Printf("字体解析失败 %s: %v", p, err)
			continue
		}
		return src
	}
	return nil
}
