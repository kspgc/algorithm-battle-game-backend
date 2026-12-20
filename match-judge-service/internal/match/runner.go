package match

import (
	"context"
	"fmt"
	"strings"
	"time"

	"match-judge-service/internal/bot"
	"match-judge-service/internal/sandbox"
	"match-judge-service/internal/worker"
)

type Runner struct {
	pool *sandbox.Pool
}

func NewRunner(pool *sandbox.Pool) *Runner {
	return &Runner{
		pool: pool,
	}
}

// 對外入口
func (runner *Runner) RunMatch(
	ctx context.Context,
	task worker.MatchTaskMessage,
) (Replay, error) {

	// 1. 建立這場對局的狀態
	state := NewMatchState()

	// 2. 建立這場對局的 Replay
	replay := &Replay{
		Log: make([][]ActionLog, 0),
	}

	// 3. 執行對局
	err := runner.runMatch(
		ctx,
		task,
		state,
		replay,
	)

	if err != nil {
		// TODO: 記錄錯誤、分類失敗原因
		return Replay{}, err
	}

	// TODO: 後續處理，例如儲存 Replay、回報 Worker

	return *replay, nil
}

// 實際對局流程
func (runner *Runner) runMatch(
	ctx context.Context,
	task worker.MatchTaskMessage,
	state *MatchState,
	replay *Replay,
) error {

	// 1. 取得 Sandbox
	playerOneSandbox, playerTwoSandbox, err :=
		runner.acquireSandboxes(ctx)

	if err != nil {
		return err
	}

	defer runner.pool.Release(playerOneSandbox)
	defer runner.pool.Release(playerTwoSandbox)

	// 2. 啟動玩家程式
	playerOne, err := startClient(
		ctx,
		playerOneSandbox,
		task.PlayerOneCode,
	)
	if err != nil {
		return err
	}
	defer playerOne.Close()

	playerTwo, err := startClient(
		ctx,
		playerTwoSandbox,
		task.PlayerTwoCode,
	)
	if err != nil {
		return err
	}
	defer playerTwo.Close()

	// 3. 初始化雙方
	if err := initializePlayers(
		ctx,
		playerOne,
		playerTwo,
		state,
		replay,
	); err != nil {
		return err
	}

	// 4. 執行對局
	if err := playMatch(
		ctx,
		playerOne,
		playerTwo,
		state,
		replay,
	); err != nil {
		return err
	}

	return nil
}

// 取得兩個 Sandbox
func (runner *Runner) acquireSandboxes(
	ctx context.Context,
) (*sandbox.Sandbox, *sandbox.Sandbox, error) {

	acquireCtx, cancel := context.WithTimeout(
		ctx,
		2*time.Second,
	)
	defer cancel()

	playerOne, err := runner.pool.Acquire(acquireCtx)
	if err != nil {
		return nil, nil, err
	}

	playerTwo, err := runner.pool.Acquire(acquireCtx)
	if err != nil {
		runner.pool.Release(playerOne)
		return nil, nil, err
	}

	return playerOne, playerTwo, nil
}

// 啟動玩家程式
func startClient(
	ctx context.Context,
	sandboxInstance *sandbox.Sandbox,
	code string,
) (*bot.Client, error) {

	startCtx, cancel := context.WithTimeout(
		ctx,
		2*time.Second,
	)
	defer cancel()

	process, err := sandboxInstance.StartProcess(
		startCtx,
		code,
	)
	if err != nil {
		return nil, err
	}

	return bot.NewClient(process), nil
}

const initialUnitHealth = 3

// 初始化雙方
func initializePlayers(
	ctx context.Context,
	playerOne *bot.Client,
	playerTwo *bot.Client,
	state *MatchState,
	replay *Replay,
) error {
	playerOneUnits, err := requestInitialUnits(ctx, playerOne)
	if err != nil {
		return fmt.Errorf("player one init failed: %w", err)
	}

	playerTwoUnits, err := requestInitialUnits(ctx, playerTwo)
	if err != nil {
		return fmt.Errorf("player two init failed: %w", err)
	}

	// 3. 使用 state.AddUnit() 建立單位
	if err := addInitialUnits(state, SideBlue, playerOneUnits); err != nil {
		return fmt.Errorf("add blue units failed: %w", err)
	}
	if err := addInitialUnits(state, SideRed, playerTwoUnits); err != nil {
		return fmt.Errorf("add red units failed: %w", err)
	}

	// 4. 設定 replay.Init
	replay.Init = InitReplay{
		Unit: map[PlayerSide][]string{
			SideBlue: playerOneUnits,
			SideRed:  playerTwoUnits,
		},
	}

	return nil
}

// 依規則建立單方初始單位
func addInitialUnits(
	state *MatchState,
	side PlayerSide,
	units []string,
) error {
	for i, unit := range units {
		var baseX, twinX, y int
		switch side {
		case SideBlue:
			baseX = 0
			twinX = 1
			y = i + 2
		case SideRed:
			baseX = 12
			twinX = 11
			y = 4 - i
		default:
			return fmt.Errorf("invalid player side: %q", side)
		}

		if unit == "tw" {
			if err := state.AddUnit(side, unit+"1", Position{X: baseX, Y: y}, initialUnitHealth); err != nil {
				return err
			}
			if err := state.AddUnit(side, unit+"0", Position{X: twinX, Y: y}, initialUnitHealth); err != nil {
				return err
			}
			continue
		}

		if err := state.AddUnit(side, unit, Position{X: baseX, Y: y}, initialUnitHealth); err != nil {
			return err
		}
	}

	return nil
}

// 呼叫 InitRequest 並解析初始單位
func requestInitialUnits(
	ctx context.Context,
	client *bot.Client,
) ([]string, error) {
	initCtx, cancel := context.WithTimeout(
		ctx,
		2*time.Second,
	)
	defer cancel()

	response, err := client.InitRequest(initCtx)
	if err != nil {
		return nil, err
	}

	return parseInitUnits(response)
}

// 解析並驗證初始單位回應
func parseInitUnits(response string) ([]string, error) {
	units := strings.Fields(response)
	if len(units) != 3 {
		return nil, fmt.Errorf("expected 3 units, got %d", len(units))
	}

	seen := make(map[string]struct{}, len(units))
	for _, unit := range units {
		if !IsValidUnit(unit) {
			return nil, fmt.Errorf("invalid unit: %q", unit)
		}
		if _, exists := seen[unit]; exists {
			return nil, fmt.Errorf("duplicate unit: %q", unit)
		}
		seen[unit] = struct{}{}
	}

	return units, nil
}

const maxMatchTurns = 100

// 執行對局
func playMatch(
	ctx context.Context,
	playerOne *bot.Client,
	playerTwo *bot.Client,
	state *MatchState,
	replay *Replay,
) error {
	for turn := 0; turn < maxMatchTurns; turn++ {
		if err := playSideTurn(ctx, SideBlue, playerOne, state, replay); err != nil {
			return fmt.Errorf("turn %d blue failed: %w", turn+1, err)
		}

		if err := playSideTurn(ctx, SideRed, playerTwo, state, replay); err != nil {
			return fmt.Errorf("turn %d red failed: %w", turn+1, err)
		}

		// TODO: 檢查結束條件（先進入對手出生點三格之一、回合上限判平手）
	}

	return nil
}

// 執行單方一回合：依 ActionOrder 呼叫該方仍存活的每個角色
func playSideTurn(
	ctx context.Context,
	side PlayerSide,
	client *bot.Client,
	state *MatchState,
	replay *Replay,
) error {
	player := &state.UnitB
	if side == SideRed {
		player = &state.UnitR
	}

	for _, unitName := range ActionOrder {
		unitState, exists := player.Units[unitName]
		if !exists || unitState.Health <= 0 {
			continue
		}

		maxActions := GetUnitMaxActions(unitName)
		for step := 0; step < maxActions; step++ {
			if err := requestAndExecuteAction(ctx, side, client, unitName, state, replay); err != nil {
				return fmt.Errorf("unit %s step %d: %w", unitName, step+1, err)
			}
		}
	}

	return nil
}

// 呼叫玩家程式取得單次操作並執行
func requestAndExecuteAction(
	ctx context.Context,
	side PlayerSide,
	client *bot.Client,
	unitName string,
	state *MatchState,
	replay *Replay,
) error {
	var board [][]string
	if side == SideRed {
		board = state.FormatRotatedBoard()
	} else {
		board = state.FormatBoard()
	}

	actionCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	response, err := client.ActionRequest(actionCtx, unitName, board)
	if err != nil {
		return err
	}

	actionName, rawDir, err := ParseActionResponse(response)
	if err != nil {
		return err
	}

	dir := NormalizeDirectionForSide(side, rawDir)

	actionFn, err := ResolveAction(unitName, actionName)
	if err != nil {
		return err
	}

	events := make([]ActionLog, 0)
	if err := actionFn(ActionContext{
		State:  state,
		Side:   side,
		Unit:   unitName,
		Dir:    dir,
		Events: &events,
	}); err != nil {
		return err
	}

	if len(events) > 0 {
		replay.Log = append(replay.Log, events)
	}

	return nil
}
