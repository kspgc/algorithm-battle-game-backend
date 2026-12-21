package match

import (
	"fmt"
	"strconv"
	"strings"
)

// 固定行動順序
var ActionOrder = []string{"th", "tw0", "tw1", "la", "pu", "ta", "ma"}

// 執行操作時傳入的上下文
type ActionContext struct {
	State      *MatchState
	Side       PlayerSide
	Unit       string
	Args       []string       // 各操作依需求自行解析參數（方向或座標）
	Events     *[]ActionLog   // 當前時間點（tick）同時發生的事件
	ExtraTicks *[][]ActionLog // 若操作佔用多個時間點，後續時間點依序放這裡
}

func (ctx ActionContext) appendEvent(event ActionLog) {
	if ctx.Events != nil {
		*ctx.Events = append(*ctx.Events, event)
	}
}

func (ctx ActionContext) appendExtraTick(events []ActionLog) {
	if ctx.ExtraTicks != nil && len(events) > 0 {
		*ctx.ExtraTicks = append(*ctx.ExtraTicks, events)
	}
}

type ActionFunc func(ctx ActionContext) error

// 所有角色的預設操作集
var DefaultActions = map[string]ActionFunc{
	ActionMove:   defaultMove,
	ActionAttack: defaultAttack,
	ActionPass:   defaultPass,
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
		OnlyActions: map[string]bool{ActionMove: true, ActionPass: true},
	},
	"tw0": {MaxActions: 1},
	"tw1": {MaxActions: 1},
	"la": {
		MaxActions: 1,
		Actions: map[string]ActionFunc{
			ActionAttack: laAttack,
		},
	},
	"pu": {
		MaxActions: 1,
		Actions: map[string]ActionFunc{
			ActionPull: puPull,
		},
	},
	"ta": {
		MaxActions: 1,
		Actions: map[string]ActionFunc{
			ActionPush: taPush,
		},
	},
	"ma": {
		MaxActions: 1,
		Actions: map[string]ActionFunc{
			ActionExplosion: maExplosion,
		},
	},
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

// 解析玩家回傳的操作字串，格式："<操作名> [參數...]"
func ParseActionResponse(response string) (string, []string, error) {
	parts := strings.Fields(response)
	if len(parts) == 0 {
		return "", nil, fmt.Errorf("empty action response")
	}

	return parts[0], parts[1:], nil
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

// 取得反方向
func OppositeDirection(dir Direction) Direction {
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

// 將玩家視角的方向換算為真實棋盤方向（紅方棋盤旋轉 180 度，需反轉方向）
func NormalizeDirectionForSide(side PlayerSide, dir Direction) Direction {
	if side != SideRed {
		return dir
	}
	return OppositeDirection(dir)
}

// 將玩家視角的座標換算為真實棋盤座標（紅方棋盤旋轉 180 度）
func NormalizePositionForSide(side PlayerSide, pos Position) Position {
	if side != SideRed {
		return pos
	}
	return Position{
		X: BoardCols - 1 - pos.X,
		Y: BoardRows - 1 - pos.Y,
	}
}

// 解析單一方向參數並換算為真實棋盤方向
func ParseDirectionArg(side PlayerSide, args []string) (Direction, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("expected 1 direction arg, got %d", len(args))
	}

	rawDir, err := ParseDirection(args[0])
	if err != nil {
		return "", err
	}

	return NormalizeDirectionForSide(side, rawDir), nil
}

// 解析座標參數（"<x> <y>"）並換算為真實棋盤座標
func ParsePositionArg(side PlayerSide, args []string) (Position, error) {
	if len(args) != 2 {
		return Position{}, fmt.Errorf("expected 2 position args (<x> <y>), got %d", len(args))
	}

	x, err := strconv.Atoi(args[0])
	if err != nil {
		return Position{}, fmt.Errorf("invalid x coordinate %q: %w", args[0], err)
	}
	y, err := strconv.Atoi(args[1])
	if err != nil {
		return Position{}, fmt.Errorf("invalid y coordinate %q: %w", args[1], err)
	}

	return NormalizePositionForSide(side, Position{X: x, Y: y}), nil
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

// 若指定單位正在詠唱延遲法術，強制中斷並寫入 cancel 事件
func cancelPendingSpell(state *MatchState, id UnitID, events *[]ActionLog) {
	if state.PendingSpells == nil {
		return
	}
	if _, exists := state.PendingSpells[id]; !exists {
		return
	}

	delete(state.PendingSpells, id)
	if events != nil {
		*events = append(*events, ActionLog{
			Unit:   formatReplayUnit(id.Side, id.Name),
			Action: EventCancel,
			Direct: nil,
		})
	}
}

// 將指定單位往 dir 移動一格；越界或目標格已被佔用回傳 false。移動會中斷詠唱中的法術。
func moveUnit(
	state *MatchState,
	side PlayerSide,
	unitName string,
	dir Direction,
	events *[]ActionLog,
) bool {
	player := getPlayerState(state, side)
	unit, exists := player.Units[unitName]
	if !exists || unit.Health <= 0 {
		return false
	}

	offset := DirectionOffset(dir)
	target := Position{
		X: unit.Pos.X + offset.X,
		Y: unit.Pos.Y + offset.Y,
	}

	if !IsValidPosition(target) {
		return false
	}
	if state.Board[target.Y][target.X] != (UnitID{}) {
		return false
	}

	unitID := UnitID{Side: side, Name: unitName}
	state.Board[unit.Pos.Y][unit.Pos.X] = UnitID{}
	unit.Pos = target
	state.Board[target.Y][target.X] = unitID

	if events != nil {
		*events = append(*events, ActionLog{
			Unit:   formatReplayUnit(side, unitName),
			Action: ActionMove,
			Direct: directionPtr(dir),
		})
	}

	cancelPendingSpell(state, unitID, events)
	return true
}

// 對指定格子上的單位造成 1 點傷害；未命中回傳 false。死亡只送 die 並中斷法術，存活送 hurt。
func damageUnitAt(
	state *MatchState,
	pos Position,
	events *[]ActionLog,
) bool {
	if !IsValidPosition(pos) {
		return false
	}

	targetID := state.Board[pos.Y][pos.X]
	if targetID == (UnitID{}) {
		return false
	}

	targetPlayer := getPlayerState(state, targetID.Side)
	targetUnit, exists := targetPlayer.Units[targetID.Name]
	if !exists || targetUnit.Health <= 0 {
		return false
	}

	targetUnit.Health--
	if targetUnit.Health <= 0 {
		state.Board[pos.Y][pos.X] = UnitID{}
		if events != nil {
			*events = append(*events, ActionLog{
				Unit:   formatReplayUnit(targetID.Side, targetID.Name),
				Action: EventDie,
				Direct: nil,
			})
		}
		cancelPendingSpell(state, targetID, events)
		return true
	}

	if events != nil {
		*events = append(*events, ActionLog{
			Unit:   formatReplayUnit(targetID.Side, targetID.Name),
			Action: EventHurt,
			Direct: nil,
		})
	}

	return true
}

// 處理詠唱倒數；若回傳 true 代表此回合該單位處於詠唱狀態（跳過呼叫玩家）
func advancePendingSpell(state *MatchState, id UnitID, replay *Replay) bool {
	if state.PendingSpells == nil {
		return false
	}
	spell, exists := state.PendingSpells[id]
	if !exists {
		return false
	}

	spell.RemainingTurns--
	if spell.RemainingTurns > 0 {
		return true
	}

	delete(state.PendingSpells, id)
	events := []ActionLog{
		{
			Unit:   formatReplayUnit(spell.CasterSide, spell.CasterUnit),
			Action: EventExplode,
			Pos:    positionPtr(spell.Center),
		},
	}

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			target := Position{
				X: spell.Center.X + dx,
				Y: spell.Center.Y + dy,
			}
			damageUnitAt(state, target, &events)
		}
	}

	replay.Log = append(replay.Log, events)
	return true
}

// 預設 pass：原地不動，不寫入 replay tick；不接受額外參數
func defaultPass(ctx ActionContext) error {
	if len(ctx.Args) != 0 {
		return fmt.Errorf("expected 0 args for pass, got %d", len(ctx.Args))
	}
	return nil
}

// 預設 move：往指定方向移動一格；目標越界或已有單位（不分敵我）則不執行
func defaultMove(ctx ActionContext) error {
	dir, err := ParseDirectionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}

	moveUnit(ctx.State, ctx.Side, ctx.Unit, dir, ctx.Events)
	return nil
}

// 預設 attack：往指定方向攻擊一格，不分敵我扣 1 點血；目標越界或空格則不執行
func defaultAttack(ctx ActionContext) error {
	dir, err := ParseDirectionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}

	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	offset := DirectionOffset(dir)
	target := Position{
		X: unit.Pos.X + offset.X,
		Y: unit.Pos.Y + offset.Y,
	}

	hitEvents := make([]ActionLog, 0, 1)
	if !damageUnitAt(ctx.State, target, &hitEvents) {
		return nil
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionAttack,
		Direct: directionPtr(dir),
	})
	for _, ev := range hitEvents {
		ctx.appendEvent(ev)
	}

	return nil
}

// la 覆寫 attack：攻擊前方四格十字區域（不分敵我）
//
//	0 1 0
//	1 1 1
//	0 2 0
func laAttack(ctx ActionContext) error {
	dir, err := ParseDirectionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}

	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	fwd := DirectionOffset(dir)
	perp := Position{X: fwd.Y, Y: -fwd.X}
	center := Position{X: unit.Pos.X + fwd.X, Y: unit.Pos.Y + fwd.Y}
	targets := []Position{
		center,
		{X: unit.Pos.X + 2*fwd.X, Y: unit.Pos.Y + 2*fwd.Y},
		{X: center.X + perp.X, Y: center.Y + perp.Y},
		{X: center.X - perp.X, Y: center.Y - perp.Y},
	}

	hitEvents := make([]ActionLog, 0, len(targets))
	for _, target := range targets {
		damageUnitAt(ctx.State, target, &hitEvents)
	}
	if len(hitEvents) == 0 {
		return nil
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionAttack,
		Direct: directionPtr(dir),
	})
	for _, ev := range hitEvents {
		ctx.appendEvent(ev)
	}

	return nil
}

// pu 專屬 pull：將該方向直線 2~3 格內第一個單位拉到自己面前（1 格處）
// 距離 2 拉 1 格（1 tick）；距離 3 拉 2 格（拆 2 tick）
func puPull(ctx ActionContext) error {
	dir, err := ParseDirectionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}

	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	offset := DirectionOffset(dir)
	var targetID UnitID
	targetDist := 0
	for dist := 2; dist <= 3; dist++ {
		pos := Position{
			X: unit.Pos.X + dist*offset.X,
			Y: unit.Pos.Y + dist*offset.Y,
		}
		if !IsValidPosition(pos) {
			break
		}
		if cell := ctx.State.Board[pos.Y][pos.X]; cell != (UnitID{}) {
			targetID = cell
			targetDist = dist
			break
		}
	}

	if targetDist == 0 {
		return nil
	}

	pullDir := OppositeDirection(dir)
	steps := targetDist - 1

	firstMoveEvents := make([]ActionLog, 0, 2)
	if !moveUnit(ctx.State, targetID.Side, targetID.Name, pullDir, &firstMoveEvents) {
		return nil
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionPull,
		Direct: directionPtr(dir),
	})
	for _, ev := range firstMoveEvents {
		ctx.appendEvent(ev)
	}

	if steps == 2 {
		secondMoveEvents := make([]ActionLog, 0, 2)
		if moveUnit(ctx.State, targetID.Side, targetID.Name, pullDir, &secondMoveEvents) {
			ctx.appendExtraTick(secondMoveEvents)
		}
	}

	return nil
}

// ta 專屬 push：將指定方向一格的單位推動兩格，撞牆或撞單位就停止
// 被推動的單位用 move 處理，兩格拆成兩個時間點（tick）
func taPush(ctx ActionContext) error {
	dir, err := ParseDirectionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}

	player := getPlayerState(ctx.State, ctx.Side)
	unit, exists := player.Units[ctx.Unit]
	if !exists || unit.Health <= 0 {
		return nil
	}

	offset := DirectionOffset(dir)
	targetPos := Position{
		X: unit.Pos.X + offset.X,
		Y: unit.Pos.Y + offset.Y,
	}
	if !IsValidPosition(targetPos) {
		return nil
	}

	targetID := ctx.State.Board[targetPos.Y][targetPos.X]
	if targetID == (UnitID{}) {
		return nil
	}

	// 第 1 個時間點：push 與被推單位第 1 格 move 同時發生
	firstMoveEvents := make([]ActionLog, 0, 2)
	if !moveUnit(ctx.State, targetID.Side, targetID.Name, dir, &firstMoveEvents) {
		return nil
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionPush,
		Direct: directionPtr(dir),
	})
	for _, ev := range firstMoveEvents {
		ctx.appendEvent(ev)
	}

	// 第 2 個時間點：被推單位第 2 格 move（若撞牆或撞單位則停止，不補空 tick）
	secondMoveEvents := make([]ActionLog, 0, 2)
	if moveUnit(ctx.State, targetID.Side, targetID.Name, dir, &secondMoveEvents) {
		ctx.appendExtraTick(secondMoveEvents)
	}

	return nil
}

// ma 專屬 explosion：任選合法座標為中心，延遲 2 回合引爆 3x3 範圍（扣 1 血，不分敵我）
// 期間法師不能行動，若被移動或死亡則強制中斷
func maExplosion(ctx ActionContext) error {
	center, err := ParsePositionArg(ctx.Side, ctx.Args)
	if err != nil {
		return err
	}
	if !IsValidPosition(center) {
		return nil
	}

	if ctx.State.PendingSpells == nil {
		ctx.State.PendingSpells = make(map[UnitID]*PendingSpell)
	}

	casterID := UnitID{Side: ctx.Side, Name: ctx.Unit}
	ctx.State.PendingSpells[casterID] = &PendingSpell{
		CasterSide:     ctx.Side,
		CasterUnit:     ctx.Unit,
		Center:         center,
		RemainingTurns: 2,
	}

	ctx.appendEvent(ActionLog{
		Unit:   formatReplayUnit(ctx.Side, ctx.Unit),
		Action: ActionExplosion,
		Pos:    positionPtr(center),
	})

	return nil
}
