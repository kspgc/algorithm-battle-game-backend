package judge

import (
	"context"
	"fmt"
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
	playerOneSandbox, playerTwoSandbox, acquireError := judge.acquireSandboxPair(ctx)
	if acquireError != nil {
		return MatchReport{}, acquireError
	}
	defer judge.releaseSandboxPair(playerOneSandbox, playerTwoSandbox)
}

// ==============
// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===
// LifeCycle
// ==============

func (judge *Judge) acquireSandboxPair(ctx context.Context) (SandboxRunner, SandboxRunner, error) {
	firstSandbox, err := judge.sandboxPool.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire player one sandbox: %w", err)
	}

	secondSandbox, err := judge.sandboxPool.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire player two sandbox: %w", err)
	}

	return firstSandbox, secondSandbox, nil
}

func (judge *Judge) releaseSandboxPair(firstSandbox SandboxRunner, secondSandbox SandboxRunner) {
	judge.sandboxPool.Release(firstSandbox)
	judge.sandboxPool.Release(secondSandbox)
}
