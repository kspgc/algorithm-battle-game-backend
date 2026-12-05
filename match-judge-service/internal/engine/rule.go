package engine

import (
	"encoding/json"
	"match-judge-service/internal/judge"
)

type MatchOutcome struct {
	IsGameOver       bool
	Winner           judge.PlayerSide
	FirstMoverScore  int
	SecondMoverScore int
	Reason           string
}

type GameRule interface {
	SetupMatch(ctx BattleContext, seed int64) error
	ProcessTurn(ctx BattleContext, turn int, p1Input, p2Input judge.PlayerInput) error
	EvaluateOutcome(ctx BattleContext, turn int) MatchOutcome
	BuildPlayerPayload(ctx BattleContext, side judge.PlayerSide) (string, error)
	BuildReplayFrame(ctx BattleContext, turn int, records []BattleRecord) (json.RawMessage, error)
}

type ModularGameEngine interface {
	judge.GameEngine
	GetContext() BattleContext
	GetRule() GameRule
}
