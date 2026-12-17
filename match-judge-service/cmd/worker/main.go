package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"match-judge-service/internal/worker"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if runError := run(logger); runError != nil {
		logger.Error("worker stopped with error", "error", runError)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	address := worker.RedisAddressFromEnvironment()
	queue, connectError := worker.NewRedisQueue(ctx, address)
	if connectError != nil {
		return connectError
	}
	defer closeQueue(logger, queue)

	logger.Info("connected to redis", "address", address)
	<-ctx.Done()
	logger.Info("shutdown signal received")
	return nil
}

func closeQueue(logger *slog.Logger, queue *worker.RedisQueue) {
	if closeError := queue.Close(); closeError != nil {
		logger.Warn("failed to close redis connection", "error", closeError)
	}
}
