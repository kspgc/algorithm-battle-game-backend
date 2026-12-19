package match

type PlayerSide string

const (
	SideBlue PlayerSide = "b"
	SideRed  PlayerSide = "r"
)

type Winner string

const (
	WinnerBlue Winner = "b"
	WinnerRed  Winner = "r"
	WinnerDraw Winner = "draw"
)

type Direction string

const (
	DirectionUp    Direction = "up"
	DirectionLeft  Direction = "left"
	DirectionDown  Direction = "down"
	DirectionRight Direction = "right"
)

type InitReplay struct {
	First PlayerSide              `json:"first"`
	Unit  map[PlayerSide][]string `json:"unit"`
}

type ActionLog struct {
	Unit   string     `json:"unit"`
	Action string     `json:"action"`
	Direct *Direction `json:"direct"`
}

type MatchResult struct {
	Winner Winner `json:"winner"`
	Reason string `json:"reason"`
}

type Replay struct {
	Init   InitReplay    `json:"init"`
	Log    [][]ActionLog `json:"log"`
	Result MatchResult   `json:"result"`
}
