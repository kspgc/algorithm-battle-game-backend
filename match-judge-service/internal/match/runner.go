package match

import (
	"context"
	"fmt"
	"time"

	"match-judge-service/internal/bot"
	"match-judge-service/internal/sandbox"
)

const (
	acquireTimeout      = 2 * time.Second
	startProcessTimeout = 2 * time.Second
)

type Runner struct {
	pool *sandbox.Pool
}

func NewRunner(pool *sandbox.Pool) *Runner {
	return &Runner{
		pool: pool,
	}
}

// 對外的主要入口
func (runner *Runner) RunMatch(
	ctx context.Context,
	playerOneCode string,
	playerTwoCode string,
) error {

	// 執行對局，這個函式返回前會完成資源清理
	err := runner.runWithResources(
		ctx,
		playerOneCode,
		playerTwoCode,
	)

	// =================================
	// 後續處理區域
	// =================================

	if err != nil {
		// TODO: 記錄對局錯誤
		// TODO: 判斷是否需要判定玩家敗北
		// TODO: 整理錯誤資訊
		return err
	}

	// TODO: 儲存對局結果
	// TODO: 回報對局完成

	return nil
}

// 負責取得資源、啟動程式及執行對局
func (runner *Runner) runWithResources(
	ctx context.Context,
	playerOneCode string,
	playerTwoCode string,
) error {

	// =================================
	// 1. 取得兩個 Sandbox
	// =================================

	acquireCtx, cancelAcquire := context.WithTimeout(
		ctx,
		acquireTimeout,
	)
	defer cancelAcquire()

	playerOneSandbox, err := runner.pool.Acquire(acquireCtx)
	if err != nil {
		return fmt.Errorf("acquire player one sandbox: %w", err)
	}

	// 取得成功後，立即安排歸還
	defer runner.pool.Release(playerOneSandbox)

	playerTwoSandbox, err := runner.pool.Acquire(acquireCtx)
	if err != nil {
		return fmt.Errorf("acquire player two sandbox: %w", err)
	}

	defer runner.pool.Release(playerTwoSandbox)

	// =================================
	// 2. 啟動兩個玩家程式
	// =================================

	startCtx, cancelStart := context.WithTimeout(
		ctx,
		startProcessTimeout,
	)

	playerOneProcess, err := playerOneSandbox.StartProcess(
		startCtx,
		playerOneCode,
	)

	cancelStart()

	if err != nil {
		return fmt.Errorf("start player one process: %w", err)
	}

	startCtx, cancelStart = context.WithTimeout(
		ctx,
		startProcessTimeout,
	)

	playerTwoProcess, err := playerTwoSandbox.StartProcess(
		startCtx,
		playerTwoCode,
	)

	cancelStart()

	if err != nil {
		// 第一個程序已經啟動，關閉其通訊連線
		playerOneProcess.Close()

		return fmt.Errorf("start player two process: %w", err)
	}

	// =================================
	// 3. 建立 Bot Client
	// =================================

	playerOne := bot.NewClient(playerOneProcess)
	playerTwo := bot.NewClient(playerTwoProcess)

	// 注意 defer 的執行順序：
	// Client.Close 會先執行，Pool.Release 後執行。

	defer playerOne.Close()
	defer playerTwo.Close()

	// =================================
	// 4. 初始化雙方
	// =================================

	// TODO: InitRequest()

	// =================================
	// 5. 執行對戰
	// =================================

	// TODO: 執行回合、取得玩家行動、更新遊戲狀態

	return nil
}
