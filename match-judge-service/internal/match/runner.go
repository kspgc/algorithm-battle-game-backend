package match

import (
	"context"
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

// 初始化雙方
func initializePlayers(
	ctx context.Context,
	playerOne *bot.Client,
	playerTwo *bot.Client,
	state *MatchState,
	replay *Replay,
) error {

	// TODO:
	// 1. 呼叫雙方 InitRequest
	// 2. 解析雙方回傳的單位資料
	// 3. 使用 state.AddUnit() 建立單位
	// 4. 設定 replay.Init

	return nil
}

// 執行對局
func playMatch(
	ctx context.Context,
	playerOne *bot.Client,
	playerTwo *bot.Client,
	state *MatchState,
	replay *Replay,
) error {

	// TODO:
	// 1. 取得雙方行動
	// 2. 驗證行動是否合法
	// 3. 執行遊戲規則
	// 4. 更新 state
	// 5. 將每回合行動加入 replay.Log
	// 6. 判斷對局是否結束
	// 7. 設定 replay.Result

	return nil
}
