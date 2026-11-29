package worker

import (
	"context"
	"match-judge-service/internal/judge"
	"match-judge-service/internal/sandbox"
)

var _ judge.SandboxPool = (*sandboxPoolAdapter)(nil)
var _ judge.SandboxRunner = (*sandboxRunnerAdapter)(nil)

// === === === === === === === === === === === === === === === === === === === === === === === ===
// judge.SandboxPool
// === === === === === === === === === === === === === === === === === === === === === === === ===

type sandboxPoolAdapter struct {
	pool *sandbox.Pool
}

func newSandboxPoolAdapter(pool *sandbox.Pool) *sandboxPoolAdapter {
	return &sandboxPoolAdapter{
		pool: pool,
	}
}

func (adapter *sandboxPoolAdapter) Acquire(ctx context.Context) (judge.SandboxRunner, error) {
	acquiredSandbox, err := adapter.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}

	return &sandboxRunnerAdapter{
		sandbox: acquiredSandbox,
	}, nil
}

func (adapter *sandboxPoolAdapter) Release(runner judge.SandboxRunner) {
	adaptedRunner, isAdapted := runner.(*sandboxRunnerAdapter)
	if !isAdapted {
		return
	}

	adapter.pool.Release(adaptedRunner.sandbox)
}

// === === === === === === === === === === === === === === === === === === === === === === === ===
// judge.SandboxRunner
// === === === === === === === === === === === === === === === === === === === === === === === ===

type sandboxRunnerAdapter struct {
	sandbox *sandbox.Sandbox
}

func (adapter *sandboxRunnerAdapter) StartProcess(ctx context.Context, playerCode string) (judge.BotSession, error) {
	return adapter.sandbox.StartProcess(ctx, playerCode)
}
