package engine

import (
	"encoding/json"
	"fmt"
	"match-judge-service/internal/judge"
)

type Character interface {
	GetID() string
	GetType() string
	GetOwner() judge.PlayerSide
	GetPosition() Position
	GetHP() int
	GetMaxHP() int
	GetSpeed() int
	GetActionsPerTurn() int
	IsAlive() bool

	// 回合生命週期
	OnTurnStart(ctx BattleContext)
	OnTurnEnd(ctx BattleContext)

	// 常見行為與交互
	ExecuteAction(action CharacterAction, ctx BattleContext) error
	TakeDamage(amount int, source Character, ctx BattleContext) (actualDamage int)
	Heal(amount int, source Character, ctx BattleContext) (actualHeal int)
	SetPosition(pos Position)

	// 序列化
	ToPublicState() json.RawMessage
	ToPrivateState() json.RawMessage
}

type CharacterFactory func(id string, owner judge.PlayerSide, pos Position) []Character

// ==============
// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===
// 基礎實現
// ==============

type BaseCharacter struct {
	ID             string           `json:"id"`
	Type           string           `json:"type"`
	Owner          judge.PlayerSide `json:"owner"`
	Position       Position         `json:"position"`
	HP             int              `json:"hp"`
	MaxHP          int              `json:"max_hp"`
	Speed          int              `json:"speed"`
	ActionsPerTurn int              `json:"actions_per_turn"`
}

func NewBaseCharacter(id, charType string, owner judge.PlayerSide, pos Position, maxHP, speed int) *BaseCharacter {
	return &BaseCharacter{
		ID:             id,
		Type:           charType,
		Owner:          owner,
		Position:       pos,
		HP:             maxHP,
		MaxHP:          maxHP,
		Speed:          speed,
		ActionsPerTurn: 1,
	}
}

func (char *BaseCharacter) GetID() string              { return char.ID }
func (char *BaseCharacter) GetType() string            { return char.Type }
func (char *BaseCharacter) GetOwner() judge.PlayerSide { return char.Owner }
func (char *BaseCharacter) GetPosition() Position      { return char.Position }
func (char *BaseCharacter) GetHP() int                 { return char.HP }
func (char *BaseCharacter) GetMaxHP() int              { return char.MaxHP }
func (char *BaseCharacter) GetSpeed() int              { return char.Speed }
func (char *BaseCharacter) IsAlive() bool              { return char.HP > 0 }

func (char *BaseCharacter) GetActionsPerTurn() int {
	if char.ActionsPerTurn <= 0 {
		return 1
	}
	return char.ActionsPerTurn
}

func (char *BaseCharacter) SetPosition(pos Position) {
	char.Position = pos
}

func (char *BaseCharacter) TakeDamage(amount int, source Character, ctx BattleContext) int {
	if !char.canModifyHP(amount) {
		return 0
	}

	actualDamage := min(amount, char.HP)
	char.HP -= actualDamage
	return actualDamage
}

func (char *BaseCharacter) Heal(amount int, source Character, ctx BattleContext) int {
	if !char.canModifyHP(amount) {
		return 0
	}

	missingHP := char.MaxHP - char.HP
	actualHeal := min(amount, missingHP)
	char.HP += actualHeal
	return actualHeal
}

func (char *BaseCharacter) OnTurnStart(ctx BattleContext) {}
func (char *BaseCharacter) OnTurnEnd(ctx BattleContext)   {}

func (char *BaseCharacter) ExecuteAction(action CharacterAction, ctx BattleContext) error {
	if action.Type == ActionIdle {
		return nil
	}
	return fmt.Errorf("character type %s does not support action %s", char.Type, action.Type)
}

func (char *BaseCharacter) ToPublicState() json.RawMessage {
	data, _ := json.Marshal(char)
	return data
}

func (char *BaseCharacter) ToPrivateState() json.RawMessage {
	return char.ToPublicState()
}

// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===

func (char *BaseCharacter) canModifyHP(amount int) bool {
	return amount > 0 && char.IsAlive()
}
