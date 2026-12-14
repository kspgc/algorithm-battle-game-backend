package engine

type BattleContext interface {
	AddCharacter(char Character)
	GetCurrentTurn() int
	IsWalkable(pos Position) bool
	GetCharacterByID(id string) Character
	GetAllCharacters() []Character
	GetCharactersInRange(center Position, radius int) []Character
	RandInt(max int) int
	AddRecord(record BattleRecord)
}
