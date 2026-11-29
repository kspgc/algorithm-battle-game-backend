package sandbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/docker/docker/client"
	"golang.org/x/sync/errgroup"
)

const (
	maxCreateRetries   = 5
	retryDelay         = 2 * time.Second
	initCleanupTimeout = 15 * time.Second
)

func validatePoolConfig(dockerClient *client.Client, environment SandboxEnvironmentConfig, size int) error {
	if dockerClient == nil {
		return errors.New("docker client cannot be nil")
	}
	if size <= 0 {
		return fmt.Errorf("%w: got %d", ErrInvalidPoolSize, size)
	}
	if err := environment.validate(); err != nil {
		return fmt.Errorf("invalid environment: %w", err)
	}
	return nil
}

func (pool *Pool) warmup(ctx context.Context, count int) error {
	group, warmupCtx := errgroup.WithContext(ctx)

	for range count {
		group.Go(func() error {
			return pool.warmupSingle(warmupCtx)
		})
	}

	return group.Wait()
}

func (pool *Pool) warmupSingle(ctx context.Context) (err error) {
	defer func() {
		if recoveredValue := recover(); recoveredValue != nil {
			err = fmt.Errorf("warmup single sandbox panic: %v", recoveredValue)
		}
	}()

	if err := ctx.Err(); err != nil {
		return err
	}

	sandbox, err := pool.createWarmContainer(ctx)
	if err != nil {
		return err
	}

	if !pool.registerAndEnqueue(sandbox) {
		pool.cleanupContainer(sandbox.ID)
		return nil
	}

	return nil
}

func (pool *Pool) cleanupAfterFailedInit() {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), initCleanupTimeout)
	defer cancel()

	_ = pool.Close(cleanupCtx)
}

func (pool *Pool) replaceSandbox(oldSandbox *Sandbox) {
	defer func() {
		if recoveredValue := recover(); recoveredValue != nil {
			// TODO: 可在此接入專案的 Logger 記錄 panic 詳情 (recoveredValue)
			_ = recoveredValue
		}
	}()

	pool.cleanupContainer(oldSandbox.ID)

	var lastErr error
	for range maxCreateRetries {
		if pool.isClosed() {
			return
		}

		err := pool.tryReplaceOnce()
		if err == nil {
			return
		}

		lastErr = err
		time.Sleep(retryDelay)
	}

	// TODO: 可在此接入專案的 Logger 記錄補建失敗
	_ = lastErr
}

func (pool *Pool) tryReplaceOnce() error {
	newSandbox, err := pool.tryCreateWarmContainer()
	if err != nil {
		return err
	}

	if !pool.registerAndEnqueue(newSandbox) {
		pool.cleanupContainer(newSandbox.ID)
	}
	return nil
}
