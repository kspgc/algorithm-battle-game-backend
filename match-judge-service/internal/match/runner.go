package match

import (
	"context"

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

func (runner *Runner) RunMatch(
	ctx context.Context,
	playerOneCode string,
	playerTwoCode string,
) error {

	// TODO 1. 取得兩個 Sandbox

	// TODO 2. 啟動兩個玩家程式

	// TODO 3. 建立兩個 BotClient

	// TODO 4. 初始化雙方

	// TODO 5. 執行對戰

	// TODO 6. 清理資源

	return nil
}
