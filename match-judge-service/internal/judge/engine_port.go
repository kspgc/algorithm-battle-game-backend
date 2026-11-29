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
	NextPlayerOnePayload string
	NextPlayerTwoPayload string
	ReplayFrame          json.RawMessage
	IsGameOver           bool
	Winner               PlayerSide
	TerminationReason    string
}

type GameEngine interface {
	InitializeMatch(ctx context.Context, seed int64) (
		playerOneInitialPayload string,
		playerTwoInitialPayload string,
		initialReplayFrame json.RawMessage,
		err error,
	)

	ExecuteTurn(
		ctx context.Context,
		playerOneInput PlayerInput,
		playerTwoInput PlayerInput,
	) (TurnExecutionResult, error)
}
