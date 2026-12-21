package match

import (
	"fmt"
	"sort"
	"strings"
)

// 棋盤座標
type Position struct {
	X int
	Y int
}

// 單位目前狀態
type UnitState struct {
	Pos    Position
	Health int
}

// 玩家目前擁有的單位
type PlayerState struct {
	Units map[string]*UnitState
}

// 棋盤格子記錄目前佔據該位置的單位
type UnitID struct {
	Side PlayerSide
	Name string
}

const (
	BoardRows = 7
	BoardCols = 13
)

// 固定 7 列、13 行
type Board [BoardRows][BoardCols]UnitID

// 判定座標是否在合法棋盤範圍內（四個角各挖空兩格）
func IsValidPosition(pos Position) bool {
	if pos.X < 0 || pos.X >= BoardCols || pos.Y < 0 || pos.Y >= BoardRows {
		return false
	}

	if pos.X == 0 || pos.X == BoardCols-1 {
		return pos.Y >= 2 && pos.Y <= 4
	}

	return true
}

// 檢查是否有任一方單位進入對手出生點三格之一
func (state *MatchState) FindGoalWinner() (Winner, bool) {
	for y := 2; y <= 4; y++ {
		if cell := state.Board[y][BoardCols-1]; cell.Side == SideBlue {
			return WinnerBlue, true
		}
		if cell := state.Board[y][0]; cell.Side == SideRed {
			return WinnerRed, true
		}
	}
	return "", false
}

// 延遲引爆的法術狀態（例如法師的 explosion）
type PendingSpell struct {
	CasterSide     PlayerSide
	CasterUnit     string
	Center         Position
	RemainingTurns int
}

// 一場對局的完整即時狀態
type MatchState struct {
	UnitB         PlayerState
	UnitR         PlayerState
	Board         Board
	PendingSpells map[UnitID]*PendingSpell
}

// 建立新的對局狀態
func NewMatchState() *MatchState {
	return &MatchState{
		UnitB: PlayerState{
			Units: make(map[string]*UnitState),
		},
		UnitR: PlayerState{
			Units: make(map[string]*UnitState),
		},
		PendingSpells: make(map[UnitID]*PendingSpell),
	}
}

// 新增單位，同時更新單位資料與棋盤
func (state *MatchState) AddUnit(
	side PlayerSide,
	name string,
	pos Position,
	health int,
) error {
	if !IsValidPosition(pos) {
		return fmt.Errorf("position out of bounds")
	}

	if state.Board[pos.Y][pos.X] != (UnitID{}) {
		return fmt.Errorf("position already occupied")
	}

	var player *PlayerState

	switch side {
	case SideBlue:
		player = &state.UnitB
	case SideRed:
		player = &state.UnitR
	default:
		return fmt.Errorf("invalid player side")
	}

	if _, exists := player.Units[name]; exists {
		return fmt.Errorf("unit already exists")
	}

	player.Units[name] = &UnitState{
		Pos:    pos,
		Health: health,
	}

	state.Board[pos.Y][pos.X] = UnitID{
		Side: side,
		Name: name,
	}

	return nil
}

// 取得覆蓋指定真實座標的所有倒數中法術標記（排序保證順序固定，如 e_b_1|e_r_2）
func (state *MatchState) spellMarkersAt(pos Position) []string {
	if len(state.PendingSpells) == 0 {
		return nil
	}

	var markers []string
	for _, spell := range state.PendingSpells {
		dx := pos.X - spell.Center.X
		dy := pos.Y - spell.Center.Y
		if dx >= -1 && dx <= 1 && dy >= -1 && dy <= 1 {
			markers = append(markers, fmt.Sprintf("e_%s_%d", spell.CasterSide, spell.RemainingTurns))
		}
	}
	if len(markers) > 1 {
		sort.Strings(markers)
	}
	return markers
}

// 格式化單一真實座標格子：空格為 "#"，有單位為 "角色_陣營_血量"，有法術則接 "|e_<陣營>_<倒數>"
func (state *MatchState) formatCellAt(pos Position) string {
	cell := state.Board[pos.Y][pos.X]
	base := "#"
	if cell != (UnitID{}) {
		player := &state.UnitB
		if cell.Side == SideRed {
			player = &state.UnitR
		}
		unit := player.Units[cell.Name]
		base = fmt.Sprintf("%s_%s_%d", cell.Name, cell.Side, unit.Health)
	}

	markers := state.spellMarkersAt(pos)
	if len(markers) == 0 {
		return base
	}
	return base + "|" + strings.Join(markers, "|")
}

// 輸出藍方視角（原始方向）的 7x13 棋盤
func (state *MatchState) FormatBoard() [][]string {
	rows := len(state.Board)
	cols := len(state.Board[0])
	board := make([][]string, rows)

	for y := 0; y < rows; y++ {
		board[y] = make([]string, cols)
		for x := 0; x < cols; x++ {
			board[y][x] = state.formatCellAt(Position{X: x, Y: y})
		}
	}

	return board
}

// 輸出紅方視角（順時針旋轉 180 度）的 7x13 棋盤
func (state *MatchState) FormatRotatedBoard() [][]string {
	rows := len(state.Board)
	cols := len(state.Board[0])
	board := make([][]string, rows)

	for y := 0; y < rows; y++ {
		board[y] = make([]string, cols)
		for x := 0; x < cols; x++ {
			board[y][x] = state.formatCellAt(Position{X: cols - 1 - x, Y: rows - 1 - y})
		}
	}

	return board
}
