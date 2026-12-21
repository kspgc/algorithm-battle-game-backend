package main

import (
	"encoding/json"
	"testing"

	"match-judge-service/internal/match"
	"match-judge-service/internal/worker"
)

func TestBuildMatchReportUsesEachGameIndependently(testingObject *testing.T) {
	task := worker.MatchTaskMessage{
		MatchID: "match-1",
		Seed:    42,
	}
	moveDirection := match.DirectionRight
	firstReplay := match.Replay{
		Init: match.InitReplay{
			Unit: map[match.PlayerSide][]string{
				match.SideBlue: {"th", "tw", "la"},
				match.SideRed:  {"ta", "pu", "ma"},
			},
		},
		Log: [][]match.ActionLog{{
			{Unit: "th_b", Action: match.ActionMove, Direct: &moveDirection},
		}},
		Result: match.MatchResult{
			Winner: match.WinnerBlue,
			Reason: match.EndReasonNormal,
		},
		PlayerOneStderr: "game 1 player one log",
		PlayerTwoStderr: "game 1 player two log",
	}
	secondReplay := match.Replay{
		Init: match.InitReplay{
			Unit: map[match.PlayerSide][]string{
				match.SideBlue: {"la", "pu", "ma"},
				match.SideRed:  {"th", "tw", "ta"},
			},
		},
		Log: [][]match.ActionLog{},
		Result: match.MatchResult{
			Winner: match.WinnerRed,
			Reason: match.EndReasonTurnLimit,
		},
		PlayerOneStderr: "game 2 player one log",
		PlayerTwoStderr: "game 2 player two log",
	}

	report, buildError := buildMatchReport(task, []match.Replay{firstReplay, secondReplay})
	if buildError != nil {
		testingObject.Fatalf("build report failed: %v", buildError)
	}
	if len(report.Games) != 2 {
		testingObject.Fatalf("expected 2 games, got %d", len(report.Games))
	}

	firstGame := report.Games[0]
	if firstGame.GameNumber != 1 || firstGame.FirstMover != worker.PlayerSideOne {
		testingObject.Fatalf("unexpected game 1 identity: %+v", firstGame)
	}
	// 第 1 局藍方（player one）勝
	if firstGame.Winner != worker.PlayerSideOne || firstGame.PlayerOneScore != 1 || firstGame.PlayerTwoScore != 0 {
		testingObject.Fatalf("unexpected game 1 result: %+v", firstGame)
	}
	if firstGame.TerminationReason != string(match.EndReasonNormal) {
		testingObject.Fatalf("unexpected game 1 termination: %q", firstGame.TerminationReason)
	}
	if firstGame.PlayerOneStderr != "game 1 player one log" || firstGame.PlayerTwoStderr != "game 1 player two log" {
		testingObject.Fatalf("unexpected game 1 stderr: %+v", firstGame)
	}

	secondGame := report.Games[1]
	if secondGame.GameNumber != 2 || secondGame.FirstMover != worker.PlayerSideTwo {
		testingObject.Fatalf("unexpected game 2 identity: %+v", secondGame)
	}
	// 第 2 局藍方（player two）先手；紅方（player one）勝
	if secondGame.Winner != worker.PlayerSideOne || secondGame.PlayerOneScore != 1 || secondGame.PlayerTwoScore != 0 {
		testingObject.Fatalf("unexpected game 2 result: %+v", secondGame)
	}
	if secondGame.TerminationReason != string(match.EndReasonTurnLimit) {
		testingObject.Fatalf("unexpected game 2 termination: %q", secondGame.TerminationReason)
	}
	if secondGame.PlayerOneStderr != "game 2 player one log" || secondGame.PlayerTwoStderr != "game 2 player two log" {
		testingObject.Fatalf("unexpected game 2 stderr: %+v", secondGame)
	}

	if report.Winner != worker.PlayerSideOne || report.PlayerOneTotalScore != 2 || report.PlayerTwoTotalScore != 0 {
		testingObject.Fatalf("unexpected match totals: %+v", report)
	}

	var decodedFirst match.Replay
	if decodeError := json.Unmarshal(firstGame.ReplayFrames[0], &decodedFirst); decodeError != nil {
		testingObject.Fatalf("decode game 1 replay failed: %v", decodeError)
	}
	var decodedSecond match.Replay
	if decodeError := json.Unmarshal(secondGame.ReplayFrames[0], &decodedSecond); decodeError != nil {
		testingObject.Fatalf("decode game 2 replay failed: %v", decodeError)
	}
	if decodedFirst.Result.Winner != match.WinnerBlue || decodedSecond.Result.Winner != match.WinnerRed {
		testingObject.Fatalf("expected distinct replay frames, got game1=%+v game2=%+v", decodedFirst.Result, decodedSecond.Result)
	}
}

func TestTranslateWinnerForSecondGame(testingObject *testing.T) {
	// 第 2 局玩家二先手（藍方），因此藍方勝 = 玩家二勝、紅方勝 = 玩家一勝
	if translated := translateWinner(match.WinnerBlue, worker.PlayerSideTwo); translated != worker.PlayerSideTwo {
		testingObject.Fatalf("expected blue winner to map to player two, got %q", translated)
	}
	if translated := translateWinner(match.WinnerRed, worker.PlayerSideTwo); translated != worker.PlayerSideOne {
		testingObject.Fatalf("expected red winner to map to player one, got %q", translated)
	}
	if translated := translateWinner(match.WinnerDraw, worker.PlayerSideTwo); translated != worker.PlayerSideDraw {
		testingObject.Fatalf("expected draw to stay draw, got %q", translated)
	}
}

func TestBuildMatchReportRequiresTwoReplays(testingObject *testing.T) {
	task := worker.MatchTaskMessage{MatchID: "match-1"}
	if _, buildError := buildMatchReport(task, []match.Replay{{}}); buildError == nil {
		testingObject.Fatal("expected error for single replay")
	}
}
