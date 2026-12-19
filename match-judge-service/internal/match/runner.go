package match

import (
	"context"
	"time"

	"match-judge-service/internal/bot"
	"match-judge-service/internal/sandbox"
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
	playerOneCode string,
	playerTwoCode string,
) (Replay, error) {

	replay, err := runner.runMatch(
		ctx,
		playerOneCode,
		playerTwoCode,
	)

	if err != nil {
		// TODO: 記錄錯誤、分類失敗原因
		return Replay{}, err
	}

	// TODO: 後續處理，例如儲存 Replay、回報 Worker

	return replay, nil
}

// 實際對局流程
func (runner *Runner) runMatch(
	ctx context.Context,
	playerOneCode string,
	playerTwoCode string,
) (Replay, error) {

	// 1. 取得 Sandbox
	playerOneSandbox, playerTwoSandbox, err :=
		runner.acquireSandboxes(ctx)

	if err != nil {
		return Replay{}, err
	}

	defer runner.pool.Release(playerOneSandbox)
	defer runner.pool.Release(playerTwoSandbox)

	// 2. 啟動玩家程式
	playerOne, err := startClient(ctx, playerOneSandbox, playerOneCode)
	if err != nil {
		return Replay{}, err
	}
	defer playerOne.Close()

	playerTwo, err := startClient(ctx, playerTwoSandbox, playerTwoCode)
	if err != nil {
		return Replay{}, err
	}
	defer playerTwo.Close()

	// 3. 初始化雙方
	if err := initializePlayers(ctx, playerOne, playerTwo); err != nil {
		return Replay{}, err
	}

	// 4. 執行對局
	replay, err := playMatch(ctx, playerOne, playerTwo)
	if err != nil {
		return Replay{}, err
	}

	return replay, nil
}

// 取得兩個 Sandbox
func (runner *Runner) acquireSandboxes(
	ctx context.Context,
) (*sandbox.Sandbox, *sandbox.Sandbox, error) {

	acquireCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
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

	startCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	process, err := sandboxInstance.StartProcess(startCtx, code)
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
) error {

	// TODO: 呼叫雙方 InitRequest
	return nil
}

// 執行對局
func playMatch(
	ctx context.Context,
	playerOne *bot.Client,
	playerTwo *bot.Client,
) (Replay, error) {

	replay := Replay{}

	// TODO:
	// 1. 取得雙方行動
	// 2. 執行遊戲規則
	// 3. 更新遊戲狀態
	// 4. 將每回合狀態加入 replay.Frames
	// 5. 判斷是否結束

	return replay, nil
}
