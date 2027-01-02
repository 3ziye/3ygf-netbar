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

// GoalProgress is the live progress view of one level goal.
type GoalProgress struct {
	Kind    string `json:"kind"`
	Color   int    `json:"color"`
	Count   int    `json:"count"`
	Current int    `json:"current"`
	Done    bool   `json:"done"`
}

// State is the full JSON snapshot returned by the Go backend.
type State struct {
	Version   string         `json:"version"`
	Level     Level          `json:"level"`
	Board     [][]int        `json:"board"`
	MovesLeft int            `json:"moves_left"`
	Score     int            `json:"score"`
	Combo     int            `json:"combo"` // max combo reached in the last valid swap
	Collected []int          `json:"collected"`
	Goals     []GoalProgress `json:"goals"`
	Status    string         `json:"status"`
}

// Game is the thread-safe match-3 engine. Matching, cascades, scoring, goals
// and refill all resolve synchronously inside a swap.
type Game struct {
	mu        sync.Mutex
	level     Level
	board     [][]int
	rng       *rand.Rand
	movesLeft int
	score     int
	combo     int
	collected []int // indexed by tile color 0..5
	status    string
}

// NewGame starts a level with a deterministic RNG seed (tests use a fixed seed).
func NewGame(levelID int, seed int64) (*Game, error) {
	lv, ok := levelByID(levelID)
	if !ok {
		return nil, gameError("关卡不存在")
	}
	g := &Game{level: lv, rng: rand.New(rand.NewSource(seed))}
	g.resetLocked()
	return g, nil
}

// StartLevel switches to another level and resets its board.
func (g *Game) StartLevel(levelID int) error {
	lv, ok := levelByID(levelID)
	if !ok {
		return gameError("关卡不存在")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.level = lv
	g.resetLocked()
	return nil
}

// Restart replays the current level with a fresh board.
func (g *Game) Restart() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.resetLocked()
}

func (g *Game) resetLocked() {
	g.movesLeft = g.level.Moves
	g.score = 0
	g.combo = 0
	g.collected = make([]int, 6)
	g.status = statusPlaying
	g.board = generateBoard(g.rng, g.level.Rows, g.level.Cols, g.level.Colors)
}

// generateBoard builds a board without initial matches and with at least one valid move.
func generateBoard(rng *rand.Rand, rows, cols, colors int) [][]int {
	var b [][]int
	for attempt := 0; attempt < 300; attempt++ {
		b = make([][]int, rows)
		for r := range b {
			b[r] = make([]int, cols)
			for c := range b[r] {
				candidates := make([]int, 0, colors)
				for col := 0; col < colors; col++ {
					if c >= 2 && b[r][c-1] == col && b[r][c-2] == col {
						continue
					}
					if r >= 2 && b[r-1][c] == col && b[r-2][c] == col {
						continue
					}
					candidates = append(candidates, col)
				}
				b[r][c] = candidates[rng.Intn(len(candidates))]
			}
		}
		if hasMove(b, colors) {
			return b
		}
	}
	return b
}

func swapCells(board [][]int, r1, c1, r2, c2 int) {
	board[r1][c1], board[r2][c2] = board[r2][c2], board[r1][c1]
}

// findMatches returns every cell that belongs to a horizontal or vertical run of 3+.
func findMatches(board [][]int) [][2]int {
	rows, cols := len(board), len(board[0])
	mark := make([][]bool, rows)
	for r := range mark {
		mark[r] = make([]bool, cols)
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; {
			v := board[r][c]
			if v < 0 {
				c++
				continue
			}
			end := c + 1
			for end < cols && board[r][end] == v {
				end++
			}
			if end-c >= 3 {
				for x := c; x < end; x++ {
					mark[r][x] = true
				}
			}
			c = end
		}
	}
	for c := 0; c < cols; c++ {
		for r := 0; r < rows; {
			v := board[r][c]
			if v < 0 {
				r++
				continue
			}
			end := r + 1
			for end < rows && board[end][c] == v {
				end++
			}
			if end-r >= 3 {
				for y := r; y < end; y++ {
					mark[y][c] = true
				}
			}
			r = end
		}
	}
	var out [][2]int
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if mark[r][c] {
				out = append(out, [2]int{r, c})
			}
		}
	}
	return out
}

// scoreMatches scores one cascade wave: each cleared tile is worth 10 * combo.
func scoreMatches(cells [][2]int, board [][]int, combo int) (int, []int) {
	score := 0
	collected := make([]int, 6)
	for _, p := range cells {
		t := board[p[0]][p[1]]
		if t >= 0 && t < len(collected) {
			collected[t]++
			score += 10 * combo
		}
	}
	return score, collected
}

// hasMove reports whether any adjacent swap would create a match.
func hasMove(board [][]int, colors int) bool {
	rows, cols := len(board), len(board[0])
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			for _, d := range [][2]int{{0, 1}, {1, 0}} {
				nr, nc := r+d[0], c+d[1]
				if nr >= rows || nc >= cols {
					continue
				}
				swapCells(board, r, c, nr, nc)
				ok := len(findMatches(board)) > 0
				swapCells(board, r, c, nr, nc)
				if ok {
					return true
				}
			}
		}
	}
	return false
}

// Swap exchanges two adjacent tiles. A swap that creates no match is reverted
// and costs no move; a valid swap resolves cascades and checks win/lose.
func (g *Game) Swap(r1, c1, r2, c2 int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r1 < 0 || r1 >= g.level.Rows || c1 < 0 || c1 >= g.level.Cols ||
		r2 < 0 || r2 >= g.level.Rows || c2 < 0 || c2 >= g.level.Cols {
		return errOutOfBounds
	}
	if g.status != statusPlaying {
		return errGameOver
	}
	if abs(r1-r2)+abs(c1-c2) != 1 {
		return errNotAdjacent
	}
	swapCells(g.board, r1, c1, r2, c2)
	if len(findMatches(g.board)) == 0 {
		swapCells(g.board, r1, c1, r2, c2)
		g.combo = 0
		return nil
	}
	g.movesLeft--
	g.resolveLocked()
	return nil
}

func (g *Game) resolveLocked() {
	g.combo = 0
	for {
		cells := findMatches(g.board)
		if len(cells) == 0 {
			break
		}
		g.combo++
		score, counts := scoreMatches(cells, g.board, g.combo)
		g.score += score
		for color, n := range counts {
			g.collected[color] += n
		}
		for _, p := range cells {
			g.board[p[0]][p[1]] = -1
		}
		g.collapseAndRefillLocked()
	}
	g.updateStatusLocked()
	if g.status == statusPlaying && !hasMove(g.board, g.level.Colors) {
		g.shuffleLocked()
	}
}

func (g *Game) collapseAndRefillLocked() {
	for c := 0; c < g.level.Cols; c++ {
		write := g.level.Rows - 1
		for r := g.level.Rows - 1; r >= 0; r-- {
			if g.board[r][c] != -1 {
				g.board[write][c] = g.board[r][c]
				write--
			}
		}
		for r := write; r >= 0; r-- {
			g.board[r][c] = g.rng.Intn(g.level.Colors)
		}
	}
}

func (g *Game) updateStatusLocked() {
	if g.goalsDoneLocked() {
		g.status = statusWon
		return
	}
	if g.movesLeft <= 0 {
		g.status = statusLost
	}
}

func (g *Game) goalsDoneLocked() bool {
	for _, goal := range g.level.Goals {
		if g.goalCurrentLocked(goal) < goal.Count {
			return false
		}
	}
	return true
}

func (g *Game) goalCurrentLocked(goal Goal) int {
	switch goal.Kind {
	case "score":
		return g.score
	case "collect":
		if goal.Color >= 0 && goal.Color < len(g.collected) {
			return g.collected[goal.Color]
		}
	}
	return 0
}

func (g *Game) goalProgressLocked() []GoalProgress {
	out := make([]GoalProgress, len(g.level.Goals))
	for i, goal := range g.level.Goals {
		actual := g.goalCurrentLocked(goal)
		cur := actual
		if cur > goal.Count {
			cur = goal.Count
		}
		out[i] = GoalProgress{
			Kind: goal.Kind, Color: goal.Color, Count: goal.Count,
			Current: cur, Done: actual >= goal.Count,
		}
	}
	return out
}

// shuffleLocked rearranges existing tiles until there are no matches and at
// least one valid move (no move cost). Falls back to regenerating the board.
func (g *Game) shuffleLocked() {
	rows, cols := g.level.Rows, g.level.Cols
	tiles := make([]int, 0, rows*cols)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if g.board[r][c] >= 0 {
				tiles = append(tiles, g.board[r][c])
			}
		}
	}
	for attempt := 0; attempt < 500; attempt++ {
		g.rng.Shuffle(len(tiles), func(i, j int) { tiles[i], tiles[j] = tiles[j], tiles[i] })
		if len(tiles) != rows*cols {
			break
		}
		board := make([][]int, rows)
		for r := 0; r < rows; r++ {
			board[r] = append([]int(nil), tiles[r*cols:(r+1)*cols]...)
		}
		if len(findMatches(board)) == 0 && hasMove(board, g.level.Colors) {
			g.board = board
			return
		}
	}
	g.board = generateBoard(g.rng, rows, cols, g.level.Colors)
}

// State returns an immutable JSON-friendly snapshot.
func (g *Game) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	board := make([][]int, len(g.board))
	for r := range g.board {
		board[r] = append([]int(nil), g.board[r]...)
	}
	collected := append([]int(nil), g.collected...)
	level := g.level
	level.Goals = append([]Goal(nil), g.level.Goals...)
	return State{
		Version: Version, Level: level, Board: board, MovesLeft: g.movesLeft,
		Score: g.score, Combo: g.combo, Collected: collected,
		Goals: g.goalProgressLocked(), Status: g.status,
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type gameError string

func (e gameError) Error() string { return string(e) }

const (
	errOutOfBounds = gameError("位置超出棋盘范围")
	errNotAdjacent = gameError("只能交换相邻的两个元素")
	errGameOver    = gameError("本关已结束，请重新开始")
)
