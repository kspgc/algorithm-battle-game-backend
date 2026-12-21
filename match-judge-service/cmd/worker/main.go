package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/docker/docker/client"

	"match-judge-service/internal/match"
	"match-judge-service/internal/sandbox"
	"match-judge-service/internal/worker"
)

const (
	poolSizeEnvironmentVariable = "JUDGE_POOL_SIZE"
	defaultPoolSize             = 2
	poolCloseTimeout            = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if runError := run(logger); runError != nil {
		logger.Error("worker stopped with error", "error", runError)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	workerContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	address := worker.RedisAddressFromEnvironment()
	queue, connectError := worker.NewRedisQueue(workerContext, address)
	if connectError != nil {
		return connectError
	}
	defer closeQueue(logger, queue)
	logger.Info("connected to redis", "address", address)

	dockerClient, clientError := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if clientError != nil {
		return clientError
	}
	defer closeDockerClient(logger, dockerClient)

	pools, poolError := sandbox.NewPoolSet(
		workerContext,
		dockerClient,
		sandbox.BuiltinEnvironments(),
		poolSizeFromEnvironment(),
	)
	if poolError != nil {
		return poolError
	}
	defer closePools(logger, pools)

	runner := match.NewRunner(pools)
	executeMatchTask := func(executeContext context.Context, task worker.MatchTaskMessage) (worker.MatchReport, error) {
		return executeMatch(executeContext, runner, task)
	}
	workerInstance := worker.NewWorker(queue, executeMatchTask, logger)

	logger.Info("match worker started")
	runError := workerInstance.Run(workerContext)
	logger.Info("match worker stopped")
	return runError
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Helpers
// === === === === === === === === === === === === === === === === === === === === === === ===

func poolSizeFromEnvironment() int {
	rawValue := strings.TrimSpace(os.Getenv(poolSizeEnvironmentVariable))
	if rawValue == "" {
		return defaultPoolSize
	}

	parsedSize, parseError := strconv.Atoi(rawValue)
	if parseError != nil || parsedSize < defaultPoolSize {
		return defaultPoolSize
	}
	return parsedSize
}

func closePools(logger *slog.Logger, pools *sandbox.PoolSet) {
	closeContext, cancel := context.WithTimeout(context.Background(), poolCloseTimeout)
	defer cancel()

	if closeError := pools.Close(closeContext); closeError != nil {
		logger.Warn("failed to close sandbox pools", "error", closeError)
	}
}

func closeDockerClient(logger *slog.Logger, dockerClient *client.Client) {
	if closeError := dockerClient.Close(); closeError != nil {
		logger.Warn("failed to close docker client", "error", closeError)
	}
}

func closeQueue(logger *slog.Logger, queue *worker.RedisQueue) {
	if closeError := queue.Close(); closeError != nil {
		logger.Warn("failed to close redis connection", "error", closeError)
	}
}
