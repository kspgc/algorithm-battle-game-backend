package main

import (
	"testing"

	"match-judge-service/internal/match"
	"match-judge-service/internal/worker"
)

func TestBuildMatchReportCopiesStderrToGames(testingObject *testing.T) {
	task := worker.MatchTaskMessage{
		MatchID: "match-1",
		Seed:    42,
	}
	replay := match.Replay{
		Result: match.MatchResult{
			Winner: match.WinnerBlue,
			Reason: match.EndReasonNormal,
		},
		PlayerOneStderr: "player one log",
		PlayerTwoStderr: "player two log",
	}

	report, buildError := buildMatchReport(task, replay)
	if buildError != nil {
		testingObject.Fatalf("build report failed: %v", buildError)
	}

	for _, game := range report.Games {
		if game.PlayerOneStderr != "player one log" {
			testingObject.Fatalf("unexpected player one stderr on game %d: %q", game.GameNumber, game.PlayerOneStderr)
		}
		if game.PlayerTwoStderr != "player two log" {
			testingObject.Fatalf("unexpected player two stderr on game %d: %q", game.GameNumber, game.PlayerTwoStderr)
		}
	}
}
