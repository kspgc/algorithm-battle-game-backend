package worker

import (
	"encoding/json"
	"fmt"
	"time"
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

type PlayerSide string

const (
	PlayerSideOne  PlayerSide = "player_one"
	PlayerSideTwo  PlayerSide = "player_two"
	PlayerSideDraw PlayerSide = "draw"
	PlayerSideNone PlayerSide = ""
)

type GameOutcome struct {
	GameNumber        int               `json:"game_number"`
	FirstMover        PlayerSide        `json:"first_mover"`
	Winner            PlayerSide        `json:"winner"`
	PlayerOneScore    int               `json:"player_one_score"`
	PlayerTwoScore    int               `json:"player_two_score"`
	TerminationReason string            `json:"termination_reason"`
	ReplayFrames      []json.RawMessage `json:"replay_frames"`
	PlayerOneStderr   string            `json:"player_one_stderr,omitempty"`
	PlayerTwoStderr   string            `json:"player_two_stderr,omitempty"`
}

type MatchReport struct {
	MatchID             string        `json:"match_id"`
	Seed                int64         `json:"seed"`
	Winner              PlayerSide    `json:"winner,omitempty"`
	PlayerOneTotalScore int           `json:"player_one_total_score"`
	PlayerTwoTotalScore int           `json:"player_two_total_score"`
	Games               []GameOutcome `json:"games"`
	SystemError         string        `json:"system_error,omitempty"`
}

type MatchResultError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type MatchResultMessage struct {
	SchemaVersion int               `json:"schema_version"`
	MatchID       string            `json:"match_id"`
	Status        MatchResultStatus `json:"status"`
	Report        *MatchReport      `json:"report"`
	Error         *MatchResultError `json:"error"`
	Timestamp     time.Time         `json:"timestamp"`
}

func NewRunningMatchResult(matchID string) MatchResultMessage {
	return MatchResultMessage{
		SchemaVersion: MatchResultSchemaVersion,
		MatchID:       matchID,
		Status:        MatchResultStatusRunning,
		Timestamp:     time.Now().UTC(),
	}
}

func NewFinishedMatchResult(matchID string, report MatchReport) MatchResultMessage {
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
