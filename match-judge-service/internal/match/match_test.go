package match

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"match-judge-service/internal/bot"
	"match-judge-service/internal/worker"
)

type mockProcess struct {
	responses []string
	err       error
	index     int
	sent      []string
	stderr    string
}

func (m *mockProcess) SendLine(payload string) error {
	m.sent = append(m.sent, payload)
	return nil
}

func (m *mockProcess) ReadLine(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if m.err != nil {
		return "", m.err
	}
	if m.index >= len(m.responses) {
		return "", errors.New("no more mock responses")
	}
	resp := m.responses[m.index]
	m.index++
	return resp, nil
}

func (m *mockProcess) Stderr() string { return m.stderr }
func (m *mockProcess) Close()         {}

type repeatingMockProcess struct {
	response string
}

func (m *repeatingMockProcess) SendLine(payload string) error { return nil }
func (m *repeatingMockProcess) ReadLine(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return m.response, nil
}
func (m *repeatingMockProcess) Stderr() string { return "" }
func (m *repeatingMockProcess) Close()         {}

func TestIsValidPosition(t *testing.T) {
	validCases := []Position{
		{X: 0, Y: 2}, {X: 0, Y: 3}, {X: 0, Y: 4},
		{X: 12, Y: 2}, {X: 12, Y: 3}, {X: 12, Y: 4},
		{X: 1, Y: 0}, {X: 1, Y: 6}, {X: 11, Y: 0}, {X: 11, Y: 6},
		{X: 6, Y: 3},
	}
	for _, pos := range validCases {
		if !IsValidPosition(pos) {
			t.Errorf("expected position %+v to be valid", pos)
		}
	}

	invalidCases := []Position{
		{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 5}, {X: 0, Y: 6},
		{X: 12, Y: 0}, {X: 12, Y: 1}, {X: 12, Y: 5}, {X: 12, Y: 6},
		{X: -1, Y: 3}, {X: 13, Y: 3}, {X: 5, Y: -1}, {X: 5, Y: 7},
	}
	for _, pos := range invalidCases {
		if IsValidPosition(pos) {
			t.Errorf("expected position %+v to be invalid", pos)
		}
	}
}

func TestParseInitUnits(t *testing.T) {
	units, err := parseInitUnits("th tw la")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(units, ",") != "th,tw,la" {
		t.Fatalf("unexpected units: %v", units)
	}

	badInputs := []string{
		"",
		"th tw",
		"th tw la ta",
		"th xx la",
		"th th la",
	}
	for _, input := range badInputs {
		if _, err := parseInitUnits(input); err == nil {
			t.Errorf("expected error for %q, got nil", input)
		}
	}
}

func TestAddInitialUnitsAndFormatBoards(t *testing.T) {
	state := NewMatchState()
	if err := addInitialUnits(state, SideBlue, []string{"th", "tw", "la"}); err != nil {
		t.Fatalf("add blue failed: %v", err)
	}
	if err := addInitialUnits(state, SideRed, []string{"ta", "tw", "th"}); err != nil {
		t.Fatalf("add red failed: %v", err)
	}

	if len(state.UnitB.Units) != 4 || len(state.UnitR.Units) != 4 {
		t.Fatalf("expected 4 units each, got blue=%d red=%d", len(state.UnitB.Units), len(state.UnitR.Units))
	}
	if _, hasTw := state.UnitB.Units["tw"]; hasTw {
		t.Fatalf("expected blue tw to be split into tw0/tw1")
	}

	blueBoard := state.FormatBoard()
	if blueBoard[0][0] != "#" {
		t.Errorf("expected empty corner '#', got %q", blueBoard[0][0])
	}
	if blueBoard[2][0] != "th_b_3" || blueBoard[3][0] != "tw1_b_3" || blueBoard[3][1] != "tw0_b_3" || blueBoard[4][0] != "la_b_3" {
		t.Errorf("unexpected blue spawn formatting on blue board")
	}
	if blueBoard[4][12] != "ta_r_3" || blueBoard[3][12] != "tw1_r_3" || blueBoard[3][11] != "tw0_r_3" || blueBoard[2][12] != "th_r_3" {
		t.Errorf("unexpected red spawn formatting on blue board")
	}

	redBoard := state.FormatRotatedBoard()
	if redBoard[2][0] != "ta_r_3" || redBoard[3][0] != "tw1_r_3" || redBoard[3][1] != "tw0_r_3" || redBoard[4][0] != "th_r_3" {
		t.Errorf("unexpected red spawn formatting on rotated board")
	}
	if redBoard[4][12] != "th_b_3" || redBoard[3][12] != "tw1_b_3" || redBoard[3][11] != "tw0_b_3" || redBoard[2][12] != "la_b_3" {
		t.Errorf("unexpected blue spawn formatting on rotated board")
	}
}

func TestNormalizeDirectionForSide(t *testing.T) {
	if NormalizeDirectionForSide(SideBlue, DirectionUp) != DirectionUp {
		t.Errorf("blue direction should not be inverted")
	}
	if NormalizeDirectionForSide(SideRed, DirectionUp) != DirectionDown ||
		NormalizeDirectionForSide(SideRed, DirectionDown) != DirectionUp ||
		NormalizeDirectionForSide(SideRed, DirectionLeft) != DirectionRight ||
		NormalizeDirectionForSide(SideRed, DirectionRight) != DirectionLeft {
		t.Errorf("red directions should be inverted")
	}
}

func TestResolveAction(t *testing.T) {
	if GetUnitMaxActions("th") != 2 {
		t.Errorf("expected th max actions 2")
	}
	if _, err := ResolveAction("th", ActionMove); err != nil {
		t.Errorf("th should allow move: %v", err)
	}
	if _, err := ResolveAction("th", ActionPass); err != nil {
		t.Errorf("th should allow pass: %v", err)
	}
	if _, err := ResolveAction("th", ActionAttack); err == nil {
		t.Errorf("th should disallow attack")
	}
	if _, err := ResolveAction("tw0", ActionPass); err != nil {
		t.Errorf("tw0 should allow pass: %v", err)
	}
	if _, err := ResolveAction("tw0", ActionAttack); err != nil {
		t.Errorf("tw0 should allow attack: %v", err)
	}
	if _, err := ResolveAction("tw0", ActionPush); err == nil {
		t.Errorf("tw0 should disallow push")
	}
	if _, err := ResolveAction("ta", ActionPush); err != nil {
		t.Errorf("ta should allow push: %v", err)
	}
}

func TestDefaultMoveAndAttack(t *testing.T) {
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "th", Position{X: 0, Y: 2}, 3)
	_ = state.AddUnit(SideBlue, "tw1", Position{X: 0, Y: 3}, 3)
	_ = state.AddUnit(SideBlue, "tw0", Position{X: 1, Y: 3}, 3)
	_ = state.AddUnit(SideRed, "ta", Position{X: 2, Y: 3}, 1)

	// 非法移動到挖空角落 -> 不執行
	events := make([]ActionLog, 0)
	_ = defaultMove(ActionContext{State: state, Side: SideBlue, Unit: "th", Args: []string{"up"}, Events: &events})
	if len(events) != 0 || state.UnitB.Units["th"].Pos != (Position{X: 0, Y: 2}) {
		t.Fatalf("expected illegal move to corner to be no-op")
	}

	// 合法移動
	events = nil
	_ = defaultMove(ActionContext{State: state, Side: SideBlue, Unit: "th", Args: []string{"right"}, Events: &events})
	if len(events) != 1 || events[0].Action != ActionMove || state.UnitB.Units["th"].Pos != (Position{X: 1, Y: 2}) {
		t.Fatalf("unexpected move result: events=%+v pos=%+v", events, state.UnitB.Units["th"].Pos)
	}

	// pass：不執行任何移動與事件；帶額外參數回傳錯誤
	events = nil
	if err := defaultPass(ActionContext{State: state, Side: SideBlue, Unit: "th", Args: nil, Events: &events}); err != nil {
		t.Fatalf("unexpected pass error: %v", err)
	}
	if len(events) != 0 || state.UnitB.Units["th"].Pos != (Position{X: 1, Y: 2}) {
		t.Fatalf("expected pass to be no-op")
	}
	if err := defaultPass(ActionContext{State: state, Side: SideBlue, Unit: "th", Args: []string{"up"}, Events: &events}); err == nil {
		t.Fatalf("expected error when pass has extra args")
	}

	// 攻擊友軍 -> 扣血 + hurt
	events = nil
	_ = defaultAttack(ActionContext{State: state, Side: SideBlue, Unit: "tw1", Args: []string{"right"}, Events: &events})
	if state.UnitB.Units["tw0"].Health != 2 {
		t.Fatalf("expected ally tw0 hp 2, got %d", state.UnitB.Units["tw0"].Health)
	}
	if len(events) != 2 || events[0].Action != ActionAttack || events[1].Action != EventHurt || events[1].Unit != "tw0_b" {
		t.Fatalf("unexpected ally hurt events: %+v", events)
	}

	// 擊殺敵軍 -> 只送 attack + die（不送 hurt），且清空棋盤格
	events = nil
	_ = defaultAttack(ActionContext{State: state, Side: SideBlue, Unit: "tw0", Args: []string{"right"}, Events: &events})
	if state.Board[3][2] != (UnitID{}) {
		t.Fatalf("expected dead unit cell to be cleared")
	}
	if len(events) != 2 || events[0].Action != ActionAttack || events[1].Action != EventDie || events[1].Unit != "ta_r" {
		t.Fatalf("unexpected kill events: %+v", events)
	}
}

func TestLaCrossAttack(t *testing.T) {
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "la", Position{X: 5, Y: 5}, 3)
	_ = state.AddUnit(SideRed, "th", Position{X: 5, Y: 4}, 1)  // center -> die
	_ = state.AddUnit(SideRed, "tw0", Position{X: 5, Y: 3}, 3) // front -> hurt
	_ = state.AddUnit(SideBlue, "ta", Position{X: 4, Y: 4}, 2) // left ally -> hurt
	_ = state.AddUnit(SideRed, "tw1", Position{X: 6, Y: 4}, 3) // right -> hurt
	_ = state.AddUnit(SideRed, "la", Position{X: 4, Y: 3}, 3)  // diagonal -> safe

	events := make([]ActionLog, 0)
	_ = laAttack(ActionContext{State: state, Side: SideBlue, Unit: "la", Args: []string{"up"}, Events: &events})

	if len(events) != 5 {
		t.Fatalf("expected 5 events (1 attack + 4 hits), got %d: %+v", len(events), events)
	}
	if state.Board[4][5] != (UnitID{}) {
		t.Fatalf("expected center killed unit cell cleared")
	}
	if state.UnitR.Units["la"].Health != 3 {
		t.Fatalf("diagonal unit should not be hit")
	}
	if state.UnitB.Units["ta"].Health != 1 {
		t.Fatalf("ally ta should take 1 damage")
	}
}

func TestTaPush(t *testing.T) {
	// 無阻擋：拆成兩個 tick
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "ta", Position{X: 2, Y: 3}, 3)
	_ = state.AddUnit(SideRed, "tw0", Position{X: 3, Y: 3}, 3)

	events := make([]ActionLog, 0)
	extraTicks := make([][]ActionLog, 0)
	_ = taPush(ActionContext{State: state, Side: SideBlue, Unit: "ta", Args: []string{"right"}, Events: &events, ExtraTicks: &extraTicks})

	if state.UnitR.Units["tw0"].Pos != (Position{X: 5, Y: 3}) {
		t.Fatalf("expected tw0 pushed to (5,3), got %+v", state.UnitR.Units["tw0"].Pos)
	}
	if len(events) != 2 || events[0].Action != ActionPush || events[1].Action != ActionMove {
		t.Fatalf("unexpected tick 1 events: %+v", events)
	}
	if len(extraTicks) != 1 || len(extraTicks[0]) != 1 || extraTicks[0][0].Action != ActionMove {
		t.Fatalf("unexpected tick 2 events: %+v", extraTicks)
	}

	// 第二格被擋住：只推一格，不產生第二個 tick
	state2 := NewMatchState()
	_ = state2.AddUnit(SideBlue, "ta", Position{X: 2, Y: 3}, 3)
	_ = state2.AddUnit(SideRed, "tw0", Position{X: 3, Y: 3}, 3)
	_ = state2.AddUnit(SideRed, "th", Position{X: 5, Y: 3}, 3)

	events = nil
	extraTicks = nil
	_ = taPush(ActionContext{State: state2, Side: SideBlue, Unit: "ta", Args: []string{"right"}, Events: &events, ExtraTicks: &extraTicks})
	if state2.UnitR.Units["tw0"].Pos != (Position{X: 4, Y: 3}) {
		t.Fatalf("expected tw0 stopped at (4,3), got %+v", state2.UnitR.Units["tw0"].Pos)
	}
	if len(extraTicks) != 0 {
		t.Fatalf("expected no extra tick when second cell blocked, got %+v", extraTicks)
	}

	// 第一格就撞牆：完全不執行
	state3 := NewMatchState()
	_ = state3.AddUnit(SideBlue, "ta", Position{X: 1, Y: 2}, 3)
	_ = state3.AddUnit(SideRed, "tw0", Position{X: 0, Y: 2}, 3)

	events = nil
	extraTicks = nil
	_ = taPush(ActionContext{State: state3, Side: SideBlue, Unit: "ta", Args: []string{"left"}, Events: &events, ExtraTicks: &extraTicks})
	if len(events) != 0 || len(extraTicks) != 0 {
		t.Fatalf("expected blocked first push to be no-op")
	}
}

func TestCaptureClientStderr(testingObject *testing.T) {
	replay := &Replay{}
	playerOne := bot.NewClient(&mockProcess{stderr: "player one log"})
	playerTwo := bot.NewClient(&mockProcess{stderr: "player two log"})

	captureClientStderr(replay, playerOne, playerTwo, true)

	if replay.PlayerOneStderr != "player one log" {
		testingObject.Fatalf("unexpected player one stderr: %q", replay.PlayerOneStderr)
	}
	if replay.PlayerTwoStderr != "player two log" {
		testingObject.Fatalf("unexpected player two stderr: %q", replay.PlayerTwoStderr)
	}
}

func TestAssignmentsForBluePlayerSwapCodeAndLanguage(testingObject *testing.T) {
	task := worker.MatchTaskMessage{
		PlayerOneLanguage: "python",
		PlayerOneCode:     "print('p1')",
		PlayerTwoLanguage: "cpp",
		PlayerTwoCode:     "int main() {}",
	}

	firstGame := assignmentsForBluePlayer(task, worker.PlayerSideOne)
	if firstGame.blueLanguage != "python" || firstGame.redLanguage != "cpp" ||
		firstGame.blueCode != "print('p1')" || firstGame.redCode != "int main() {}" {
		testingObject.Fatalf("unexpected first game assignments: %+v", firstGame)
	}

	secondGame := assignmentsForBluePlayer(task, worker.PlayerSideTwo)
	if secondGame.blueLanguage != "cpp" || secondGame.redLanguage != "python" ||
		secondGame.blueCode != "int main() {}" || secondGame.redCode != "print('p1')" {
		testingObject.Fatalf("unexpected second game assignments: %+v", secondGame)
	}
	if secondGame.blueIsPlayerOne || !firstGame.blueIsPlayerOne {
		testingObject.Fatalf("unexpected blueIsPlayerOne mapping: first=%+v second=%+v", firstGame, secondGame)
	}
}

func TestCaptureClientStderrWithSwappedSides(testingObject *testing.T) {
	replay := &Replay{}
	// 第 2 局：藍方是玩家二、紅方是玩家一
	blueClient := bot.NewClient(&mockProcess{stderr: "player two log"})
	redClient := bot.NewClient(&mockProcess{stderr: "player one log"})

	captureClientStderr(replay, blueClient, redClient, false)

	if replay.PlayerOneStderr != "player one log" {
		testingObject.Fatalf("unexpected player one stderr: %q", replay.PlayerOneStderr)
	}
	if replay.PlayerTwoStderr != "player two log" {
		testingObject.Fatalf("unexpected player two stderr: %q", replay.PlayerTwoStderr)
	}
}

func TestReplayJSONOmitsStderr(testingObject *testing.T) {
	replay := Replay{
		PlayerOneStderr: "player one log",
		PlayerTwoStderr: "player two log",
	}

	encoded, encodeError := json.Marshal(replay)
	if encodeError != nil {
		testingObject.Fatalf("json marshal failed: %v", encodeError)
	}
	if strings.Contains(string(encoded), "stderr") {
		testingObject.Fatalf("expected replay json to omit stderr, got %s", encoded)
	}
}

func TestPuPull(t *testing.T) {
	// 距離 3：拉 2 格到面前，拆成 2 個 tick
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "pu", Position{X: 2, Y: 3}, 3)
	_ = state.AddUnit(SideRed, "th", Position{X: 5, Y: 3}, 3)

	events := make([]ActionLog, 0)
	extraTicks := make([][]ActionLog, 0)
	if err := puPull(ActionContext{State: state, Side: SideBlue, Unit: "pu", Args: []string{"right"}, Events: &events, ExtraTicks: &extraTicks}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state.UnitR.Units["th"].Pos != (Position{X: 3, Y: 3}) {
		t.Fatalf("expected th pulled to (3,3), got %+v", state.UnitR.Units["th"].Pos)
	}
	if len(events) != 2 || events[0].Action != ActionPull || events[1].Action != ActionMove || *events[1].Direct != DirectionLeft {
		t.Fatalf("unexpected pull tick 1: %+v", events)
	}
	if len(extraTicks) != 1 || len(extraTicks[0]) != 1 || extraTicks[0][0].Action != ActionMove {
		t.Fatalf("unexpected pull tick 2: %+v", extraTicks)
	}

	// 距離 2：拉 1 格到面前，只有 1 個 tick
	state2 := NewMatchState()
	_ = state2.AddUnit(SideBlue, "pu", Position{X: 2, Y: 3}, 3)
	_ = state2.AddUnit(SideRed, "th", Position{X: 4, Y: 3}, 3)

	events = nil
	extraTicks = nil
	if err := puPull(ActionContext{State: state2, Side: SideBlue, Unit: "pu", Args: []string{"right"}, Events: &events, ExtraTicks: &extraTicks}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state2.UnitR.Units["th"].Pos != (Position{X: 3, Y: 3}) {
		t.Fatalf("expected th pulled to (3,3), got %+v", state2.UnitR.Units["th"].Pos)
	}
	if len(extraTicks) != 0 {
		t.Fatalf("expected 1 tick for distance-2 pull, got extraTicks=%+v", extraTicks)
	}
}

func TestMaExplosion(t *testing.T) {
	// 正常詠唱 2 回合後引爆 3x3（不分敵我）
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "ma", Position{X: 2, Y: 3}, 3)
	_ = state.AddUnit(SideRed, "th", Position{X: 11, Y: 3}, 1)
	_ = state.AddUnit(SideRed, "tw0", Position{X: 12, Y: 2}, 3)
	_ = state.AddUnit(SideBlue, "tw1", Position{X: 10, Y: 4}, 2)
	replay := &Replay{Log: make([][]ActionLog, 0)}

	// 紅方若施法需翻轉座標：(0, 3) -> 真實 (12, 3)
	redPos, err := ParsePositionArg(SideRed, []string{"0", "3"})
	if err != nil || redPos != (Position{X: 12, Y: 3}) {
		t.Fatalf("unexpected red normalized pos: %+v err=%v", redPos, err)
	}

	p1 := bot.NewClient(&mockProcess{responses: []string{
		"attack up",      // turn 1: tw1
		"explosion 11 3", // turn 1: ma
		"attack up",      // turn 2: tw1（ma 詠唱中不呼叫）
		"attack up",      // turn 3: tw1（ma 倒數歸 0 引爆）
	}})
	p2 := bot.NewClient(&repeatingMockProcess{response: "attack up"})

	// Turn 1: ma 施法（RemainingTurns = 2）
	if finished, err := playSideTurn(context.Background(), SideBlue, p1, state, replay); err != nil || finished {
		t.Fatalf("turn 1 failed: finished=%v err=%v", finished, err)
	}
	if len(replay.Log) != 1 || replay.Log[0][0].Action != ActionExplosion || *replay.Log[0][0].Pos != (Position{X: 11, Y: 3}) {
		t.Fatalf("unexpected cast log: %+v", replay.Log)
	}

	// Turn 2: 倒數 2 -> 1，不呼叫 bot，也不引爆
	if finished, err := playSideTurn(context.Background(), SideBlue, p1, state, replay); err != nil || finished {
		t.Fatalf("turn 2 failed: finished=%v err=%v", finished, err)
	}
	if state.UnitR.Units["th"].Health != 1 {
		t.Fatalf("spell should not detonate on turn 2")
	}

	// Turn 3: 倒數 1 -> 0，引爆 3x3（th 死、tw0 與 tw1 扣 1 血）
	if finished, err := playSideTurn(context.Background(), SideBlue, p1, state, replay); err != nil || finished {
		t.Fatalf("turn 3 failed: finished=%v err=%v", finished, err)
	}
	if state.Board[3][11] != (UnitID{}) {
		t.Fatalf("expected th killed by explosion")
	}
	if state.UnitR.Units["tw0"].Health != 2 || state.UnitB.Units["tw1"].Health != 1 {
		t.Fatalf("unexpected hp after explosion: tw0=%d tw1=%d", state.UnitR.Units["tw0"].Health, state.UnitB.Units["tw1"].Health)
	}
	_ = p2

	// 被移動強制打斷
	cancelState := NewMatchState()
	_ = cancelState.AddUnit(SideBlue, "ma", Position{X: 2, Y: 3}, 3)
	_ = cancelState.AddUnit(SideRed, "ta", Position{X: 1, Y: 3}, 3)
	castEvents := make([]ActionLog, 0)
	_ = maExplosion(ActionContext{State: cancelState, Side: SideBlue, Unit: "ma", Args: []string{"10", "3"}, Events: &castEvents})
	if len(cancelState.PendingSpells) != 1 {
		t.Fatalf("expected pending spell to exist")
	}
	pushEvents := make([]ActionLog, 0)
	extraTicks := make([][]ActionLog, 0)
	_ = taPush(ActionContext{State: cancelState, Side: SideRed, Unit: "ta", Args: []string{"left"}, Events: &pushEvents, ExtraTicks: &extraTicks})
	if len(cancelState.PendingSpells) != 0 {
		t.Fatalf("expected pending spell canceled when mage moved")
	}
	foundCancel := false
	for _, ev := range pushEvents {
		if ev.Action == EventCancel && ev.Unit == "ma_b" {
			foundCancel = true
		}
	}
	if !foundCancel {
		t.Fatalf("expected cancel event in push tick, got %+v", pushEvents)
	}
}

func TestBoardSpellMarkers(t *testing.T) {
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "th", Position{X: 5, Y: 3}, 3)
	state.PendingSpells[UnitID{Side: SideBlue, Name: "ma"}] = &PendingSpell{
		CasterSide:     SideBlue,
		CasterUnit:     "ma",
		Center:         Position{X: 5, Y: 3},
		RemainingTurns: 1,
	}
	state.PendingSpells[UnitID{Side: SideRed, Name: "ma"}] = &PendingSpell{
		CasterSide:     SideRed,
		CasterUnit:     "ma",
		Center:         Position{X: 6, Y: 3},
		RemainingTurns: 2,
	}

	blueBoard := state.FormatBoard()
	if blueBoard[3][5] != "th_b_3|e_b_1|e_r_2" {
		t.Fatalf("expected overlapping marker on unit cell, got %q", blueBoard[3][5])
	}
	if blueBoard[2][4] != "#|e_b_1" {
		t.Fatalf("expected blue spell marker on empty cell, got %q", blueBoard[2][4])
	}
	if blueBoard[3][7] != "#|e_r_2" {
		t.Fatalf("expected red spell marker on empty cell, got %q", blueBoard[3][7])
	}
	if blueBoard[0][0] != "#" {
		t.Fatalf("expected untouched cell '#', got %q", blueBoard[0][0])
	}

	// 紅方旋轉視角：(5,3) -> (7,3)
	redBoard := state.FormatRotatedBoard()
	if redBoard[3][7] != "th_b_3|e_b_1|e_r_2" {
		t.Fatalf("expected rotated overlapping marker at (7,3), got %q", redBoard[3][7])
	}
}

func TestInitializePlayersForfeitAndCancel(t *testing.T) {
	// 藍方 init 格式錯誤 -> 紅方勝
	state := NewMatchState()
	replay := &Replay{Log: make([][]ActionLog, 0)}
	p1 := bot.NewClient(&mockProcess{responses: []string{"bad"}})
	p2 := bot.NewClient(&mockProcess{responses: []string{"th tw la"}})

	finished, err := initializePlayers(context.Background(), p1, p2, state, replay, true)
	if err != nil || !finished {
		t.Fatalf("expected forfeit finished=true err=nil, got finished=%v err=%v", finished, err)
	}
	if replay.Result.Winner != WinnerRed || replay.Result.Reason == "" {
		t.Fatalf("unexpected forfeit result: %+v", replay.Result)
	}

	// 外層 ctx 取消 -> 回系統錯誤，不判負
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	replay2 := &Replay{Log: make([][]ActionLog, 0)}
	finished, err = initializePlayers(canceledCtx, p1, p2, NewMatchState(), replay2, true)
	if !errors.Is(err, context.Canceled) || finished {
		t.Fatalf("expected context.Canceled without forfeit, got finished=%v err=%v", finished, err)
	}
}

func TestPlayMatchGoalWinAndTurnLimit(t *testing.T) {
	// 藍方 th 在距離終點 2 格處連走兩步 -> 兩個 tick 並以 normal 獲勝
	state := NewMatchState()
	_ = state.AddUnit(SideBlue, "th", Position{X: 10, Y: 2}, 3)
	_ = state.AddUnit(SideRed, "ta", Position{X: 11, Y: 5}, 3)
	replay := &Replay{Log: make([][]ActionLog, 0)}

	p1 := bot.NewClient(&mockProcess{responses: []string{"move right", "move right"}})
	p2 := bot.NewClient(&mockProcess{})

	if err := playMatch(context.Background(), p1, p2, state, replay); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if replay.Result.Winner != WinnerBlue || replay.Result.Reason != EndReasonNormal {
		t.Fatalf("unexpected result: %+v", replay.Result)
	}
	if len(replay.Log) != 2 {
		t.Fatalf("expected 2 separate move ticks, got %d", len(replay.Log))
	}

	// 滿 100 輪無勝負 -> 平手 turn_limit
	drawState := NewMatchState()
	_ = drawState.AddUnit(SideBlue, "ta", Position{X: 0, Y: 2}, 3)
	_ = drawState.AddUnit(SideRed, "ta", Position{X: 12, Y: 4}, 3)
	drawReplay := &Replay{Log: make([][]ActionLog, 0)}

	drawP1 := bot.NewClient(&repeatingMockProcess{response: "attack up"})
	drawP2 := bot.NewClient(&repeatingMockProcess{response: "attack up"})

	if err := playMatch(context.Background(), drawP1, drawP2, drawState, drawReplay); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if drawReplay.Result.Winner != WinnerDraw || drawReplay.Result.Reason != EndReasonTurnLimit {
		t.Fatalf("unexpected draw result: %+v", drawReplay.Result)
	}
}
