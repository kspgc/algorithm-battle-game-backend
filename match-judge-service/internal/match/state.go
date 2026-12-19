package match

import "fmt"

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

// 固定 7 列、13 行
type Board [7][13]UnitID

// 一場對局的完整即時狀態
type MatchState struct {
	UnitB PlayerState
	UnitR PlayerState
	Board Board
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
	}
}

// 新增單位，同時更新單位資料與棋盤
func (state *MatchState) AddUnit(
	side PlayerSide,
	name string,
	pos Position,
	health int,
) error {
	if pos.X < 0 || pos.X >= 13 ||
		pos.Y < 0 || pos.Y >= 7 {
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
