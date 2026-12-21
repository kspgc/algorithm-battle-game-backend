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
	// 第 1 局玩家一先手（藍方），第 2 局玩家二先手（藍方）
	firstReplay, runError := runner.RunGame(ctx, task, worker.PlayerSideOne)
	if runError != nil {
		return worker.MatchReport{}, runError
	}
	secondReplay, runError := runner.RunGame(ctx, task, worker.PlayerSideTwo)
	if runError != nil {
		return worker.MatchReport{}, runError
	}

	report, buildError := buildMatchReport(task, []match.Replay{firstReplay, secondReplay})
	if buildError != nil {
		return worker.MatchReport{}, buildError
	}
	return report, nil
}

func buildMatchReport(
	task worker.MatchTaskMessage,
	replays []match.Replay,
) (worker.MatchReport, error) {
	if len(replays) != 2 {
		return worker.MatchReport{}, fmt.Errorf("expected 2 replays, got %d", len(replays))
	}

	games := make([]worker.GameOutcome, 0, len(replays))
	for index, replay := range replays {
		gameNumber := index + 1
		firstMover := worker.PlayerSideOne
		if gameNumber == 2 {
			firstMover = worker.PlayerSideTwo
		}

		game, buildError := buildGameOutcome(gameNumber, firstMover, replay)
		if buildError != nil {
			return worker.MatchReport{}, buildError
		}
		games = append(games, game)
	}

	playerOneTotalScore := games[0].PlayerOneScore + games[1].PlayerOneScore
	playerTwoTotalScore := games[0].PlayerTwoScore + games[1].PlayerTwoScore

	return worker.MatchReport{
		MatchID:             task.MatchID,
		Seed:                task.Seed,
		Winner:              totalWinner(playerOneTotalScore, playerTwoTotalScore),
		PlayerOneTotalScore: playerOneTotalScore,
		PlayerTwoTotalScore: playerTwoTotalScore,
		Games:               games,
	}, nil
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Helpers
// === === === === === === === === === === === === === === === === === === === === === === ===

func buildGameOutcome(
	gameNumber int,
	firstMover worker.PlayerSide,
	replay match.Replay,
) (worker.GameOutcome, error) {
	encodedReplay, encodeError := json.Marshal(replay)
	if encodeError != nil {
		return worker.GameOutcome{}, fmt.Errorf("encode replay frame: %w", encodeError)
	}

	winner := translateWinner(replay.Result.Winner, firstMover)
	playerOneScore, playerTwoScore := scoreForWinner(winner)

	return worker.GameOutcome{
		GameNumber:        gameNumber,
		FirstMover:        firstMover,
		Winner:            winner,
		PlayerOneScore:    playerOneScore,
		PlayerTwoScore:    playerTwoScore,
		TerminationReason: string(replay.Result.Reason),
		ReplayFrames:      []json.RawMessage{encodedReplay},
		PlayerOneStderr:   replay.PlayerOneStderr,
		PlayerTwoStderr:   replay.PlayerTwoStderr,
	}, nil
}

// translateWinner 將棋盤陣營勝者換算為玩家身分；每局先手玩家即為藍方
func translateWinner(winner match.Winner, firstMover worker.PlayerSide) worker.PlayerSide {
	switch winner {
	case match.WinnerBlue:
		return firstMover
	case match.WinnerRed:
		return oppositePlayer(firstMover)
	default:
		return worker.PlayerSideDraw
	}
}

func oppositePlayer(player worker.PlayerSide) worker.PlayerSide {
	if player == worker.PlayerSideOne {
		return worker.PlayerSideTwo
	}
	return worker.PlayerSideOne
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
