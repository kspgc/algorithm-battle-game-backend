package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MatchTaskSchemaVersion = 1
	MaxSourceCodeBytes     = 1024 * 1024

	MatchTaskErrorCodeDeadLetter  = "dead_letter"
	MatchTaskErrorCodeInvalidTask = "invalid_task"
)

type MatchTaskMessage struct {
	SchemaVersion     int    `json:"schema_version"`
	MatchID           string `json:"match_id"`
	GameType          string `json:"game_type"`
	Seed              int64  `json:"seed"`
	PlayerOneLanguage string `json:"player_one_language"`
	PlayerOneCode     string `json:"player_one_code"`
	PlayerTwoLanguage string `json:"player_two_language"`
	PlayerTwoCode     string `json:"player_two_code"`
}

type MatchTaskParseError struct {
	Code    string
	MatchID string
	Message string
}

func (parseError *MatchTaskParseError) Error() string {
	if parseError.MatchID == "" {
		return fmt.Sprintf("%s: %s", parseError.Code, parseError.Message)
	}
	return fmt.Sprintf("%s (match_id=%s): %s", parseError.Code, parseError.MatchID, parseError.Message)
}

type rawMatchTaskMessage struct {
	SchemaVersion     *int    `json:"schema_version"`
	MatchID           *string `json:"match_id"`
	GameType          *string `json:"game_type"`
	Seed              *int64  `json:"seed"`
	PlayerOneLanguage *string `json:"player_one_language"`
	PlayerOneCode     *string `json:"player_one_code"`
	PlayerTwoLanguage *string `json:"player_two_language"`
	PlayerTwoCode     *string `json:"player_two_code"`
}

func ParseMatchTask(rawTask string) (MatchTaskMessage, *MatchTaskParseError) {
	matchID, matchIDError := extractMatchID(rawTask)
	if matchIDError != nil {
		return MatchTaskMessage{}, newMatchTaskParseError(MatchTaskErrorCodeDeadLetter, "", matchIDError)
	}

	var rawMessage rawMatchTaskMessage
	if decodeError := json.Unmarshal([]byte(rawTask), &rawMessage); decodeError != nil {
		return MatchTaskMessage{}, newMatchTaskParseError(MatchTaskErrorCodeInvalidTask, matchID, fmt.Errorf("decode task fields: %w", decodeError))
	}
	if validationError := validateRawMatchTask(rawMessage); validationError != nil {
		return MatchTaskMessage{}, newMatchTaskParseError(MatchTaskErrorCodeInvalidTask, matchID, validationError)
	}

	return buildMatchTaskMessage(rawMessage), nil
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Validation
// === === === === === === === === === === === === === === === === === === === === === === ===

func extractMatchID(rawTask string) (string, error) {
	var rawFields map[string]json.RawMessage
	if decodeError := json.Unmarshal([]byte(rawTask), &rawFields); decodeError != nil {
		return "", fmt.Errorf("decode task json: %w", decodeError)
	}
	if rawFields == nil {
		return "", fmt.Errorf("task payload must be a json object")
	}

	rawMatchID, exists := rawFields["match_id"]
	if !exists {
		return "", fmt.Errorf("match_id is required")
	}

	var matchID string
	if decodeError := json.Unmarshal(rawMatchID, &matchID); decodeError != nil {
		return "", fmt.Errorf("match_id must be a string")
	}
	if strings.TrimSpace(matchID) == "" {
		return "", fmt.Errorf("match_id must not be empty")
	}
	return matchID, nil
}

func validateRawMatchTask(rawMessage rawMatchTaskMessage) error {
	if validationError := validateTaskMetadata(rawMessage); validationError != nil {
		return validationError
	}
	if validationError := validateTaskLanguages(rawMessage); validationError != nil {
		return validationError
	}
	if validationError := validateSourceCode("player_one_code", rawMessage.PlayerOneCode); validationError != nil {
		return validationError
	}
	return validateSourceCode("player_two_code", rawMessage.PlayerTwoCode)
}

func validateTaskMetadata(rawMessage rawMatchTaskMessage) error {
	if rawMessage.SchemaVersion == nil {
		return fmt.Errorf("schema_version is required")
	}
	if *rawMessage.SchemaVersion != MatchTaskSchemaVersion {
		return fmt.Errorf("unsupported schema_version: %d", *rawMessage.SchemaVersion)
	}
	if rawMessage.MatchID == nil || strings.TrimSpace(*rawMessage.MatchID) == "" {
		return fmt.Errorf("match_id must not be empty")
	}
	if rawMessage.GameType == nil || strings.TrimSpace(*rawMessage.GameType) == "" {
		return fmt.Errorf("game_type is required")
	}
	if rawMessage.Seed == nil {
		return fmt.Errorf("seed is required")
	}
	return nil
}

func validateTaskLanguages(rawMessage rawMatchTaskMessage) error {
	if validationError := validateRequiredLanguage("player_one_language", rawMessage.PlayerOneLanguage); validationError != nil {
		return validationError
	}
	return validateRequiredLanguage("player_two_language", rawMessage.PlayerTwoLanguage)
}

func validateRequiredLanguage(fieldName string, language *string) error {
	if language == nil {
		return fmt.Errorf("%s is required", fieldName)
	}
	if strings.TrimSpace(*language) == "" {
		return fmt.Errorf("%s must not be empty", fieldName)
	}
	return nil
}

func validateSourceCode(fieldName string, sourceCode *string) error {
	if sourceCode == nil {
		return fmt.Errorf("%s is required", fieldName)
	}
	if len(*sourceCode) == 0 {
		return fmt.Errorf("%s must not be empty", fieldName)
	}
	if !utf8.ValidString(*sourceCode) {
		return fmt.Errorf("%s must be valid utf-8", fieldName)
	}
	if len(*sourceCode) > MaxSourceCodeBytes {
		return fmt.Errorf("%s exceeds %d bytes", fieldName, MaxSourceCodeBytes)
	}
	return nil
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Builders
// === === === === === === === === === === === === === === === === === === === === === === ===

func newMatchTaskParseError(code string, matchID string, cause error) *MatchTaskParseError {
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	return &MatchTaskParseError{
		Code:    code,
		MatchID: matchID,
		Message: message,
	}
}

func buildMatchTaskMessage(rawMessage rawMatchTaskMessage) MatchTaskMessage {
	return MatchTaskMessage{
		SchemaVersion:     *rawMessage.SchemaVersion,
		MatchID:           *rawMessage.MatchID,
		GameType:          *rawMessage.GameType,
		Seed:              *rawMessage.Seed,
		PlayerOneLanguage: *rawMessage.PlayerOneLanguage,
		PlayerOneCode:     *rawMessage.PlayerOneCode,
		PlayerTwoLanguage: *rawMessage.PlayerTwoLanguage,
		PlayerTwoCode:     *rawMessage.PlayerTwoCode,
	}
}
