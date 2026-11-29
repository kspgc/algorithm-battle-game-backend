package judge

import (
	"context"
	"time"
)

const (
	defaultTurnTimeoutDuration = 100 * time.Millisecond
	maxMatchTurns              = 100
)

type Judge struct {
	sandboxPool         SandboxPool
	gameEngine          GameEngine
	turnTimeoutDuration time.Duration
	maxTurns            int
}

func NewJudge(sandboxPool SandboxPool, gameEngine GameEngine) *Judge {
	return &Judge{
		sandboxPool:         sandboxPool,
		gameEngine:          gameEngine,
		turnTimeoutDuration: defaultTurnTimeoutDuration,
		maxTurns:            maxMatchTurns,
	}
}

func (judge *Judge) RunMatch(ctx context.Context, request MatchRequest) (MatchReport, error) {
}
