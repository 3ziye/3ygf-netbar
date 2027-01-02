package main

import "testing"

func TestLevelsConfig(t *testing.T) {
	if len(defaultLevels) != 10 {
		t.Fatalf("expected 10 levels, got %d", len(defaultLevels))
	}
	names := map[string]bool{}
	for i, lv := range defaultLevels {
		if lv.ID != i+1 {
			t.Fatalf("level index %d has id %d", i, lv.ID)
		}
		if lv.Name == "" || lv.Tip == "" {
			t.Fatalf("level %d missing name/tip", lv.ID)
		}
		if names[lv.Name] {
			t.Fatalf("duplicate level name %q", lv.Name)
		}
		names[lv.Name] = true
		if lv.Rows < 7 || lv.Rows > 8 || lv.Cols < 7 || lv.Cols > 8 {
			t.Fatalf("level %d board size %dx%d out of range", lv.ID, lv.Rows, lv.Cols)
		}
		if lv.Colors < 4 || lv.Colors > 6 {
			t.Fatalf("level %d colors %d out of range", lv.ID, lv.Colors)
		}
		if lv.Moves < 10 {
			t.Fatalf("level %d moves %d too few", lv.ID, lv.Moves)
		}
		if len(lv.Goals) == 0 {
			t.Fatalf("level %d has no goals", lv.ID)
		}
		for _, g := range lv.Goals {
			if g.Count <= 0 {
				t.Fatalf("level %d goal count %d <= 0", lv.ID, g.Count)
			}
			switch g.Kind {
			case "score":
			case "collect":
				if g.Color < 0 || g.Color >= lv.Colors {
					t.Fatalf("level %d collect color %d invalid for %d colors", lv.ID, g.Color, lv.Colors)
				}
			default:
				t.Fatalf("level %d unknown goal kind %q", lv.ID, g.Kind)
			}
		}
	}
	if _, ok := levelByID(10); !ok {
		t.Fatal("level 10 not found")
	}
	if _, ok := levelByID(11); ok {
		t.Fatal("unexpected level 11")
	}
}

func TestInitialBoardValid(t *testing.T) {
	for _, lv := range defaultLevels {
		for seed := int64(1); seed <= 3; seed++ {
			g, err := NewGame(lv.ID, seed)
			if err != nil {
				t.Fatalf("level %d seed %d: %v", lv.ID, seed, err)
			}
			st := g.State()
			if len(st.Board) != lv.Rows || len(st.Board[0]) != lv.Cols {
				t.Fatalf("level %d wrong board shape", lv.ID)
			}
			for r := 0; r < lv.Rows; r++ {
				for c := 0; c < lv.Cols; c++ {
					v := st.Board[r][c]
					if v < 0 || v >= lv.Colors {
						t.Fatalf("level %d tile %d at %d,%d", lv.ID, v, r, c)
					}
				}
			}
			if len(findMatches(g.board)) != 0 {
				t.Fatalf("level %d seed %d initial board has matches", lv.ID, seed)
			}
			if !hasMove(g.board, lv.Colors) {
				t.Fatalf("level %d seed %d initial board has no valid move", lv.ID, seed)
			}
			if st.Status != statusPlaying || st.MovesLeft != lv.Moves || st.Score != 0 {
				t.Fatalf("level %d unexpected initial state %+v", lv.ID, st)
			}
		}
	}
}

// testBoard is a 7x7 board with no initial matches; swapping (0,0)=1 with
// (1,0)=0 creates a horizontal match of three 0s in row 0.
func testBoard() [][]int {
	return [][]int{
		{1, 0, 0, 2, 3, 1, 2},
		{0, 2, 3, 1, 2, 3, 1},
		{2, 3, 1, 0, 1, 2, 3},
		{3, 1, 2, 3, 0, 3, 0},
		{1, 2, 0, 1, 2, 1, 2},
		{2, 3, 3, 2, 3, 0, 1},
		{3, 0, 1, 3, 1, 2, 0},
	}
}

func cloneBoard(b [][]int) [][]int {
	out := make([][]int, len(b))
	for r := range b {
		out[r] = append([]int(nil), b[r]...)
	}
	return out
}

func newTestGame(t *testing.T, levelID int, seed int64) *Game {
	t.Helper()
	g, err := NewGame(levelID, seed)
	if err != nil {
		t.Fatal(err)
	}
	g.board = testBoard()
	g.movesLeft = g.level.Moves
	g.score = 0
	g.combo = 0
	g.status = statusPlaying
	g.collected = make([]int, 6)
	if len(findMatches(g.board)) != 0 {
		t.Fatal("test board must not contain initial matches")
	}
	return g
}

func TestSwapCreatesMatchAndScores(t *testing.T) {
	g := newTestGame(t, 1, 7)
	if err := g.Swap(0, 0, 1, 0); err != nil {
		t.Fatalf("valid swap failed: %v", err)
	}
	st := g.State()
	if st.MovesLeft != 14 {
		t.Fatalf("moves left = %d, want 14", st.MovesLeft)
	}
	if st.Score < 30 {
		t.Fatalf("score = %d, want >= 30", st.Score)
	}
	if st.Collected[0] < 3 {
		t.Fatalf("collected leaf = %d, want >= 3", st.Collected[0])
	}
	if st.Status != statusPlaying {
		t.Fatalf("status = %s, want playing", st.Status)
	}
	if len(findMatches(g.board)) != 0 {
		t.Fatal("board still has matches after resolve")
	}
	for r := range g.board {
		for c := range g.board[r] {
			if g.board[r][c] < 0 || g.board[r][c] >= g.level.Colors {
				t.Fatalf("bad tile %d at %d,%d after resolve", g.board[r][c], r, c)
			}
			if g.board[r][c] >= g.level.Colors {
				t.Fatalf("refill exceeded colors at %d,%d", r, c)
			}
		}
	}
}

func TestInvalidSwapRevertsWithoutCost(t *testing.T) {
	g := newTestGame(t, 1, 7)
	orig := cloneBoard(g.board)
	if err := g.Swap(0, 0, 0, 1); err != nil {
		t.Fatalf("non-matching swap should be a no-op, got error: %v", err)
	}
	st := g.State()
	if st.MovesLeft != g.level.Moves || st.Score != 0 {
		t.Fatalf("invalid swap consumed resources: %+v", st)
	}
	for r := range orig {
		for c := range orig[r] {
			if g.board[r][c] != orig[r][c] {
				t.Fatalf("board changed at %d,%d after invalid swap", r, c)
			}
		}
	}
	if err := g.Swap(0, 0, 0, 2); err != errNotAdjacent {
		t.Fatalf("non-adjacent swap error = %v, want errNotAdjacent", err)
	}
	if err := g.Swap(-1, 0, 0, 0); err != errOutOfBounds {
		t.Fatalf("out-of-bounds swap error = %v, want errOutOfBounds", err)
	}
	if st := g.State(); st.MovesLeft != g.level.Moves {
		t.Fatalf("rejected swap changed moves: %+v", st)
	}
}

func TestCollectGoalWins(t *testing.T) {
	g := newTestGame(t, 1, 7) // level 1: collect leaf (0) x15
	g.collected[0] = 14
	g.movesLeft = 5
	if err := g.Swap(0, 0, 1, 0); err != nil {
		t.Fatal(err)
	}
	st := g.State()
	if st.Status != statusWon {
		t.Fatalf("status = %s, want won", st.Status)
	}
	if !st.Goals[0].Done || st.Goals[0].Current != st.Goals[0].Count {
		t.Fatalf("goal progress not capped/done: %+v", st.Goals[0])
	}
	if err := g.Swap(0, 0, 0, 1); err != errGameOver {
		t.Fatalf("swap after win error = %v, want errGameOver", err)
	}
}

func TestMovesExhaustedLoses(t *testing.T) {
	g := newTestGame(t, 2, 1) // level 2: score 500 in 15 moves
	g.movesLeft = 1
	if err := g.Swap(0, 0, 1, 0); err != nil {
		t.Fatal(err)
	}
	st := g.State()
	if st.MovesLeft != 0 {
		t.Fatalf("moves left = %d, want 0", st.MovesLeft)
	}
	if st.Score >= 500 {
		t.Fatalf("unexpected huge cascade score %d", st.Score)
	}
	if st.Status != statusLost {
		t.Fatalf("status = %s, want lost", st.Status)
	}
}

func TestComboMultiplier(t *testing.T) {
	g := newTestGame(t, 2, 2)
	g.score = 0
	// One swap only matches 3 tiles at combo 1 => exactly 30 before any cascade;
	// we assert the multiplier through the pure scorer.
	score, collected := scoreMatches([][2]int{{0, 0}, {0, 1}, {0, 2}}, g.board, 2)
	if score != 60 {
		t.Fatalf("combo 2 score for 3 tiles = %d, want 60", score)
	}
	if len(collected) == 0 {
		t.Fatal("expected collected tiles")
	}
	_ = g
}

func TestHasMove(t *testing.T) {
	noMove := [][]int{
		{0, 1, 2},
		{1, 2, 0},
		{2, 0, 1},
	}
	if hasMove(noMove, 3) {
		t.Fatal("latin 3x3 should have no move")
	}
	withMove := [][]int{
		{0, 0, 1},
		{2, 3, 2},
		{1, 2, 3},
	}
	if !hasMove(withMove, 4) {
		t.Fatal("board with a 3-line swap should have a move")
	}
}

func TestShuffleProducesPlayableBoard(t *testing.T) {
	g := newTestGame(t, 1, 11)
	g.shuffleLocked()
	if len(findMatches(g.board)) != 0 {
		t.Fatal("shuffled board has matches")
	}
	if !hasMove(g.board, g.level.Colors) {
		t.Fatal("shuffled board has no valid move")
	}
}

func TestStartLevelAndRestart(t *testing.T) {
	g, err := NewGame(1, 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.StartLevel(5); err != nil {
		t.Fatal(err)
	}
	st := g.State()
	if st.Level.ID != 5 || st.MovesLeft != 20 || st.Score != 0 {
		t.Fatalf("unexpected state after StartLevel: %+v", st)
	}
	if err := g.StartLevel(99); err == nil {
		t.Fatal("unknown level should fail")
	}
	if err := g.Swap(0, 0, 1, 0); err != nil {
		t.Fatal(err)
	}
	g.Restart()
	st = g.State()
	if st.Score != 0 || st.MovesLeft != 20 || st.Status != statusPlaying || len(st.Goals) == 0 {
		t.Fatalf("unexpected state after Restart: %+v", st)
	}
}
