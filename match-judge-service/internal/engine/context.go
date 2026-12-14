package engine

type BattleContext interface {
	GetCurrentTurn() int
	IsWalkable(pos Position) bool
	GetCharacterByID(id string) Character
	GetAllCharacters() []Character
	GetCharactersInRange(center Position, radius int) []Character
	RandInt(max int) int
	AddRecord(record BattleRecord)
}
