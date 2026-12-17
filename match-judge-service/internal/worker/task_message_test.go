package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type matchTaskParseTestCase struct {
	name                  string
	rawTask               string
	expectedMessage       MatchTaskMessage
	expectedErrorCode     string
	expectedMatchID       string
	expectedErrorFragment string
}

func TestParseMatchTask(testingObject *testing.T) {
	validMessage := MatchTaskMessage{
		SchemaVersion:     1,
		MatchID:           "match-1",
		GameType:          "tactics",
		Seed:              812736451,
		PlayerOneLanguage: "python",
		PlayerOneCode:     "print('one')",
		PlayerTwoLanguage: "javascript",
		PlayerTwoCode:     "console.log('two')",
	}

	testCases := []matchTaskParseTestCase{
		{
			name:            "parses a complete task and ignores unknown fields",
			rawTask:         buildRawMatchTask(validMessage, map[string]any{"future_field": true}, nil),
			expectedMessage: validMessage,
		},
		{
			name:            "accepts a zero seed when the field is present",
			rawTask:         buildRawMatchTask(withSeed(validMessage, 0), nil, nil),
			expectedMessage: withSeed(validMessage, 0),
		},
		{
			name:                  "classifies malformed json as dead letter",
			rawTask:               "{not-json",
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "decode task json",
		},
		{
			name:                  "classifies top level array as dead letter",
			rawTask:               "[]",
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "decode task json",
		},
		{
			name:                  "classifies null payload as dead letter",
			rawTask:               "null",
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "task payload must be a json object",
		},
		{
			name:                  "classifies missing match id as dead letter",
			rawTask:               buildRawMatchTask(validMessage, nil, []string{"match_id"}),
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "match_id is required",
		},
		{
			name:                  "classifies non string match id as dead letter",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"match_id": 123}, nil),
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "match_id must be a string",
		},
		{
			name:                  "classifies empty match id as dead letter",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"match_id": "   "}, nil),
			expectedErrorCode:     MatchTaskErrorCodeDeadLetter,
			expectedErrorFragment: "match_id must not be empty",
		},
		{
			name:                  "rejects missing schema version with match id",
			rawTask:               buildRawMatchTask(validMessage, nil, []string{"schema_version"}),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "schema_version is required",
		},
		{
			name:                  "rejects unsupported schema version",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"schema_version": 2}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "unsupported schema_version: 2",
		},
		{
			name:                  "rejects wrong schema version type",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"schema_version": "1"}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "decode task fields",
		},
		{
			name:                  "rejects missing game type",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"game_type": "   "}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "game_type is required",
		},
		{
			name:                  "rejects missing seed",
			rawTask:               buildRawMatchTask(validMessage, nil, []string{"seed"}),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "seed is required",
		},
		{
			name:                  "rejects non integer seed",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"seed": 1.5}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "decode task fields",
		},
		{
			name:                  "rejects missing player one language",
			rawTask:               buildRawMatchTask(validMessage, nil, []string{"player_one_language"}),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "player_one_language is required",
		},
		{
			name:                  "rejects blank player two language",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"player_two_language": "  "}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "player_two_language must not be empty",
		},
		{
			name:                  "rejects missing player one code",
			rawTask:               buildRawMatchTask(validMessage, nil, []string{"player_one_code"}),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "player_one_code is required",
		},
		{
			name:                  "rejects empty player one code",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"player_one_code": ""}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: "player_one_code must not be empty",
		},
		{
			name:                  "rejects oversized player two code",
			rawTask:               buildRawMatchTask(validMessage, map[string]any{"player_two_code": strings.Repeat("a", MaxSourceCodeBytes+1)}, nil),
			expectedErrorCode:     MatchTaskErrorCodeInvalidTask,
			expectedMatchID:       "match-1",
			expectedErrorFragment: fmt.Sprintf("player_two_code exceeds %d bytes", MaxSourceCodeBytes),
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			actualMessage, parseError := ParseMatchTask(testCase.rawTask)

			if testCase.expectedErrorCode == "" {
				if parseError != nil {
					testingObject.Fatalf("expected no parse error, got %v", parseError)
				}
				assertMatchTaskMessageEquals(testingObject, testCase.expectedMessage, actualMessage)
				return
			}

			assertMatchTaskParseError(testingObject, testCase, parseError)
			assertMatchTaskMessageEquals(testingObject, MatchTaskMessage{}, actualMessage)
		})
	}
}

func assertMatchTaskParseError(
	testingObject *testing.T,
	testCase matchTaskParseTestCase,
	actualError *MatchTaskParseError,
) {
	if actualError == nil {
		testingObject.Fatalf("expected parse error %s, got nil", testCase.expectedErrorCode)
	}
	assertStringEquals(testingObject, testCase.expectedErrorCode, actualError.Code)
	assertStringEquals(testingObject, testCase.expectedMatchID, actualError.MatchID)
	if !strings.Contains(actualError.Message, testCase.expectedErrorFragment) {
		testingObject.Fatalf("expected error message containing %q, got %q", testCase.expectedErrorFragment, actualError.Message)
	}
	if actualError.Error() == "" {
		testingObject.Fatalf("expected non-empty error text")
	}
}

func assertMatchTaskMessageEquals(testingObject *testing.T, expectedMessage MatchTaskMessage, actualMessage MatchTaskMessage) {
	if expectedMessage != actualMessage {
		testingObject.Fatalf("expected %+v, got %+v", expectedMessage, actualMessage)
	}
}

func buildRawMatchTask(message MatchTaskMessage, overrides map[string]any, removedFields []string) string {
	rawFields := map[string]any{
		"schema_version":      message.SchemaVersion,
		"match_id":            message.MatchID,
		"game_type":           message.GameType,
		"seed":                message.Seed,
		"player_one_language": message.PlayerOneLanguage,
		"player_one_code":     message.PlayerOneCode,
		"player_two_language": message.PlayerTwoLanguage,
		"player_two_code":     message.PlayerTwoCode,
	}
	for fieldName, fieldValue := range overrides {
		rawFields[fieldName] = fieldValue
	}
	for _, fieldName := range removedFields {
		delete(rawFields, fieldName)
	}

	encodedFields, encodeError := json.Marshal(rawFields)
	if encodeError != nil {
		panic(encodeError)
	}
	return string(encodedFields)
}

func withSeed(message MatchTaskMessage, seed int64) MatchTaskMessage {
	message.Seed = seed
	return message
}
