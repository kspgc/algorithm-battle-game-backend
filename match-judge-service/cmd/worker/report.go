package main

import (
	"context"
	"encoding/json"
	"fmt"

	"match-judge-service/internal/match"
	"match-judge-service/internal/worker"
)

func executeMatch(
	ctx context.Context,
	runner *match.Runner,
	task worker.MatchTaskMessage,
) (worker.MatchReport, error) {
	replay, runError := runner.RunMatch(ctx, task)
	if runError != nil {
		return worker.MatchReport{}, runError
	}

	report, buildError := buildMatchReport(task, replay)
	if buildError != nil {
		return worker.MatchReport{}, buildError
	}
	return report, nil
}

func buildMatchReport(
	task worker.MatchTaskMessage,
	replay match.Replay,
) (worker.MatchReport, error) {
	encodedReplay, encodeError := json.Marshal(replay)
	if encodeError != nil {
		return worker.MatchReport{}, fmt.Errorf("encode replay frame: %w", encodeError)
	}

	winner := translateWinner(replay.Result.Winner)
	terminationReason := string(replay.Result.Reason)
	firstGame := buildGameOutcome(
		1,
		worker.PlayerSideOne,
		winner,
		terminationReason,
		encodedReplay,
		replay.PlayerOneStderr,
		replay.PlayerTwoStderr,
	)
	secondGame := buildGameOutcome(
		2,
		worker.PlayerSideTwo,
		winner,
		terminationReason,
		encodedReplay,
		replay.PlayerOneStderr,
		replay.PlayerTwoStderr,
	)

	playerOneTotalScore := firstGame.PlayerOneScore + secondGame.PlayerOneScore
	playerTwoTotalScore := firstGame.PlayerTwoScore + secondGame.PlayerTwoScore

	return worker.MatchReport{
		MatchID:             task.MatchID,
		Seed:                task.Seed,
		Winner:              totalWinner(playerOneTotalScore, playerTwoTotalScore),
		PlayerOneTotalScore: playerOneTotalScore,
		PlayerTwoTotalScore: playerTwoTotalScore,
		Games:               []worker.GameOutcome{firstGame, secondGame},
	}, nil
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Helpers
// === === === === === === === === === === === === === === === === === === === === === === ===

func buildGameOutcome(
	gameNumber int,
	firstMover worker.PlayerSide,
	winner worker.PlayerSide,
	terminationReason string,
	encodedReplay json.RawMessage,
	playerOneStderr string,
	playerTwoStderr string,
) worker.GameOutcome {
	playerOneScore, playerTwoScore := scoreForWinner(winner)
	return worker.GameOutcome{
		GameNumber:        gameNumber,
		FirstMover:        firstMover,
		Winner:            winner,
		PlayerOneScore:    playerOneScore,
		PlayerTwoScore:    playerTwoScore,
		TerminationReason: terminationReason,
		ReplayFrames:      []json.RawMessage{encodedReplay},
		PlayerOneStderr:   playerOneStderr,
		PlayerTwoStderr:   playerTwoStderr,
	}
}

func translateWinner(winner match.Winner) worker.PlayerSide {
	switch winner {
	case match.WinnerBlue:
		return worker.PlayerSideOne
	case match.WinnerRed:
		return worker.PlayerSideTwo
	default:
		return worker.PlayerSideDraw
	}
}

func scoreForWinner(winner worker.PlayerSide) (int, int) {
	switch winner {
	case worker.PlayerSideOne:
		return 1, 0
	case worker.PlayerSideTwo:
		return 0, 1
	default:
		return 0, 0
	}
}

func totalWinner(playerOneTotalScore int, playerTwoTotalScore int) worker.PlayerSide {
	if playerOneTotalScore > playerTwoTotalScore {
		return worker.PlayerSideOne
	}
	if playerTwoTotalScore > playerOneTotalScore {
		return worker.PlayerSideTwo
	}
	return worker.PlayerSideDraw
}
