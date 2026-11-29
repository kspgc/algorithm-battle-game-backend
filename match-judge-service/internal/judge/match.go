package judge

import "encoding/json"

type MatchRequest struct {
	MatchID       string `json:"match_id"`
	GameType      string `json:"game_type"`
	Seed          int64  `json:"seed"`
	PlayerOneCode string `json:"player_one_code"`
	PlayerTwoCode string `json:"player_two_code"`
}

type MatchReport struct {
	MatchID           string            `json:"match_id"`
	Seed              int64             `json:"seed"`
	Winner            PlayerSide        `json:"winner"`
	TerminationReason string            `json:"termination_reason"`
	ReplayFrames      []json.RawMessage `json:"replay_frames"`
	PlayerOneStderr   string            `json:"player_one_stderr,omitempty"`
	PlayerTwoStderr   string            `json:"player_two_stderr,omitempty"`
	SystemError       string            `json:"system_error,omitempty"`
}
