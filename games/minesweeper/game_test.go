package main

import "testing"

func countMines(g *Game) int {
	n := 0
	for r := range g.board {
		for c := range g.board[r] {
			if g.board[r][c].Mine {
				n++
			}
		}
	}
	return n
}

func TestNewGameInitialState(t *testing.T) {
	g := NewGame(9, 9, 10)
	st := g.State()
	if st.Rows != 9 || st.Cols != 9 || st.Mines != 10 || st.Status != statusPlaying || st.Started {
		t.Fatalf("unexpected initial state: %+v", st)
	}
	if st.Remaining != 10 || st.Flags != 0 || st.Revealed != 0 {
		t.Fatalf("unexpected counters: %+v", st)
	}
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			if st.Board[r][c].Mine {
				t.Fatal("mine positions must be hidden before the game ends")
			}
		}
	}
}

func TestFirstRevealIsSafe(t *testing.T) {
	g := NewGame(9, 9, 10)
	if err := g.Reveal(4, 4); err != nil {
		t.Fatal(err)
	}
	st := g.State()
	if st.Status == statusLost {
		t.Fatal("first click must never hit a mine")
	}
	if !st.Started {
		t.Fatal("game should be marked started")
	}
	if countMines(g) != 10 {
		t.Fatalf("mines = %d, want 10", countMines(g))
	}
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if g.board[4+dr][4+dc].Mine {
				t.Fatalf("neighbor (%d,%d) must be safe for the first click", 4+dr, 4+dc)
			}
		}
	}
	if st.Revealed == 0 {
		t.Fatal("revealing a cell should open at least one cell")
	}
}

func TestFlagAndRevealGuards(t *testing.T) {
	g := NewGame(9, 9, 10)
	if err := g.Flag(0, 0); err != nil {
		t.Fatal(err)
	}
	if st := g.State(); st.Flags != 1 || st.Remaining != 9 || !st.Board[0][0].Flagged {
		t.Fatalf("flag counters wrong: %+v", st)
	}
	if err := g.Reveal(0, 0); err != nil {
		t.Fatal(err)
	}
	if st := g.State(); st.Started {
		t.Fatal("revealing a flagged cell must not start the round")
	}
	if err := g.Flag(0, 0); err != nil {
		t.Fatal(err)
	}
	if st := g.State(); st.Flags != 0 || st.Remaining != 10 {
		t.Fatalf("unflag counters wrong: %+v", st)
	}
	if err := g.Reveal(99, 99); err == nil {
		t.Fatal("out of range reveal should fail")
	}
	if err := g.Flag(-1, 0); err == nil {
		t.Fatal("out of range flag should fail")
	}
}

func TestLoseRevealsMines(t *testing.T) {
	g := NewGame(5, 5, 3)
	if err := g.Reveal(2, 2); err != nil {
		t.Fatal(err)
	}
	// Find any mine and click it.
	mineR, mineC := -1, -1
	for r := 0; r < 5 && mineR < 0; r++ {
		for c := 0; c < 5; c++ {
			if g.board[r][c].Mine {
				mineR, mineC = r, c
				break
			}
		}
	}
	if mineR < 0 {
		t.Fatal("no mine placed")
	}
	if err := g.Reveal(mineR, mineC); err != nil {
		t.Fatal(err)
	}
	st := g.State()
	if st.Status != statusLost {
		t.Fatalf("status = %s, want lost", st.Status)
	}
	if !st.Board[mineR][mineC].Mine || !st.Board[mineR][mineC].Revealed {
		t.Fatal("clicked mine should be revealed with its mine flag")
	}
	visibleMines := 0
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			if st.Board[r][c].Mine && st.Board[r][c].Revealed {
				visibleMines++
			}
		}
	}
	if visibleMines != 3 {
		t.Fatalf("revealed mines = %d, want 3", visibleMines)
	}
	// After game over reveal/flag are no-ops.
	_ = g.Reveal(0, 0)
	_ = g.Flag(0, 0)
	if g.State().Status != statusLost {
		t.Fatal("status should remain lost")
	}
}

func TestWinWhenAllSafeCellsRevealed(t *testing.T) {
	g := NewGame(5, 5, 1)
	if err := g.Reveal(0, 0); err != nil {
		t.Fatal(err)
	}
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			if !g.board[r][c].Mine {
				if err := g.Reveal(r, c); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	st := g.State()
	if st.Status != statusWon {
		t.Fatalf("status = %s, want won", st.Status)
	}
	if st.Revealed != 24 {
		t.Fatalf("revealed = %d, want 24", st.Revealed)
	}
	if st.Remaining != 0 {
		t.Fatalf("remaining = %d, want 0 (remaining mines auto-flagged)", st.Remaining)
	}
}

func TestConfigureResetsAndValidates(t *testing.T) {
	g := NewGame(9, 9, 10)
	if err := g.Configure(16, 16, 40); err != nil {
		t.Fatal(err)
	}
	if rows, cols, mines := g.Config(); rows != 16 || cols != 16 || mines != 40 {
		t.Fatalf("config = %d/%d/%d", rows, cols, mines)
	}
	if st := g.State(); st.Status != statusPlaying || st.Started {
		t.Fatalf("board not reset: %+v", st)
	}
	if err := g.Configure(30, 30, 9999); err == nil {
		t.Fatal("too many mines should fail")
	}
	if err := g.Configure(2, 2, 1); err == nil {
		t.Fatal("too small board should fail")
	}
}
