package main

import (
	"math/rand"
	"sync"
)

const (
	statusPlaying = "playing"
	statusWon     = "won"
	statusLost    = "lost"
)

type cell struct {
	Mine     bool
	Adjacent int
	Revealed bool
	Flagged  bool
}

// Cell is the JSON view of one board cell.
type Cell struct {
	Mine     bool `json:"mine"`
	Adjacent int  `json:"adjacent"`
	Revealed bool `json:"revealed"`
	Flagged  bool `json:"flagged"`
}

// State is the full game snapshot returned by the Go backend.
type State struct {
	Version   string   `json:"version"`
	Rows      int      `json:"rows"`
	Cols      int      `json:"cols"`
	Mines     int      `json:"mines"`
	Flags     int      `json:"flags"`
	Remaining int      `json:"remaining"` // mines - flags (clamped at 0)
	Revealed  int      `json:"revealed"`
	Status    string   `json:"status"`
	Started   bool     `json:"started"`
	Board     [][]Cell `json:"board"`
}

// Game is the thread-safe Minesweeper engine. Mines are placed on the first reveal
// so the first click (and its neighbors when there is room) is always safe.
type Game struct {
	mu       sync.Mutex
	rows     int
	cols     int
	mines    int
	board    [][]cell
	status   string
	started  bool
	revealed int
	flags    int
}

func NewGame(rows, cols, mines int) *Game {
	g := &Game{rows: rows, cols: cols, mines: mines}
	g.Reset()
	return g
}

// Reset starts a new round, keeping the configured size and mine count.
func (g *Game) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.resetLocked()
}

func (g *Game) resetLocked() {
	g.board = make([][]cell, g.rows)
	for r := range g.board {
		g.board[r] = make([]cell, g.cols)
	}
	g.status = statusPlaying
	g.started = false
	g.revealed = 0
	g.flags = 0
}

// Config returns the configured dimensions.
func (g *Game) Config() (rows, cols, mines int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.rows, g.cols, g.mines
}

// Configure applies new dimensions (validated) and resets the board. Empty/zero args keep current values.
func (g *Game) Configure(rows, cols, mines int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if rows > 0 {
		g.rows = rows
	}
	if cols > 0 {
		g.cols = cols
	}
	if mines > 0 {
		g.mines = mines
	}
	if g.rows < 5 || g.rows > 30 || g.cols < 5 || g.cols > 30 {
		return gameError("rows/cols must be between 5 and 30")
	}
	if g.mines < 1 || g.mines > g.rows*g.cols-1 {
		return gameError("mines must be between 1 and rows*cols-1")
	}
	g.resetLocked()
	return nil
}

func (g *Game) placeMines(safeR, safeC int) {
	n := g.rows * g.cols
	excluded := map[int]bool{}
	hasRoom := n-9 >= g.mines
	for dr := -1; dr <= 1; dr++ {
		for dc := -1; dc <= 1; dc++ {
			if !hasRoom && (dr != 0 || dc != 0) {
				continue
			}
			r, c := safeR+dr, safeC+dc
			if r >= 0 && r < g.rows && c >= 0 && c < g.cols {
				excluded[r*g.cols+c] = true
			}
		}
	}
	ordered := rand.Perm(n)
	placed := 0
	for _, idx := range ordered {
		if placed >= g.mines {
			break
		}
		if excluded[idx] {
			continue
		}
		g.board[idx/g.cols][idx%g.cols].Mine = true
		placed++
	}
	for r := 0; r < g.rows; r++ {
		for c := 0; c < g.cols; c++ {
			if g.board[r][c].Mine {
				continue
			}
			count := 0
			for dr := -1; dr <= 1; dr++ {
				for dc := -1; dc <= 1; dc++ {
					nr, nc := r+dr, c+dc
					if nr >= 0 && nr < g.rows && nc >= 0 && nc < g.cols && g.board[nr][nc].Mine {
						count++
					}
				}
			}
			g.board[r][c].Adjacent = count
		}
	}
}

// Reveal uncovers a cell (with flood fill for zero-adjacent cells).
func (g *Game) Reveal(r, c int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r < 0 || r >= g.rows || c < 0 || c >= g.cols {
		return errOutOfRange
	}
	if g.status != statusPlaying {
		return nil
	}
	if g.board[r][c].Flagged || g.board[r][c].Revealed {
		return nil
	}
	if !g.started {
		g.started = true
		g.placeMines(r, c)
	}
	if g.board[r][c].Mine {
		g.board[r][c].Revealed = true
		g.status = statusLost
		g.revealAllMinesLocked()
		return nil
	}
	g.floodLocked(r, c)
	if g.revealed == g.rows*g.cols-g.mines {
		g.status = statusWon
		for rr := 0; rr < g.rows; rr++ {
			for cc := 0; cc < g.cols; cc++ {
				if g.board[rr][cc].Mine && !g.board[rr][cc].Flagged {
					g.board[rr][cc].Flagged = true
					g.flags++
				}
			}
		}
	}
	return nil
}

func (g *Game) floodLocked(sr, sc int) {
	stack := [][2]int{{sr, sc}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		r, c := p[0], p[1]
		cell := &g.board[r][c]
		if cell.Revealed || cell.Flagged || cell.Mine {
			continue
		}
		cell.Revealed = true
		g.revealed++
		if cell.Adjacent != 0 {
			continue
		}
		for dr := -1; dr <= 1; dr++ {
			for dc := -1; dc <= 1; dc++ {
				if dr == 0 && dc == 0 {
					continue
				}
				nr, nc := r+dr, c+dc
				if nr >= 0 && nr < g.rows && nc >= 0 && nc < g.cols {
					next := &g.board[nr][nc]
					if !next.Revealed && !next.Flagged && !next.Mine {
						stack = append(stack, [2]int{nr, nc})
					}
				}
			}
		}
	}
}

func (g *Game) revealAllMinesLocked() {
	for r := 0; r < g.rows; r++ {
		for c := 0; c < g.cols; c++ {
			if g.board[r][c].Mine {
				g.board[r][c].Revealed = true
			}
		}
	}
}

// Flag toggles a flag on an unrevealed cell.
func (g *Game) Flag(r, c int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r < 0 || r >= g.rows || c < 0 || c >= g.cols {
		return errOutOfRange
	}
	if g.status != statusPlaying || g.board[r][c].Revealed {
		return nil
	}
	if g.board[r][c].Flagged {
		g.board[r][c].Flagged = false
		g.flags--
	} else {
		g.board[r][c].Flagged = true
		g.flags++
	}
	return nil
}

// State returns an immutable JSON-friendly snapshot.
func (g *Game) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	board := make([][]Cell, g.rows)
	for r := 0; r < g.rows; r++ {
		row := make([]Cell, g.cols)
		for c := 0; c < g.cols; c++ {
			cl := g.board[r][c]
			row[c] = Cell{
				Mine:     cl.Mine && g.status != statusPlaying,
				Adjacent: cl.Adjacent, Revealed: cl.Revealed, Flagged: cl.Flagged,
			}
		}
		board[r] = row
	}
	remaining := g.mines - g.flags
	if remaining < 0 {
		remaining = 0
	}
	return State{
		Version: Version, Rows: g.rows, Cols: g.cols, Mines: g.mines,
		Flags: g.flags, Remaining: remaining, Revealed: g.revealed,
		Status: g.status, Started: g.started, Board: board,
	}
}

type gameError string

func (e gameError) Error() string { return string(e) }

const errOutOfRange = gameError("cell out of range")
