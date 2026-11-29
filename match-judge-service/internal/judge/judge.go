package judge

import (
	"context"
)

type SandboxPool interface {
	Acquire(ctx context.Context) (SandboxRunner, error)
	Release(runner SandboxRunner)
}

type SandboxRunner interface {
	StartProcess(ctx context.Context, playerCode string) (BotSession, error)
}

type BotSession interface {
	SendLine(payload string) error
	ReadLine(ctx context.Context) (string, error)
	Stderr() string
	Close()
}

