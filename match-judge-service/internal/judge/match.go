package judge

import "encoding/json"

type MatchRequest struct {
	MatchID           string `json:"match_id"`
	GameType          string `json:"game_type"`
	Seed              int64  `json:"seed"`
	PlayerOneLanguage string `json:"player_one_language"`
	PlayerOneCode     string `json:"player_one_code"`
	PlayerTwoLanguage string `json:"player_two_language"`
	PlayerTwoCode     string `json:"player_two_code"`
}

type GameOutcome struct {
	GameNumber        int               `json:"game_number"`
	FirstMover        PlayerSide        `json:"first_mover"`
	Winner            PlayerSide        `json:"winner"`
	PlayerOneScore    int               `json:"player_one_score"`
	PlayerTwoScore    int               `json:"player_two_score"`
	TerminationReason string            `json:"termination_reason"`
	ReplayFrames      []json.RawMessage `json:"replay_frames"`
	PlayerOneStderr   string            `json:"player_one_stderr,omitempty"`
	PlayerTwoStderr   string            `json:"player_two_stderr,omitempty"`
}

type MatchReport struct {
	MatchID             string        `json:"match_id"`
	Seed                int64         `json:"seed"`
	Winner              PlayerSide    `json:"winner,omitempty"`
	PlayerOneTotalScore int           `json:"player_one_total_score"`
	PlayerTwoTotalScore int           `json:"player_two_total_score"`
	Games               []GameOutcome `json:"games"`
	SystemError         string        `json:"system_error,omitempty"`
}
