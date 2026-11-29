package sandbox

import (
	"context"
	"fmt"
	"sync"

	"github.com/docker/docker/client"
)

type Pool struct {
	client      *client.Client
	environment SandboxEnvironmentConfig
	idle        chan *Sandbox

	activeLock sync.Mutex
	active     map[*Sandbox]struct{}
	inUse      map[*Sandbox]struct{}
	closed     bool
}

func NewPool(ctx context.Context, dockerClient *client.Client, environment SandboxEnvironmentConfig, size int) (*Pool, error) {
	if err := validatePoolConfig(dockerClient, environment, size); err != nil {
		return nil, err
	}

	pool := &Pool{
		client:      dockerClient,
		environment: environment,
		idle:        make(chan *Sandbox, size),
		active:      make(map[*Sandbox]struct{}, size),
	}

	if err := pool.warmup(ctx, size); err != nil {
		pool.cleanupAfterFailedInit()
		return nil, fmt.Errorf("warmup %s pool: %w", environment.Name, err)
	}

	return pool, nil
}

// FIX: isClosed() 與 <-pool.idle 之間存在 TOCTOU 窗口，Close 可能已將該沙盒排入銷毀；應在同一鎖內完成狀態檢查與取用，或取出後再次驗證池狀態。
func (pool *Pool) Acquire(ctx context.Context) (*Sandbox, error) {
	if pool.isClosed() {
		return nil, ErrPoolClosed
	}

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("acquire sandbox: %w", ctx.Err())
	case sandbox, ok := <-pool.idle:
		if !ok || sandbox == nil {
			return nil, ErrPoolClosed
		}
		if !pool.markAsInUse(sandbox) {
			return nil, ErrPoolClosed
		}
		return sandbox, nil
	}
}

func (pool *Pool) Release(sandbox *Sandbox) {
	if sandbox == nil {
		return
	}

	if !pool.unregister(sandbox) {
		if pool.isClosed() {
			go pool.destroyAll(context.Background(), []*Sandbox{sandbox})
		}
		return
	}

	go pool.replaceSandbox(sandbox)
}

func (pool *Pool) Close(ctx context.Context) error {
	targets, ok := pool.closeAndDrain()
	if !ok {
		return nil
	}

	return pool.destroyAll(ctx, targets)
}
