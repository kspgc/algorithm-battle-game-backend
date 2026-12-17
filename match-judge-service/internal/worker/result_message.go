package worker

import (
	"encoding/json"
	"fmt"
	"time"

	"match-judge-service/internal/judge"
)

const (
	MatchResultSchemaVersion = 1

	MatchResultStatusRunning  MatchResultStatus = "running"
	MatchResultStatusFinished MatchResultStatus = "finished"
	MatchResultStatusFailed   MatchResultStatus = "failed"

	MatchResultErrorCodeInvalidTask          = "invalid_task"
	MatchResultErrorCodeUnsupportedLanguage  = "unsupported_language"
	MatchResultErrorCodeSandboxAcquireFailed = "sandbox_acquire_failed"
	MatchResultErrorCodeBotStartFailed       = "bot_start_failed"
	MatchResultErrorCodeEngineError          = "engine_error"
	MatchResultErrorCodeMatchTimeout         = "match_timeout"
	MatchResultErrorCodeInternalError        = "internal_error"
)

type MatchResultStatus string

type MatchResultError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type MatchResultMessage struct {
	SchemaVersion int                `json:"schema_version"`
	MatchID       string             `json:"match_id"`
	Status        MatchResultStatus  `json:"status"`
	Report        *judge.MatchReport `json:"report"`
	Error         *MatchResultError  `json:"error"`
	Timestamp     time.Time          `json:"timestamp"`
}

func NewRunningMatchResult(matchID string) MatchResultMessage {
	return MatchResultMessage{
		SchemaVersion: MatchResultSchemaVersion,
		MatchID:       matchID,
		Status:        MatchResultStatusRunning,
		Timestamp:     time.Now().UTC(),
	}
}

func NewFinishedMatchResult(matchID string, report judge.MatchReport) MatchResultMessage {
	reportCopy := report
	return MatchResultMessage{
		SchemaVersion: MatchResultSchemaVersion,
		MatchID:       matchID,
		Status:        MatchResultStatusFinished,
		Report:        &reportCopy,
		Timestamp:     time.Now().UTC(),
	}
}

func NewFailedMatchResult(matchID string, errorCode string, errorMessage string) MatchResultMessage {
	return MatchResultMessage{
		SchemaVersion: MatchResultSchemaVersion,
		MatchID:       matchID,
		Status:        MatchResultStatusFailed,
		Error: &MatchResultError{
			Code:    errorCode,
			Message: errorMessage,
		},
		Timestamp: time.Now().UTC(),
	}
}

func EncodeMatchResult(message MatchResultMessage) ([]byte, error) {
	encoded, encodeError := json.Marshal(message)
	if encodeError != nil {
		return nil, fmt.Errorf("encode match result: %w", encodeError)
	}
	return encoded, nil
}
