package match

import (
	"fmt"
	"strings"
)

// 固定行動順序
var ActionOrder = []string{"th", "tw0", "tw1", "la", "ta"}

// 執行操作時傳入的上下文
type ActionContext struct {
	State  *MatchState
	Side   PlayerSide
	Unit   string
	Dir    Direction
	Events *[]ActionLog // 當前時間點（tick）同時發生的事件
}

func (ctx ActionContext) appendEvent(event ActionLog) {
	if ctx.Events != nil {
		*ctx.Events = append(*ctx.Events, event)
	}
}

type ActionFunc func(ctx ActionContext) error

// 所有角色的預設操作集
var DefaultActions = map[string]ActionFunc{
	"move":   defaultMove,
	"attack": defaultAttack,
}

type UnitSpec struct {
	MaxActions      int                   // 輪到該角色可行動幾次（預設 1）
	Actions         map[string]ActionFunc // 新增的專屬操作，或同名的覆寫操作
	DisabledActions map[string]bool       // 禁止使用的預設操作（黑名單）
	OnlyActions     map[string]bool       // 僅允許的操作（白名單，非空時優先）
}

var UnitSpecs = map[string]UnitSpec{
	"th": {
		MaxActions:  2,
		OnlyActions: map[string]bool{"move": true},
	},
	"tw0": {MaxActions: 1},
	"tw1": {MaxActions: 1},
	"la":  {MaxActions: 1},
	"ta":  {MaxActions: 1},
}

// 取得角色每回合可行動次數
func GetUnitMaxActions(unit string) int {
	spec, exists := UnitSpecs[unit]
	if !exists || spec.MaxActions <= 0 {
		return 1
	}
	return spec.MaxActions
}

// 依角色設定查找操作函式（白名單 -> 黑名單 -> 角色覆寫/專屬 -> 預設操作集）
func ResolveAction(unit string, actionName string) (ActionFunc, error) {
	spec, hasSpec := UnitSpecs[unit]
	if hasSpec {
		if len(spec.OnlyActions) > 0 && !spec.OnlyActions[actionName] {
			return nil, fmt.Errorf("unit %q cannot perform action %q", unit, actionName)
		}
		if spec.DisabledActions[actionName] {
			return nil, fmt.Errorf("unit %q has disabled action %q", unit, actionName)
		}
		if actionFn, exists := spec.Actions[actionName]; exists {
			return actionFn, nil
		}
	}

	if actionFn, exists := DefaultActions[actionName]; exists {
		return actionFn, nil
	}

	return nil, fmt.Errorf("unknown action %q for unit %q", actionName, unit)
}

// 解析玩家回傳的操作字串，格式："<操作名> <方向>"
func ParseActionResponse(response string) (string, Direction, error) {
	parts := strings.Fields(response)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("expected \"<action> <direction>\", got %q", response)
	}

	dir, err := ParseDirection(parts[1])
	if err != nil {
		return "", "", err
	}

	return parts[0], dir, nil
}

// 驗證並轉換方向字串
func ParseDirection(raw string) (Direction, error) {
	dir := Direction(raw)
	switch dir {
	case DirectionUp, DirectionLeft, DirectionDown, DirectionRight:
		return dir, nil
	default:
		return "", fmt.Errorf("invalid direction: %q", raw)
	}
}

// 將玩家視角的方向換算為真實棋盤方向（紅方棋盤旋轉 180 度，需反轉方向）
func NormalizeDirectionForSide(side PlayerSide, dir Direction) Direction {
	if side != SideRed {
		return dir
	}

	switch dir {
	case DirectionUp:
		return DirectionDown
	case DirectionDown:
		return DirectionUp
	case DirectionLeft:
		return DirectionRight
	case DirectionRight:
		return DirectionLeft
	default:
		return dir
	}
}

// 取得方向在真實棋盤上的位移向量
func DirectionOffset(dir Direction) Position {
	switch dir {
	case DirectionUp:
		return Position{X: 0, Y: -1}
	case DirectionDown:
		return Position{X: 0, Y: 1}
	case DirectionLeft:
		return Position{X: -1, Y: 0}
	case DirectionRight:
		return Position{X: 1, Y: 0}
	default:
		return Position{}
	}
}

// 取得指定陣營的 PlayerState
func getPlayerState(state *MatchState, side PlayerSide) *PlayerState {
	if side == SideRed {
		return &state.UnitR
	}
	return &state.UnitB
}

// 預設 move：往指定方向移動一格；目標越界或已有單位（不分敵我）則不執行
func defaultMove(ctx ActionContext) error {
	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	offset := DirectionOffset(ctx.Dir)
	target := Position{
		X: unit.Pos.X + offset.X,
		Y: unit.Pos.Y + offset.Y,
	}

	if !IsValidPosition(target) {
		return nil
	}
	if ctx.State.Board[target.Y][target.X] != (UnitID{}) {
		return nil
	}

	ctx.State.Board[unit.Pos.Y][unit.Pos.X] = UnitID{}
	unit.Pos = target
	ctx.State.Board[target.Y][target.X] = UnitID{
		Side: ctx.Side,
		Name: ctx.Unit,
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionMove,
		Direct: directionPtr(ctx.Dir),
	})

	return nil
}

// 預設 attack：往指定方向攻擊一格，不分敵我扣 1 點血；目標越界或空格則不執行
func defaultAttack(ctx ActionContext) error {
	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	offset := DirectionOffset(ctx.Dir)
	target := Position{
		X: unit.Pos.X + offset.X,
		Y: unit.Pos.Y + offset.Y,
	}

	if !IsValidPosition(target) {
		return nil
	}

	targetID := ctx.State.Board[target.Y][target.X]
	if targetID == (UnitID{}) {
		return nil
	}

	targetPlayer := getPlayerState(ctx.State, targetID.Side)
	targetUnit, exists := targetPlayer.Units[targetID.Name]
	if !exists || targetUnit.Health <= 0 {
		return nil
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionAttack,
		Direct: directionPtr(ctx.Dir),
	})

	targetUnit.Health--
	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(targetID.Side, targetID.Name),
		Action: EventHurt,
		Direct: nil,
	})

	if targetUnit.Health <= 0 {
		ctx.State.Board[target.Y][target.X] = UnitID{}
		ctx.appendEvent(ActionLog{
			Unit:   formatReplayUnit(targetID.Side, targetID.Name),
			Action: EventDie,
			Direct: nil,
		})
	}

	return nil
}
