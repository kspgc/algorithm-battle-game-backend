package sandbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/docker/docker/client"
)

type PoolSet struct {
	pools map[string]*Pool
}

func NewPoolSet(
	ctx context.Context,
	dockerClient *client.Client,
	environments map[string]SandboxEnvironmentConfig,
	size int,
) (*PoolSet, error) {
	languages := sortedEnvironmentLanguages(environments)
	pools := make(map[string]*Pool, len(languages))

	for _, language := range languages {
		environment := environments[language]
		pool, poolError := NewPool(ctx, dockerClient, environment, size)
		if poolError != nil {
			cleanupContext, cancelCleanup := context.WithTimeout(context.Background(), initCleanupTimeout)
			defer cancelCleanup()
			_ = closePools(cleanupContext, pools)
			return nil, fmt.Errorf("create %s pool: %w", language, poolError)
		}
		pools[language] = pool
	}

	return &PoolSet{pools: pools}, nil
}

func (poolSet *PoolSet) Acquire(ctx context.Context, language string) (*Sandbox, error) {
	pool, exists := poolSet.pools[language]
	if !exists {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedLanguage, language)
	}
	return pool.Acquire(ctx)
}

func (poolSet *PoolSet) Release(sandbox *Sandbox) {
	if sandbox == nil || sandbox.owner == nil {
		return
	}
	sandbox.owner.Release(sandbox)
}

func (poolSet *PoolSet) Close(ctx context.Context) error {
	return closePools(ctx, poolSet.pools)
}

func sortedEnvironmentLanguages(environments map[string]SandboxEnvironmentConfig) []string {
	languages := make([]string, 0, len(environments))
	for language := range environments {
		languages = append(languages, language)
	}
	slices.Sort(languages)
	return languages
}

func closePools(ctx context.Context, pools map[string]*Pool) error {
	languages := make([]string, 0, len(pools))
	for language := range pools {
		languages = append(languages, language)
	}
	slices.Sort(languages)

	var (
		waitGroup sync.WaitGroup
		errLock   sync.Mutex
		errs      = make([]error, 0)
	)

	for _, language := range languages {
		waitGroup.Add(1)
		go func(language string) {
			defer waitGroup.Done()

			if closeError := pools[language].Close(ctx); closeError != nil {
				errLock.Lock()
				errs = append(errs, fmt.Errorf("close %s pool: %w", language, closeError))
				errLock.Unlock()
			}
		}(language)
	}

	waitGroup.Wait()
	return errors.Join(errs...)
}
