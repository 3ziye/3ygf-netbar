package store

import (
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "portald.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestAlertDedupSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portald.db")
	s, err := Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.MarkAlertDispatched("A01", "AL-1")
	if err != nil || !first {
		t.Fatalf("first dispatch = %v, %v", first, err)
	}
	second, err := s.MarkAlertDispatched("A01", "AL-1")
	if err != nil || second {
		t.Fatalf("duplicate dispatch = %v, %v", second, err)
	}
	if other, _ := s.MarkAlertDispatched("A02", "AL-1"); !other {
		t.Fatal("same alert on another seat must dispatch")
	}
	_ = s.Close()
	s, err = Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if again, _ := s.MarkAlertDispatched("A01", "AL-1"); again {
		t.Fatal("alert was re-dispatched after store reopen")
	}
}

func TestCommandStatsCategories(t *testing.T) {
	s := testStore(t)
	if _, err := s.CreateCommand("A01", "billing_alert", `{"message":"low"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCommand("A02", "lock", `{}`); err != nil {
		t.Fatal(err)
	}
	list, err := s.Commands("")
	if err != nil || len(list) != 2 {
		t.Fatalf("commands: %+v %v", list, err)
	}
	if err := s.CompleteCommand(list[0]["id"].(string), "acked", false); err != nil {
		t.Fatal(err)
	}
	stats, err := s.CommandStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats["total"] != 2 || stats["failed"] != 1 {
		t.Fatalf("unexpected counts: %+v", stats)
	}
	actions := stats["by_action"].(map[string]int)
	if actions["billing_alert"] != 1 || actions["lock"] != 1 {
		t.Fatalf("unexpected action counts: %+v", actions)
	}
	failures := stats["recent_failures"].([]map[string]any)
	if len(failures) != 1 || failures[0]["result"] != "acked" {
		t.Fatalf("unexpected failure list: %+v", failures)
	}
}

func TestGroupsCRUDAndMembership(t *testing.T) {
	s := testStore(t)
	g1, err := s.CreateGroup("竞技区", "img-a", "desc a")
	if err != nil || g1["id"] == "" {
		t.Fatalf("create group 1: %+v %v", g1, err)
	}
	g2, err := s.CreateGroup("休闲区", "img-b", "")
	if err != nil || g2["id"] == "" {
		t.Fatalf("create group 2: %+v %v", g2, err)
	}
	id1, id2 := g1["id"].(string), g2["id"].(string)
	if id1 == id2 {
		t.Fatalf("group ids must be unique: %s", id1)
	}

	list, err := s.Groups()
	if err != nil || len(list) != 2 {
		t.Fatalf("groups: %+v %v", list, err)
	}
	for _, g := range list {
		if g["game_count"] != 0 || g["member_count"] != 0 {
			t.Fatalf("fresh group must have zero counts: %+v", g)
		}
	}

	// Ordered replacement with duplicate and empty IDs ignored.
	if err := s.SetGroupGames(id1, []string{"G1", "G2", "G1", ""}); err != nil {
		t.Fatal(err)
	}
	d1, err := s.Group(id1)
	if err != nil || d1["game_count"] != 2 {
		t.Fatalf("group detail: %+v %v", d1, err)
	}
	games := d1["games"].([]map[string]any)
	if len(games) != 2 || games[0]["id"] != "G1" || games[1]["id"] != "G2" ||
		games[0]["sort_order"] != 0 || games[1]["sort_order"] != 1 {
		t.Fatalf("unexpected group games: %+v", games)
	}
	if err := s.SetGroupGames(id1, []string{"G3"}); err != nil {
		t.Fatal(err)
	}
	d1, _ = s.Group(id1)
	if games := d1["games"].([]map[string]any); len(games) != 1 || games[0]["id"] != "G3" {
		t.Fatalf("replacement did not swap games: %+v", games)
	}

	// One machine can only be in one group; joining a new group moves it.
	if err := s.JoinGroup("A01", id1); err != nil {
		t.Fatal(err)
	}
	if err := s.JoinGroup("A01", id2); err != nil {
		t.Fatal(err)
	}
	mg, err := s.MachineGroup("A01")
	if err != nil || mg == nil || mg["id"] != id2 {
		t.Fatalf("machine group: %+v %v", mg, err)
	}
	old, _ := s.Group(id1)
	if members := old["members"].([]string); len(members) != 0 {
		t.Fatalf("old group still has the machine: %+v", members)
	}
	cur, _ := s.Group(id2)
	if members := cur["members"].([]string); len(members) != 1 || members[0] != "A01" {
		t.Fatalf("unexpected members: %+v", members)
	}
	if err := s.JoinGroup("A01", "missing-group"); err == nil {
		t.Fatal("joining a missing group must fail")
	}

	if err := s.LeaveGroup("A01"); err != nil {
		t.Fatal(err)
	}
	if mg, _ := s.MachineGroup("A01"); mg != nil {
		t.Fatalf("machine still in a group after leave: %+v", mg)
	}
	if err := s.LeaveGroup("A01"); err != nil {
		t.Fatalf("leave must be idempotent: %v", err)
	}

	if err := s.UpdateGroup(id2, "新休闲区", "img-c", "changed"); err != nil {
		t.Fatal(err)
	}
	cur, _ = s.Group(id2)
	if cur["name"] != "新休闲区" || cur["disk_image"] != "img-c" || cur["description"] != "changed" {
		t.Fatalf("update did not apply: %+v", cur)
	}
	if err := s.UpdateGroup("missing-group", "x", "y", "z"); err == nil {
		t.Fatal("updating a missing group must fail")
	}

	if err := s.DeleteGroup(id2); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Group(id2); g != nil {
		t.Fatalf("deleted group still readable: %+v", g)
	}
	if err := s.DeleteGroup(id2); err == nil {
		t.Fatal("deleting a missing group must fail")
	}
}

func TestEnsureDefaultGroupIdempotent(t *testing.T) {
	s := testStore(t)
	// Duplicates and empty IDs are ignored by SetGroupGames, so this seeds two games.
	if err := s.EnsureDefaultGroup([]string{"G1", "G2", "G2", ""}); err != nil {
		t.Fatal(err)
	}
	g, err := s.Group("all")
	if err != nil || g == nil {
		t.Fatalf("all group not created: %+v %v", g, err)
	}
	if g["name"] != "全部游戏" || g["disk_image"] != "default" {
		t.Fatalf("unexpected all-group metadata: %+v", g)
	}
	if games := g["games"].([]map[string]any); len(games) != 2 ||
		games[0]["id"] != "G1" || games[1]["id"] != "G2" {
		t.Fatalf("all-group games: %+v", games)
	}

	// Admin edits to the group must survive a repeat call, and the row must not duplicate.
	if err := s.UpdateGroup("all", "我的分组", "my-img", "edited"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDefaultGroup([]string{"G3"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Groups()
	if err != nil {
		t.Fatal(err)
	}
	allCount := 0
	for _, row := range list {
		if row["id"] == "all" {
			allCount++
		}
	}
	if allCount != 1 {
		t.Fatalf("all group duplicated: %d rows", allCount)
	}
	g, _ = s.Group("all")
	if g["name"] != "我的分组" || g["disk_image"] != "my-img" {
		t.Fatalf("EnsureDefaultGroup overwrote admin edits: %+v", g)
	}
	if games := g["games"].([]map[string]any); len(games) != 2 {
		t.Fatalf("EnsureDefaultGroup must not touch games on repeat: %+v", games)
	}

	// A full refresh keeps the all group equal to the game pool (all-group semantics).
	if err := s.SyncAllGroupGames([]string{"G3", "G4"}); err != nil {
		t.Fatal(err)
	}
	g, _ = s.Group("all")
	if games := g["games"].([]map[string]any); len(games) != 2 ||
		games[0]["id"] != "G3" || games[1]["id"] != "G4" {
		t.Fatalf("all group not refreshed: %+v", games)
	}

	// Sync is a no-op when the all group does not exist yet.
	other := testStore(t)
	if err := other.SyncAllGroupGames([]string{"G1"}); err != nil {
		t.Fatal(err)
	}
	if groups, _ := other.Groups(); len(groups) != 0 {
		t.Fatalf("sync must not create a group: %+v", groups)
	}
}

func TestGroupGamesForSearch(t *testing.T) {
	s := testStore(t)
	if err := s.UpsertGames([]GameInfo{
		{ID: "G1", Name: "Counter Strike", Category: "FPS"},
		{ID: "G2", Name: "League", Category: "MOBA"},
	}); err != nil {
		t.Fatal(err)
	}
	// Upsert must refresh existing rows, not duplicate them.
	if err := s.UpsertGames([]GameInfo{{ID: "G1", Name: "CS 2", Category: "射击"}}); err != nil {
		t.Fatal(err)
	}
	all, err := s.GroupGamesForSearch("")
	if err != nil || len(all) != 2 {
		t.Fatalf("game pool: %+v %v", all, err)
	}
	hit, err := s.GroupGamesForSearch("league")
	if err != nil || len(hit) != 1 || hit[0]["id"] != "G2" {
		t.Fatalf("search by name: %+v %v", hit, err)
	}
	byCat, err := s.GroupGamesForSearch("射击")
	if err != nil || len(byCat) != 1 || byCat[0]["name"] != "CS 2" {
		t.Fatalf("search by category / refreshed row: %+v %v", byCat, err)
	}
}
