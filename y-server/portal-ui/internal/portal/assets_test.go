package portal

import (
	"net/url"
	"testing"
)

const testHost = "127.0.0.1:22000"

func TestRewriteBootAssets(t *testing.T) {
	relIcon := "spider-assets/17yoo/assets/云游戏/17637.jpg"
	wantIcon := "http://" + testHost + "/api/assets/spider-assets/17yoo/assets/%E4%BA%91%E6%B8%B8%E6%88%8F/17637.jpg"
	relShot := "spider-assets/17yoo/assets/云游戏/17637-1.jpg"
	wantShot := "http://" + testHost + "/api/assets/spider-assets/17yoo/assets/%E4%BA%91%E6%B8%B8%E6%88%8F/17637-1.jpg"

	makeEntry := func() MenuEntry {
		return MenuEntry{
			ID:          "g1",
			Icon:        relIcon,
			Screenshots: []string{relShot, "fire", "https://example.com/pic.png"},
			Target:      "https://keep.example/play",
			GameURL:     "https://keep.example/game",
		}
	}

	resp := &BootResponse{
		Games:      []MenuEntry{makeEntry()},
		Menu:       []MenuEntry{makeEntry()},
		Categories: map[string][]MenuEntry{"云游戏": {makeEntry()}},
		UpdateList: []MenuEntry{makeEntry()},
	}

	RewriteBootAssets(resp, testHost)

	check := func(name string, e MenuEntry) {
		t.Helper()
		if e.Icon != wantIcon {
			t.Errorf("%s.Icon = %q, want %q", name, e.Icon, wantIcon)
		}
		if len(e.Screenshots) != 3 {
			t.Fatalf("%s.Screenshots len = %d, want 3", name, len(e.Screenshots))
		}
		if e.Screenshots[0] != wantShot {
			t.Errorf("%s.Screenshots[0] = %q, want %q", name, e.Screenshots[0], wantShot)
		}
		// Non-asset values and launch fields are left untouched.
		if e.Screenshots[1] != "fire" {
			t.Errorf("%s.Screenshots[1] = %q, want %q", name, e.Screenshots[1], "fire")
		}
		if e.Screenshots[2] != "https://example.com/pic.png" {
			t.Errorf("%s.Screenshots[2] = %q, want unchanged", name, e.Screenshots[2])
		}
		if e.Target != "https://keep.example/play" {
			t.Errorf("%s.Target was modified: %q", name, e.Target)
		}
		if e.GameURL != "https://keep.example/game" {
			t.Errorf("%s.GameURL was modified: %q", name, e.GameURL)
		}
	}

	check("Games", resp.Games[0])
	check("Menu", resp.Menu[0])
	check("Categories", resp.Categories["云游戏"][0])
	check("UpdateList", resp.UpdateList[0])
}

// TestRewriteBootAssetsFilteredSlice covers a group-filtered bootstrap: the
// rewrite runs on whatever slices are present, including a reduced Games list
// and a categories map rebuilt from that filtered list.
func TestRewriteBootAssetsFilteredSlice(t *testing.T) {
	resp := &BootResponse{
		Games: []MenuEntry{{ID: "g2", Icon: "spider-assets/17yoo/a/b.jpg"}},
		Categories: map[string][]MenuEntry{
			"网吧游戏": {{ID: "g2", Icon: "spider-assets/17yoo/a/b.jpg"}},
		},
		Group: map[string]any{"id": "GRP-1"},
	}
	RewriteBootAssets(resp, testHost)
	want := "http://" + testHost + "/api/assets/spider-assets/17yoo/a/b.jpg"
	if resp.Games[0].Icon != want {
		t.Fatalf("filtered Games.Icon = %q, want %q", resp.Games[0].Icon, want)
	}
	if resp.Categories["网吧游戏"][0].Icon != want {
		t.Fatalf("filtered Categories.Icon = %q, want %q", resp.Categories["网吧游戏"][0].Icon, want)
	}
	if resp.Group["id"] != "GRP-1" {
		t.Fatalf("Group was modified: %+v", resp.Group)
	}
}

func TestRewriteBootAssetsNoop(t *testing.T) {
	// Nil response and empty host must not panic or modify anything.
	RewriteBootAssets(nil, testHost)
	resp := &BootResponse{Games: []MenuEntry{{Icon: "spider-assets/x.jpg"}}}
	RewriteBootAssets(resp, "")
	if resp.Games[0].Icon != "spider-assets/x.jpg" {
		t.Fatalf("empty host should not rewrite: %q", resp.Games[0].Icon)
	}
}

func TestRewriteAssetURL(t *testing.T) {
	base := "http://h/api/assets/"
	cases := []struct{ in, want string }{
		{"spider-assets/17yoo/assets/云游戏/17637.jpg", base + "spider-assets/17yoo/assets/%E4%BA%91%E6%B8%B8%E6%88%8F/17637.jpg"},
		{"spider-assets/a/j_1.jpg", base + "spider-assets/a/j_1.jpg"},
		{"", ""},
		{"fire", "fire"},
		{"game", "game"},
		{"https://example.com/x.jpg", "https://example.com/x.jpg"},
		{"/api/files/abc", "/api/files/abc"},
	}
	for _, c := range cases {
		if got := rewriteAssetURL(c.in, base); got != c.want {
			t.Errorf("rewriteAssetURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSignBootAssetURLs(t *testing.T) {
	resp := &BootResponse{
		Games: []MenuEntry{{Icon: "http://" + testHost + "/api/assets/spider-assets/17yoo/a.jpg", Screenshots: []string{"fire"}}},
	}
	SignBootAssetURLs(resp, "test-secret")
	u, err := url.Parse(resp.Games[0].Icon)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("sig") == "" || q.Get("ts") == "" || q.Get("machine_id") != "portal-assets" {
		t.Fatalf("asset URL not signed: %s", resp.Games[0].Icon)
	}
	if resp.Games[0].Screenshots[0] != "fire" {
		t.Fatal("non-asset value must be left untouched")
	}
}
