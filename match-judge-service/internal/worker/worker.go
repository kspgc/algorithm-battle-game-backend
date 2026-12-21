package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"match-judge-service/internal/sandbox"
)

const (
	queueErrorRetryDelay = time.Second
	resultPushTimeout    = 5 * time.Second
	deadTaskPushTimeout  = 5 * time.Second
)

// MatchExecutor 執行任務並回傳平台契約的對局報告。
type MatchExecutor func(ctx context.Context, task MatchTaskMessage) (MatchReport, error)

// ErrorCoder 讓執行層回傳契約定義的錯誤碼。
type ErrorCoder interface {
	ErrorCode() string
}

type Worker struct {
	queue        *RedisQueue
	executeMatch MatchExecutor
	logger       *slog.Logger
	popTimeout   time.Duration
}

func NewWorker(queue *RedisQueue, executeMatch MatchExecutor, logger *slog.Logger) *Worker {
	return &Worker{
		queue:        queue,
		executeMatch: executeMatch,
		logger:       logger,
		popTimeout:   DefaultQueuePopTimeout,
	}
}

func (worker *Worker) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		rawTask, found, popError := worker.queue.PopTask(ctx, worker.popTimeout)
		if popError != nil {
			if ctx.Err() != nil {
				return nil
			}
			worker.logger.Error("failed to pop match task", "error", popError)
			if !waitForRetry(ctx, queueErrorRetryDelay) {
				return nil
			}
			continue
		}
		if !found {
			continue
		}

		worker.handleRawTask(ctx, rawTask)
	}
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Task handling
// === === === === === === === === === === === === === === === === === === === === === === ===

func (worker *Worker) handleRawTask(ctx context.Context, rawTask string) {
	task, parseError := ParseMatchTask(rawTask)
	if parseError != nil {
		worker.handleParseError(ctx, rawTask, parseError)
		return
	}

	if !isSupportedTask(task) {
		failedMessage := NewFailedMatchResult(
			task.MatchID,
			MatchResultErrorCodeUnsupportedLanguage,
			unsupportedLanguageMessage(task),
		)
		worker.publishResult(ctx, failedMessage)
		return
	}

	worker.publishResult(ctx, NewRunningMatchResult(task.MatchID))

	report, executeError := worker.executeSafely(ctx, task)
	if executeError != nil {
		worker.logger.Error("match execution failed", "match_id", task.MatchID, "error", executeError)
		failedMessage := NewFailedMatchResult(task.MatchID, errorCodeOf(executeError), executeError.Error())
		worker.publishResult(ctx, failedMessage)
		return
	}

	report.MatchID = task.MatchID
	report.Seed = task.Seed
	worker.publishResult(ctx, NewFinishedMatchResult(task.MatchID, report))
}

func (worker *Worker) handleParseError(ctx context.Context, rawTask string, parseError *MatchTaskParseError) {
	if parseError.Code == MatchTaskErrorCodeDeadLetter {
		worker.publishDeadTask(ctx, rawTask)
		return
	}

	failedMessage := NewFailedMatchResult(parseError.MatchID, parseError.Code, parseError.Message)
	worker.publishResult(ctx, failedMessage)
}

func (worker *Worker) executeSafely(ctx context.Context, task MatchTaskMessage) (report MatchReport, executeError error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			executeError = fmt.Errorf("panic while executing match: %v", recovered)
		}
	}()

	return worker.executeMatch(context.WithoutCancel(ctx), task)
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Publishing
// === === === === === === === === === === === === === === === === === === === === === === ===

func (worker *Worker) publishResult(ctx context.Context, message MatchResultMessage) {
	payload, encodeError := EncodeMatchResult(message)
	if encodeError != nil {
		worker.logger.Error("failed to encode match result", "match_id", message.MatchID, "error", encodeError)
		return
	}

	pushContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), resultPushTimeout)
	defer cancel()

	if pushError := worker.queue.PushResult(pushContext, payload); pushError != nil {
		worker.logger.Error(
			"failed to push match result",
			"match_id", message.MatchID,
			"status", message.Status,
			"error", pushError,
		)
	}
}

func (worker *Worker) publishDeadTask(ctx context.Context, rawTask string) {
	pushContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), deadTaskPushTimeout)
	defer cancel()

	if pushError := worker.queue.PushDeadTask(pushContext, rawTask); pushError != nil {
		worker.logger.Error("failed to push dead match task", "error", pushError)
	}
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Helpers
// === === === === === === === === === === === === === === === === === === === === === === ===

func isSupportedTask(task MatchTaskMessage) bool {
	return sandbox.IsSupportedLanguage(task.PlayerOneLanguage) &&
		sandbox.IsSupportedLanguage(task.PlayerTwoLanguage)
}

func unsupportedLanguageMessage(task MatchTaskMessage) string {
	return fmt.Sprintf(
		"unsupported language combination: player_one=%q player_two=%q",
		task.PlayerOneLanguage,
		task.PlayerTwoLanguage,
	)
}

func errorCodeOf(executeError error) string {
	var codedError ErrorCoder
	if errors.As(executeError, &codedError) {
		code := strings.TrimSpace(codedError.ErrorCode())
		if code != "" {
			return code
		}
	}
	return MatchResultErrorCodeInternalError
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
