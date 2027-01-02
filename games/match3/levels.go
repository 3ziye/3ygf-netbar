package main

// Goal is one level objective: reach a score or collect N tiles of one color.
type Goal struct {
	Kind  string `json:"kind"` // "score" | "collect"
	Color int    `json:"color"`
	Count int    `json:"count"`
}

// Level is a playable stage definition; the 10 levels are compiled into the exe.
type Level struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Rows   int    `json:"rows"`
	Cols   int    `json:"cols"`
	Colors int    `json:"colors"`
	Moves  int    `json:"moves"`
	Goals  []Goal `json:"goals"`
	Tip    string `json:"tip"`
}

func scoreGoal(n int) Goal          { return Goal{Kind: "score", Count: n} }
func collectGoal(color, n int) Goal { return Goal{Kind: "collect", Color: color, Count: n} }

// Tile colors: 0 叶, 1 花, 2 水, 3 光, 4 星, 5 晶.
var defaultLevels = []Level{
	{
		ID: 1, Name: "春风初芽", Rows: 7, Cols: 7, Colors: 4, Moves: 15,
		Goals: []Goal{collectGoal(0, 15)},
		Tip:   "交换相邻的两个元素，三个相同连线即可消除。",
	},
	{
		ID: 2, Name: "晨露微光", Rows: 7, Cols: 7, Colors: 4, Moves: 15,
		Goals: []Goal{scoreGoal(500)},
		Tip:   "消除后掉落再次消除会形成连击，分数按连击倍数翻倍。",
	},
	{
		ID: 3, Name: "花水相依", Rows: 7, Cols: 7, Colors: 4, Moves: 18,
		Goals: []Goal{collectGoal(1, 15), collectGoal(2, 15)},
		Tip:   "同时瞄准两种颜色，优先交换能同时制造多组消除的位置。",
	},
	{
		ID: 4, Name: "星火燎原", Rows: 8, Cols: 8, Colors: 5, Moves: 18,
		Goals: []Goal{scoreGoal(700)},
		Tip:   "棋盘变大、颜色变多，多观察十字交叉位置的潜在连线。",
	},
	{
		ID: 5, Name: "双色协奏", Rows: 8, Cols: 8, Colors: 5, Moves: 20,
		Goals: []Goal{collectGoal(3, 18), collectGoal(4, 18)},
		Tip:   "收集目标只看消除数量，连击能一次收集大量目标元素。",
	},
	{
		ID: 6, Name: "三叶齐放", Rows: 8, Cols: 8, Colors: 5, Moves: 22,
		Goals: []Goal{collectGoal(0, 16), collectGoal(1, 16), collectGoal(2, 16)},
		Tip:   "三色收集要均衡推进，接近完成时优先补齐落后的颜色。",
	},
	{
		ID: 7, Name: "流光溢彩", Rows: 8, Cols: 8, Colors: 5, Moves: 20,
		Goals: []Goal{scoreGoal(1000)},
		Tip:   "分数关卡要主动制造连锁，把棋盘底部的连线留给后续掉落。",
	},
	{
		ID: 8, Name: "晶石秘境", Rows: 8, Cols: 8, Colors: 6, Moves: 22,
		Goals: []Goal{collectGoal(5, 18), collectGoal(4, 18)},
		Tip:   "六色棋盘更难凑线，避免随意无效交换，耐心寻找一步多消。",
	},
	{
		ID: 9, Name: "万象归一", Rows: 8, Cols: 8, Colors: 6, Moves: 24,
		Goals: []Goal{collectGoal(0, 16), collectGoal(3, 16), collectGoal(5, 16)},
		Tip:   "六色三目标考验规划，每步尽量同时命中两种目标颜色。",
	},
	{
		ID: 10, Name: "三叶庆典", Rows: 8, Cols: 8, Colors: 6, Moves: 24,
		Goals: []Goal{scoreGoal(1000), collectGoal(4, 24)},
		Tip:   "终章需同时达成分数与星收集，连击是拉开分数差距的关键。",
	},
}

func levelByID(id int) (Level, bool) {
	for _, lv := range defaultLevels {
		if lv.ID == id {
			return lv, true
		}
	}
	return Level{}, false
}
