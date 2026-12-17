package worker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	RedisAddressEnvironmentVariable = "REDIS_ADDR"
	DefaultRedisAddress             = "localhost:6379"
	RedisDatabaseNumber             = 0

	MatchTaskQueueKey     = "abg:queue:match:tasks"
	MatchResultQueueKey   = "abg:queue:match:results"
	MatchTaskDeadQueueKey = "abg:queue:match:tasks:dead"

	DefaultQueuePopTimeout = 5 * time.Second
)

type RedisQueue struct {
	client *redis.Client
}

func RedisAddressFromEnvironment() string {
	address := strings.TrimSpace(os.Getenv(RedisAddressEnvironmentVariable))
	if address == "" {
		return DefaultRedisAddress
	}
	return address
}

func NewRedisQueue(ctx context.Context, address string) (*RedisQueue, error) {
	resolvedAddress := strings.TrimSpace(address)
	if resolvedAddress == "" {
		resolvedAddress = DefaultRedisAddress
	}

	client := redis.NewClient(&redis.Options{
		Addr: resolvedAddress,
		DB:   RedisDatabaseNumber,
	})
	queue := &RedisQueue{client: client}

	if pingError := queue.Ping(ctx); pingError != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to redis at %s: %w", resolvedAddress, pingError)
	}

	return queue, nil
}

func (queue *RedisQueue) Client() *redis.Client {
	return queue.client
}

func (queue *RedisQueue) Ping(ctx context.Context) error {
	if err := queue.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}

func (queue *RedisQueue) Close() error {
	if err := queue.client.Close(); err != nil {
		return fmt.Errorf("close redis client: %w", err)
	}
	return nil
}

func (queue *RedisQueue) PushTask(ctx context.Context, payload []byte) error {
	if err := queue.client.LPush(ctx, MatchTaskQueueKey, string(payload)).Err(); err != nil {
		return fmt.Errorf("push match task: %w", err)
	}
	return nil
}

func (queue *RedisQueue) PopTask(ctx context.Context, timeout time.Duration) (string, bool, error) {
	effectiveTimeout := timeout
	if effectiveTimeout <= 0 {
		effectiveTimeout = DefaultQueuePopTimeout
	}

	values, popError := queue.client.BRPop(ctx, effectiveTimeout, MatchTaskQueueKey).Result()
	if errors.Is(popError, redis.Nil) {
		return "", false, nil
	}
	if popError != nil {
		return "", false, fmt.Errorf("pop match task: %w", popError)
	}
	if len(values) != 2 {
		return "", false, fmt.Errorf("pop match task: unexpected reply length %d", len(values))
	}

	return values[1], true, nil
}

func (queue *RedisQueue) PushResult(ctx context.Context, payload []byte) error {
	if err := queue.client.LPush(ctx, MatchResultQueueKey, string(payload)).Err(); err != nil {
		return fmt.Errorf("push match result: %w", err)
	}
	return nil
}

func (queue *RedisQueue) PushDeadTask(ctx context.Context, rawTask string) error {
	if err := queue.client.LPush(ctx, MatchTaskDeadQueueKey, rawTask).Err(); err != nil {
		return fmt.Errorf("push dead match task: %w", err)
	}
	return nil
}
