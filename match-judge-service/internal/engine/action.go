package engine

import "encoding/json"

type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type ActionType string

const (
	ActionIdle   ActionType = "IDLE"
	ActionMove   ActionType = "MOVE"
	ActionAttack ActionType = "ATTACK"
	ActionSkill  ActionType = "SKILL"
)

type CharacterAction struct {
	CharacterID string          `json:"character_id"`
	Type        ActionType      `json:"type"`
	TargetPos   *Position       `json:"target_pos,omitempty"`
	TargetID    string          `json:"target_id,omitempty"`
	Extra       json.RawMessage `json:"extra,omitempty"`
}

type BattleRecord struct {
	Turn     int             `json:"turn"`
	Type     string          `json:"type"`
	SourceID string          `json:"source_id"`
	TargetID string          `json:"target_id,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}
