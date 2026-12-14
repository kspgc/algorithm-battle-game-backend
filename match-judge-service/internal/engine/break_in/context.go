package basic

import (
	"math/rand"

	"match-judge-service/internal/engine"
	"match-judge-service/internal/judge"
)

type GameContext struct {
	// ===== 回合資訊 =====

	Turn int

	// ===== 角色資料 =====

	Characters map[string]engine.Character

	// ===== 當回合事件紀錄 =====

	Records []engine.BattleRecord

	// ===== 隨機數產生器 =====

	RNG *rand.Rand

	// ===== 遊戲結束資訊 =====

	IsGameOver bool
	Winner     judge.PlayerSide
}

// 建立新的遊戲 Context
func NewGameContext(
	seed int64,
) *GameContext {
	return &GameContext{
		Turn:       0,
		Characters: make(map[string]engine.Character),
		Records:    make([]engine.BattleRecord, 0),
		RNG:        rand.New(rand.NewSource(seed)),
		IsGameOver: false,
		Winner:     judge.PlayerSideNone,
	}
}

// ========================================
// 角色管理
// ========================================

// 新增角色
func (c *GameContext) AddCharacter(char engine.Character) {
	c.Characters[char.GetID()] = char
}

// 移除角色
func (c *GameContext) RemoveCharacter(id string) {
	delete(c.Characters, id)
}

// 取得指定角色
func (c *GameContext) GetCharacterByID(id string) engine.Character {
	return c.Characters[id]
}

// 取得所有角色
func (c *GameContext) GetAllCharacters() []engine.Character {
	result := make([]engine.Character, 0, len(c.Characters))

	for _, char := range c.Characters {
		result = append(result, char)
	}

	return result
}

// ========================================
// 棋盤管理
// ========================================

// 判斷座標是否在棋盤範圍內
func (c *GameContext) IsInsideBoard(pos engine.Position) bool {
	if pos.X < 0 || pos.Y < 0 || pos.X >= 13 || pos.Y >= 7 {
		return false
	} else if (pos.X == 0 || pos.X == 12) &&
		(pos.Y == 1 || pos.Y == 2 || pos.Y == 5 || pos.Y == 6) {
		return false
	}

	return true
}

// 判斷位置是否可以通行
func (c *GameContext) IsWalkable(pos engine.Position) bool {
	if !c.IsInsideBoard(pos) {
		return false
	}

	for _, char := range c.Characters {
		if !char.IsAlive() {
			continue
		}

		if char.GetPosition() == pos {
			return false
		}
	}

	return true
}

// 取得指定範圍內的角色
func (c *GameContext) GetCharactersInRange(
	center engine.Position,
	radius int,
) []engine.Character {
	result := make([]engine.Character, 0)

	for _, char := range c.Characters {
		if !char.IsAlive() {
			continue
		}

		pos := char.GetPosition()

		dx := pos.X - center.X
		dy := pos.Y - center.Y

		if dx*dx+dy*dy <= radius*radius {
			result = append(result, char)
		}
	}

	return result
}

// ========================================
// 回合管理
// ========================================

// 進入下一回合
func (c *GameContext) NextTurn() {
	c.Turn++
}

// ========================================
// 隨機數管理
// ========================================

// 取得 [0, max) 的隨機整數
func (c *GameContext) RandInt(max int) int {
	if max <= 0 {
		return 0
	}

	return c.RNG.Intn(max)
}

// ========================================
// 事件紀錄
// ========================================

// 新增事件
func (c *GameContext) AddRecord(record engine.BattleRecord) {
	c.Records = append(c.Records, record)
}

// 取得當回合所有事件
func (c *GameContext) GetRecords() []engine.BattleRecord {
	return c.Records
}

// 清空當回合事件
func (c *GameContext) ClearRecords() {
	c.Records = c.Records[:0]
}

// ========================================
// 遊戲結束
// ========================================

// 設定遊戲結束
func (c *GameContext) SetGameOver(winner judge.PlayerSide) {
	c.IsGameOver = true
	c.Winner = winner
}

// ========================================
// BattleContext Interface
// ========================================

func (c *GameContext) GetCurrentTurn() int {
	return c.Turn
}

// 編譯期檢查：確保 GameContext 實作 BattleContext
var _ engine.BattleContext = (*GameContext)(nil)
