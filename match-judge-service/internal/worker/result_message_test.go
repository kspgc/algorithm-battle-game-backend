package worker

import (
	"reflect"
	"testing"
	"time"

	"match-judge-service/internal/judge"
)

func TestEncodeMatchResult(testingObject *testing.T) {
	fixedTimestamp := time.Date(2026, 12, 15, 12, 0, 5, 0, time.UTC)
	sampleReport := judge.MatchReport{
		MatchID:             "match-1",
		Seed:                42,
		Winner:              judge.PlayerSideOne,
		PlayerOneTotalScore: 2,
		PlayerTwoTotalScore: 1,
		Games:               []judge.GameOutcome{},
	}

	testCases := []struct {
		name            string
		message         MatchResultMessage
		expectedPayload string
	}{
		{
			name: "encodes running with null report and error",
			message: MatchResultMessage{
				SchemaVersion: MatchResultSchemaVersion,
				MatchID:       "match-1",
				Status:        MatchResultStatusRunning,
				Timestamp:     fixedTimestamp,
			},
			expectedPayload: `{"schema_version":1,"match_id":"match-1","status":"running","report":null,"error":null,"timestamp":"2026-12-15T12:00:05Z"}`,
		},
		{
			name: "encodes finished with report and null error",
			message: MatchResultMessage{
				SchemaVersion: MatchResultSchemaVersion,
				MatchID:       "match-1",
				Status:        MatchResultStatusFinished,
				Report:        &sampleReport,
				Timestamp:     fixedTimestamp,
			},
			expectedPayload: `{"schema_version":1,"match_id":"match-1","status":"finished","report":{"match_id":"match-1","seed":42,"winner":"player_one","player_one_total_score":2,"player_two_total_score":1,"games":[]},"error":null,"timestamp":"2026-12-15T12:00:05Z"}`,
		},
		{
			name: "encodes failed with null report and error detail",
			message: MatchResultMessage{
				SchemaVersion: MatchResultSchemaVersion,
				MatchID:       "match-1",
				Status:        MatchResultStatusFailed,
				Error: &MatchResultError{
					Code:    MatchResultErrorCodeInternalError,
					Message: "boom",
				},
				Timestamp: fixedTimestamp,
			},
			expectedPayload: `{"schema_version":1,"match_id":"match-1","status":"failed","report":null,"error":{"code":"internal_error","message":"boom"},"timestamp":"2026-12-15T12:00:05Z"}`,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			encodedPayload, encodeError := EncodeMatchResult(testCase.message)

			assertNoError(testingObject, encodeError)
			assertStringEquals(testingObject, testCase.expectedPayload, string(encodedPayload))
		})
	}
}

func TestMatchResultConstructors(testingObject *testing.T) {
	sampleReport := judge.MatchReport{
		MatchID:             "match-1",
		Seed:                42,
		Winner:              judge.PlayerSideDraw,
		PlayerOneTotalScore: 1,
		PlayerTwoTotalScore: 1,
		Games:               []judge.GameOutcome{},
	}

	testCases := []struct {
		name                 string
		buildMessage         func() MatchResultMessage
		expectedStatus       MatchResultStatus
		expectedReport       *judge.MatchReport
		expectedErrorCode    string
		expectedErrorMessage string
	}{
		{
			name:           "builds running message without payloads",
			buildMessage:   func() MatchResultMessage { return NewRunningMatchResult("match-1") },
			expectedStatus: MatchResultStatusRunning,
		},
		{
			name:           "builds finished message with report copy",
			buildMessage:   func() MatchResultMessage { return NewFinishedMatchResult("match-1", sampleReport) },
			expectedStatus: MatchResultStatusFinished,
			expectedReport: &sampleReport,
		},
		{
			name: "builds failed message with error detail",
			buildMessage: func() MatchResultMessage {
				return NewFailedMatchResult("match-1", MatchResultErrorCodeEngineError, "engine failed")
			},
			expectedStatus:       MatchResultStatusFailed,
			expectedErrorCode:    MatchResultErrorCodeEngineError,
			expectedErrorMessage: "engine failed",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			actualMessage := testCase.buildMessage()

			assertStringEquals(testingObject, "match-1", actualMessage.MatchID)
			assertIntegerEquals(testingObject, MatchResultSchemaVersion, actualMessage.SchemaVersion)
			assertStringEquals(testingObject, string(testCase.expectedStatus), string(actualMessage.Status))
			assertBooleanEquals(testingObject, true, actualMessage.Timestamp.Location() == time.UTC)
			assertBooleanEquals(testingObject, false, actualMessage.Timestamp.IsZero())
			assertMatchResultReport(testingObject, testCase.expectedReport, actualMessage.Report)
			assertMatchResultError(testingObject, testCase.expectedErrorCode, testCase.expectedErrorMessage, actualMessage.Error)
		})
	}
}

func assertMatchResultReport(testingObject *testing.T, expectedReport *judge.MatchReport, actualReport *judge.MatchReport) {
	if expectedReport == nil {
		if actualReport != nil {
			testingObject.Fatalf("expected nil report, got %+v", actualReport)
		}
		return
	}
	if actualReport == nil {
		testingObject.Fatalf("expected report %+v, got nil", expectedReport)
	}
	if !reflect.DeepEqual(*expectedReport, *actualReport) {
		testingObject.Fatalf("expected report %+v, got %+v", *expectedReport, *actualReport)
	}
}

func assertMatchResultError(testingObject *testing.T, expectedCode string, expectedMessage string, actualError *MatchResultError) {
	if expectedCode == "" {
		if actualError != nil {
			testingObject.Fatalf("expected nil error, got %+v", actualError)
		}
		return
	}
	if actualError == nil {
		testingObject.Fatalf("expected error %s, got nil", expectedCode)
	}
	assertStringEquals(testingObject, expectedCode, actualError.Code)
	assertStringEquals(testingObject, expectedMessage, actualError.Message)
}

func assertIntegerEquals(testingObject *testing.T, expectedValue int, actualValue int) {
	if expectedValue != actualValue {
		testingObject.Fatalf("expected %d, got %d", expectedValue, actualValue)
	}
}
