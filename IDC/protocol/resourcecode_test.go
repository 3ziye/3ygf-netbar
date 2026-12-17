package protocol

import (
	"regexp"
	"testing"
)

func TestNewCodeNeverPanicsAndIsStable(t *testing.T) {
	re := regexp.MustCompile(`^[A-Z]+-[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{8}$`)
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		code := ResourceCode(KindGame, LaunchFile, "游戏"+string(rune('A'+i%26)), "")
		if !re.MatchString(code) {
			t.Fatalf("unexpected code format: %s", code)
		}
		if seen[code] {
			// Same name repeats every 26 iterations; collisions there are expected.
			continue
		}
		seen[code] = true
	}
	if got := ResourceCode(KindGame, LaunchFile, "英雄联盟", ""); got != ResourceCode(KindGame, LaunchFile, "英雄联盟", "") {
		t.Fatal("code must be stable for the same key")
	}
	if a, b := ResourceCode(KindGame, LaunchFile, "英雄联盟", ""), ResourceCode(KindApp, LaunchFile, "英雄联盟", ""); a == b {
		t.Fatal("different kinds must produce different prefixes/codes")
	}
	url := ResourceCode(KindGame, LaunchURL, "活动页", "https://example.com")
	if len(url) < 5 || url[:3] != "WEB" {
		t.Fatalf("URL entries must use the WEB prefix, got %s", url)
	}
}

func TestNormalizeCode(t *testing.T) {
	got, err := NormalizeCode(" game-lol01 ")
	if err != nil || got != "GAME-LOL01" {
		t.Fatalf("normalize: %q %v", got, err)
	}
	for _, bad := range []string{"BAD CODE", "-LEAD", "TRAIL-", "A--B", "中文"} {
		if _, err := NormalizeCode(bad); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
}
