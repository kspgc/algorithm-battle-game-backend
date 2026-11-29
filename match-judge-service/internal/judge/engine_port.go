package judge

import (
	"context"
	"encoding/json"
)

type PlayerSide string

const (
	PlayerSideOne  PlayerSide = "player_one"
	PlayerSideTwo  PlayerSide = "player_two"
	PlayerSideDraw PlayerSide = "draw"
	PlayerSideNone PlayerSide = ""
)

type PlayerInput struct {
	Payload string
	Error   string
}

type TurnExecutionResult struct {
	NextFirstMoverPayload  string
	NextSecondMoverPayload string
	ReplayFrame            json.RawMessage
	IsGameOver             bool
	Winner                 PlayerSide
	FirstMoverScore        int
	SecondMoverScore       int
	TerminationReason      string
}

type GameEngine interface {
	InitializeMatch(ctx context.Context, seed int64) (
		firstMoverInitialPayload string,
		secondMoverInitialPayload string,
		initialReplayFrame json.RawMessage,
		err error,
	)

	ExecuteTurn(
		ctx context.Context,
		firstMoverInput PlayerInput,
		secondMoverInput PlayerInput,
	) (TurnExecutionResult, error)
}
