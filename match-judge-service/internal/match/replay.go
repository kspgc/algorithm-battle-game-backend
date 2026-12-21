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

type EndReason string

const (
	EndReasonNormal    EndReason = "normal"
	EndReasonTurnLimit EndReason = "turn_limit"
)

const (
	ActionMove      = "move"
	ActionAttack    = "attack"
	ActionPass      = "pass"
	ActionPush      = "push"
	ActionPull      = "pull"
	ActionExplosion = "explosion"
	EventHurt       = "hurt"
	EventDie        = "die"
	EventExplode    = "explode"
	EventCancel     = "cancel"
)

func formatReplayUnit(side PlayerSide, name string) string {
	return name + "_" + string(side)
}

func directionPtr(dir Direction) *Direction {
	copyDir := dir
	return &copyDir
}

func positionPtr(pos Position) *Position {
	copyPos := pos
	return &copyPos
}

type InitReplay struct {
	Unit map[PlayerSide][]string `json:"unit"`
}

type ActionLog struct {
	Unit   string     `json:"unit"`
	Action string     `json:"action"`
	Direct *Direction `json:"direct"`
	Pos    *Position  `json:"pos,omitempty"`
}

type MatchResult struct {
	Winner Winner    `json:"winner"`
	Reason EndReason `json:"reason"`
}

type Replay struct {
	Init            InitReplay    `json:"init"`
	Log             [][]ActionLog `json:"log"`
	Result          MatchResult   `json:"result"`
	PlayerOneStderr string        `json:"-"`
	PlayerTwoStderr string        `json:"-"`
}
