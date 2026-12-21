package match

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"match-judge-service/internal/bot"
	"match-judge-service/internal/sandbox"
	"match-judge-service/internal/worker"
)

// MatchError 代表系統層級的對局失敗原因（與玩家判負不同）
type MatchError struct {
	Code string
	Err  error
}

func (matchErr *MatchError) Error() string {
	return fmt.Sprintf("%s: %v", matchErr.Code, matchErr.Err)
}

func (matchErr *MatchError) Unwrap() error {
	return matchErr.Err
}

func (matchErr *MatchError) ErrorCode() string {
	return matchErr.Code
}

func newMatchError(code string, err error) *MatchError {
	return &MatchError{
		Code: code,
		Err:  err,
	}
}

type Runner struct {
	pools *sandbox.PoolSet
}

func NewRunner(pools *sandbox.PoolSet) *Runner {
	return &Runner{
		pools: pools,
	}
}

// 對外入口：執行單一局，bluePlayer 指定本局由哪位玩家擔任先手藍方
func (runner *Runner) RunGame(
	ctx context.Context,
	task worker.MatchTaskMessage,
	bluePlayer worker.PlayerSide,
) (Replay, error) {
	if bluePlayer != worker.PlayerSideOne && bluePlayer != worker.PlayerSideTwo {
		return Replay{}, newMatchError(
			worker.MatchResultErrorCodeInternalError,
			fmt.Errorf("invalid blue player: %q", bluePlayer),
		)
	}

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
		bluePlayer,
		state,
		replay,
	)

	if err != nil {
		var matchErr *MatchError
		if !errors.As(err, &matchErr) {
			matchErr = newMatchError(worker.MatchResultErrorCodeInternalError, err)
		}
		slog.Error(
			"match failed",
			"match_id", task.MatchID,
			"code", matchErr.Code,
			"error", matchErr.Err,
		)
		return Replay{}, matchErr
	}

	// TODO: 後續處理，例如儲存 Replay、回報 Worker

	return *replay, nil
}

type sideAssignments struct {
	blueCode        string
	redCode         string
	blueLanguage    string
	redLanguage     string
	blueLabel       string
	redLabel        string
	blueIsPlayerOne bool
}

func assignmentsForBluePlayer(
	task worker.MatchTaskMessage,
	bluePlayer worker.PlayerSide,
) sideAssignments {
	if bluePlayer == worker.PlayerSideOne {
		return sideAssignments{
			blueCode:        task.PlayerOneCode,
			redCode:         task.PlayerTwoCode,
			blueLanguage:    task.PlayerOneLanguage,
			redLanguage:     task.PlayerTwoLanguage,
			blueLabel:       "player one",
			redLabel:        "player two",
			blueIsPlayerOne: true,
		}
	}
	return sideAssignments{
		blueCode:        task.PlayerTwoCode,
		redCode:         task.PlayerOneCode,
		blueLanguage:    task.PlayerTwoLanguage,
		redLanguage:     task.PlayerOneLanguage,
		blueLabel:       "player two",
		redLabel:        "player one",
		blueIsPlayerOne: false,
	}
}

// 實際對局流程
func (runner *Runner) runMatch(
	ctx context.Context,
	task worker.MatchTaskMessage,
	bluePlayer worker.PlayerSide,
	state *MatchState,
	replay *Replay,
) error {
	assignments := assignmentsForBluePlayer(task, bluePlayer)

	// 1. 取得 Sandbox
	blueSandbox, redSandbox, err :=
		runner.acquireSandboxes(ctx, assignments.blueLanguage, assignments.redLanguage)

	if err != nil {
		return newMatchError(worker.MatchResultErrorCodeSandboxAcquireFailed, err)
	}

	defer runner.pools.Release(blueSandbox)
	defer runner.pools.Release(redSandbox)

	// 2. 啟動玩家程式
	blueClient, err := startClient(
		ctx,
		blueSandbox,
		assignments.blueCode,
	)
	if err != nil {
		if buildError, isBuildError := asBuildError(err); isBuildError {
			setPlayerStderr(replay, assignments.blueIsPlayerOne, buildError.Output, "")
			setForfeitResult(replay, SideBlue, fmt.Errorf("%s build failed: %w", assignments.blueLabel, buildError))
			return nil
		}
		return newMatchError(worker.MatchResultErrorCodeBotStartFailed, fmt.Errorf("%s: %w", assignments.blueLabel, err))
	}
	defer blueClient.Close()

	redClient, err := startClient(
		ctx,
		redSandbox,
		assignments.redCode,
	)
	if err != nil {
		if buildError, isBuildError := asBuildError(err); isBuildError {
			setPlayerStderr(replay, assignments.blueIsPlayerOne, blueClient.Stderr(), buildError.Output)
			setForfeitResult(replay, SideRed, fmt.Errorf("%s build failed: %w", assignments.redLabel, buildError))
			return nil
		}
		return newMatchError(worker.MatchResultErrorCodeBotStartFailed, fmt.Errorf("%s: %w", assignments.redLabel, err))
	}
	defer redClient.Close()
	defer captureClientStderr(replay, blueClient, redClient, assignments.blueIsPlayerOne)

	// 3. 初始化雙方
	finished, err := initializePlayers(
		ctx,
		blueClient,
		redClient,
		state,
		replay,
		assignments.blueIsPlayerOne,
	)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return newMatchError(worker.MatchResultErrorCodeMatchTimeout, err)
		}
		return newMatchError(worker.MatchResultErrorCodeEngineError, err)
	}
	if finished {
		return nil
	}

	// 4. 執行對局
	if err := playMatch(
		ctx,
		blueClient,
		redClient,
		state,
		replay,
	); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return newMatchError(worker.MatchResultErrorCodeMatchTimeout, err)
		}
		return newMatchError(worker.MatchResultErrorCodeEngineError, err)
	}

	return nil
}

// 取得兩個 Sandbox（依藍方／紅方實際玩家語言）
func (runner *Runner) acquireSandboxes(
	ctx context.Context,
	blueLanguage string,
	redLanguage string,
) (*sandbox.Sandbox, *sandbox.Sandbox, error) {

	acquireCtx, cancel := context.WithTimeout(
		ctx,
		2*time.Second,
	)
	defer cancel()

	blueSandbox, err := runner.pools.Acquire(acquireCtx, blueLanguage)
	if err != nil {
		return nil, nil, err
	}

	redSandbox, err := runner.pools.Acquire(acquireCtx, redLanguage)
	if err != nil {
		runner.pools.Release(blueSandbox)
		return nil, nil, err
	}

	return blueSandbox, redSandbox, nil
}

// 啟動玩家程式
func startClient(
	ctx context.Context,
	sandboxInstance *sandbox.Sandbox,
	code string,
) (*bot.Client, error) {

	process, err := sandboxInstance.StartProcess(
		ctx,
		code,
	)
	if err != nil {
		return nil, err
	}

	return bot.NewClient(process), nil
}

func asBuildError(err error) (*sandbox.BuildError, bool) {
	var buildError *sandbox.BuildError
	if errors.As(err, &buildError) {
		return buildError, true
	}
	return nil, false
}

// 在關閉玩家程式前收集 stderr，避免除錯輸出遺失
func captureClientStderr(
	replay *Replay,
	blueClient *bot.Client,
	redClient *bot.Client,
	blueIsPlayerOne bool,
) {
	setPlayerStderr(replay, blueIsPlayerOne, blueClient.Stderr(), redClient.Stderr())
}

// 將藍／紅方的 stderr 對應回玩家一／玩家二
func setPlayerStderr(
	replay *Replay,
	blueIsPlayerOne bool,
	blueStderr string,
	redStderr string,
) {
	if blueIsPlayerOne {
		replay.PlayerOneStderr = blueStderr
		replay.PlayerTwoStderr = redStderr
		return
	}
	replay.PlayerOneStderr = redStderr
	replay.PlayerTwoStderr = blueStderr
}

const initialUnitHealth = 3

func oppositeWinner(side PlayerSide) Winner {
	if side == SideBlue {
		return WinnerRed
	}
	return WinnerBlue
}

func setForfeitResult(replay *Replay, losingSide PlayerSide, err error) {
	replay.Result = MatchResult{
		Winner: oppositeWinner(losingSide),
		Reason: EndReason(err.Error()),
	}
}

// 初始化雙方；若任一方超時或報錯直接判負並回傳 finished = true
func initializePlayers(
	ctx context.Context,
	blueClient *bot.Client,
	redClient *bot.Client,
	state *MatchState,
	replay *Replay,
	blueIsPlayerOne bool,
) (bool, error) {
	blueLabel := "player one"
	redLabel := "player two"
	if !blueIsPlayerOne {
		blueLabel = "player two"
		redLabel = "player one"
	}

	playerOneUnits, err := requestInitialUnits(ctx, blueClient, SideBlue)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		setForfeitResult(replay, SideBlue, fmt.Errorf("%s init failed: %w", blueLabel, err))
		return true, nil
	}

	playerTwoUnits, err := requestInitialUnits(ctx, redClient, SideRed)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		setForfeitResult(replay, SideRed, fmt.Errorf("%s init failed: %w", redLabel, err))
		return true, nil
	}

	// 3. 使用 state.AddUnit() 建立單位
	if err := addInitialUnits(state, SideBlue, playerOneUnits); err != nil {
		return false, fmt.Errorf("add blue units failed: %w", err)
	}
	if err := addInitialUnits(state, SideRed, playerTwoUnits); err != nil {
		return false, fmt.Errorf("add red units failed: %w", err)
	}

	// 4. 設定 replay.Init
	replay.Init = InitReplay{
		Unit: map[PlayerSide][]string{
			SideBlue: playerOneUnits,
			SideRed:  playerTwoUnits,
		},
	}

	return false, nil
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
	side PlayerSide,
) ([]string, error) {
	initCtx, cancel := context.WithTimeout(
		ctx,
		2*time.Second,
	)
	defer cancel()

	response, err := client.InitRequest(initCtx, string(side))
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
	blueClient *bot.Client,
	redClient *bot.Client,
	state *MatchState,
	replay *Replay,
) error {
	for turn := 0; turn < maxMatchTurns; turn++ {
		finished, err := playSideTurn(ctx, SideBlue, blueClient, state, replay)
		if err != nil {
			return fmt.Errorf("turn %d blue failed: %w", turn+1, err)
		}
		if finished {
			return nil
		}

		finished, err = playSideTurn(ctx, SideRed, redClient, state, replay)
		if err != nil {
			return fmt.Errorf("turn %d red failed: %w", turn+1, err)
		}
		if finished {
			return nil
		}
	}

	replay.Result = MatchResult{
		Winner: WinnerDraw,
		Reason: EndReasonTurnLimit,
	}

	return nil
}

// 執行單方一回合：依 ActionOrder 呼叫該方仍存活的每個角色；對局結束回傳 finished = true
func playSideTurn(
	ctx context.Context,
	side PlayerSide,
	client *bot.Client,
	state *MatchState,
	replay *Replay,
) (bool, error) {
	player := &state.UnitB
	if side == SideRed {
		player = &state.UnitR
	}

	for _, unitName := range ActionOrder {
		unitState, exists := player.Units[unitName]
		if !exists || unitState.Health <= 0 {
			continue
		}

		if advancePendingSpell(state, UnitID{Side: side, Name: unitName}, replay) {
			if winner, won := state.FindGoalWinner(); won {
				replay.Result = MatchResult{
					Winner: winner,
					Reason: EndReasonNormal,
				}
				return true, nil
			}
			continue
		}

		maxActions := GetUnitMaxActions(unitName)
		for step := 0; step < maxActions; step++ {
			if err := requestAndExecuteAction(ctx, side, client, unitName, state, replay); err != nil {
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				setForfeitResult(replay, side, fmt.Errorf("unit %s step %d: %w", unitName, step+1, err))
				return true, nil
			}

			if winner, won := state.FindGoalWinner(); won {
				replay.Result = MatchResult{
					Winner: winner,
					Reason: EndReasonNormal,
				}
				return true, nil
			}
		}
	}

	return false, nil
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

	actionName, args, err := ParseActionResponse(response)
	if err != nil {
		return err
	}

	actionFn, err := ResolveAction(unitName, actionName)
	if err != nil {
		return err
	}

	events := make([]ActionLog, 0)
	extraTicks := make([][]ActionLog, 0)
	if err := actionFn(ActionContext{
		State:      state,
		Side:       side,
		Unit:       unitName,
		Args:       args,
		Events:     &events,
		ExtraTicks: &extraTicks,
	}); err != nil {
		return err
	}

	if len(events) > 0 {
		replay.Log = append(replay.Log, events)
	}
	for _, tick := range extraTicks {
		replay.Log = append(replay.Log, tick)
	}

	return nil
}
