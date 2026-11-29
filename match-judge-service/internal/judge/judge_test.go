package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	testFirstMoverInitialPayload  = "first-initial"
	testSecondMoverInitialPayload = "second-initial"
	testPlayerOneCode             = "player-one-code"
	testPlayerTwoCode             = "player-two-code"
)

type alternatingMatchCase struct {
	name                   string
	gameOneEngineResult    TurnExecutionResult
	gameTwoEngineResult    TurnExecutionResult
	expectedGameOne        GameOutcome
	expectedGameTwo        GameOutcome
	expectedMatchWinner    PlayerSide
	expectedPlayerOneTotal int
	expectedPlayerTwoTotal int
}

type botInputFailureCase struct {
	name              string
	sendError         error
	readError         error
	expectedInput     PlayerInput
	expectedReadCount int
}

type sandboxAcquireFailureCase struct {
	name                         string
	failingAcquireIndex          int
	expectedAcquireCallCount     int
	expectedFragment             string
	expectedFirstSandboxReleased bool
}

type botStartFailureCase struct {
	name                                 string
	failingPlayerIndex                   int
	expectedFragments                    []string
	expectedPlayerOneStartCallCount      int
	expectedPlayerTwoStartCallCount      int
	expectedPlayerOneStartedSessionCount int
	expectedPlayerOneSessionCloseCount   int
}

type engineFailureCase struct {
	name                        string
	initializeErrors            []error
	turnErrors                  []error
	expectedFragment            string
	expectedInitializeCallCount int
	expectedTurnCallCount       int
	expectedPlayerOneSends      [2][]string
	expectedPlayerTwoSends      [2][]string
	expectedPlayerOneReadCount  [2]int
	expectedPlayerTwoReadCount  [2]int
}

func TestRunMatchAlternatesFirstMoverAndMapsEngineOutcomeToPlayers(testingObject *testing.T) {
	testCases := []alternatingMatchCase{
		{
			name: "maps first mover victory in both games back to the matching player",
			gameOneEngineResult: TurnExecutionResult{
				Winner: PlayerSideOne, FirstMoverScore: 3, SecondMoverScore: 1,
				IsGameOver: true, TerminationReason: "five_in_a_row", ReplayFrame: json.RawMessage(`{"move":1}`),
			},
			gameTwoEngineResult: TurnExecutionResult{
				Winner: PlayerSideOne, FirstMoverScore: 6, SecondMoverScore: 2,
				IsGameOver: true, TerminationReason: "five_in_a_row", ReplayFrame: json.RawMessage(`{"move":2}`),
			},
			expectedGameOne: GameOutcome{
				GameNumber: 1, FirstMover: PlayerSideOne, Winner: PlayerSideOne,
				PlayerOneScore: 3, PlayerTwoScore: 1, TerminationReason: "five_in_a_row",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":1}`), json.RawMessage(`{"move":1}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedGameTwo: GameOutcome{
				GameNumber: 2, FirstMover: PlayerSideTwo, Winner: PlayerSideTwo,
				PlayerOneScore: 2, PlayerTwoScore: 6, TerminationReason: "five_in_a_row",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":2}`), json.RawMessage(`{"move":2}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedMatchWinner:    PlayerSideTwo,
			expectedPlayerOneTotal: 5,
			expectedPlayerTwoTotal: 7,
		},
		{
			name: "maps second mover victory in both games back to the matching player",
			gameOneEngineResult: TurnExecutionResult{
				Winner: PlayerSideTwo, FirstMoverScore: 1, SecondMoverScore: 3,
				IsGameOver: true, TerminationReason: "five_in_a_row", ReplayFrame: json.RawMessage(`{"move":1}`),
			},
			gameTwoEngineResult: TurnExecutionResult{
				Winner: PlayerSideTwo, FirstMoverScore: 2, SecondMoverScore: 6,
				IsGameOver: true, TerminationReason: "five_in_a_row", ReplayFrame: json.RawMessage(`{"move":2}`),
			},
			expectedGameOne: GameOutcome{
				GameNumber: 1, FirstMover: PlayerSideOne, Winner: PlayerSideTwo,
				PlayerOneScore: 1, PlayerTwoScore: 3, TerminationReason: "five_in_a_row",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":1}`), json.RawMessage(`{"move":1}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedGameTwo: GameOutcome{
				GameNumber: 2, FirstMover: PlayerSideTwo, Winner: PlayerSideOne,
				PlayerOneScore: 6, PlayerTwoScore: 2, TerminationReason: "five_in_a_row",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":2}`), json.RawMessage(`{"move":2}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedMatchWinner:    PlayerSideOne,
			expectedPlayerOneTotal: 7,
			expectedPlayerTwoTotal: 5,
		},
		{
			name: "keeps draw outcome and equal scores for both players",
			gameOneEngineResult: TurnExecutionResult{
				Winner: PlayerSideDraw, FirstMoverScore: 2, SecondMoverScore: 2,
				IsGameOver: true, TerminationReason: "board_full", ReplayFrame: json.RawMessage(`{"move":1}`),
			},
			gameTwoEngineResult: TurnExecutionResult{
				Winner: PlayerSideDraw, FirstMoverScore: 2, SecondMoverScore: 2,
				IsGameOver: true, TerminationReason: "board_full", ReplayFrame: json.RawMessage(`{"move":2}`),
			},
			expectedGameOne: GameOutcome{
				GameNumber: 1, FirstMover: PlayerSideOne, Winner: PlayerSideDraw,
				PlayerOneScore: 2, PlayerTwoScore: 2, TerminationReason: "board_full",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":1}`), json.RawMessage(`{"move":1}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedGameTwo: GameOutcome{
				GameNumber: 2, FirstMover: PlayerSideTwo, Winner: PlayerSideDraw,
				PlayerOneScore: 2, PlayerTwoScore: 2, TerminationReason: "board_full",
				ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":2}`), json.RawMessage(`{"move":2}`)},
				PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
			},
			expectedMatchWinner:    PlayerSideDraw,
			expectedPlayerOneTotal: 4,
			expectedPlayerTwoTotal: 4,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fixture := newTwoGameFixture(
				newFakeGameEngine(testCase.gameOneEngineResult, testCase.gameTwoEngineResult),
				newTwoGameRespondingSessions("one-move", "one-stderr"),
				newTwoGameRespondingSessions("two-move", "two-stderr"),
			)

			actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

			assertNoError(testingObject, actualError)
			assertAlternatingMatchCase(testingObject, testCase, fixture, actualReport)
		})
	}
}

func TestRunMatchSkipsSendAndReadForEmptyNextMoverPayloads(testingObject *testing.T) {
	intermediateResult := TurnExecutionResult{NextFirstMoverPayload: "", NextSecondMoverPayload: "", IsGameOver: false}
	closingResult := TurnExecutionResult{Winner: PlayerSideDraw, IsGameOver: true, TerminationReason: "board_full"}
	gameEngine := &fakeGameEngine{
		initialFirstPayload:  testFirstMoverInitialPayload,
		initialSecondPayload: testSecondMoverInitialPayload,
		initialFrames:        []json.RawMessage{json.RawMessage(`{"init":1}`), json.RawMessage(`{"init":2}`)},
		turnResults:          slices.Repeat([]TurnExecutionResult{intermediateResult, closingResult}, 2),
	}
	fixture := newTwoGameFixture(gameEngine,
		newTwoGameRespondingSessions("one-move", "one-stderr"),
		newTwoGameRespondingSessions("two-move", "two-stderr"),
	)
	expectedGameOne := GameOutcome{
		GameNumber: 1, FirstMover: PlayerSideOne, Winner: PlayerSideDraw, TerminationReason: "board_full",
		ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":1}`)},
		PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
	}
	expectedGameTwo := GameOutcome{
		GameNumber: 2, FirstMover: PlayerSideTwo, Winner: PlayerSideDraw, TerminationReason: "board_full",
		ReplayFrames:    []json.RawMessage{json.RawMessage(`{"init":2}`)},
		PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
	}

	actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, 4, gameEngine.turnCallCount)
	assertIntegerEquals(testingObject, 2, len(actualReport.Games))
	assertGameOutcomeEquals(testingObject, expectedGameOne, actualReport.Games[0])
	assertGameOutcomeEquals(testingObject, expectedGameTwo, actualReport.Games[1])
	assertMatchSummaryEquals(testingObject, fixture.request, PlayerSideDraw, 0, 0, actualReport)
	assertTwoGameSessionLifecycle(testingObject, fixture)
	assertSessionReadCounts(testingObject, fixture, 1, 1)
	for inputIndex := 1; inputIndex < len(gameEngine.receivedInputs); inputIndex += 2 {
		assertPlayerInputEquals(testingObject, PlayerInput{}, gameEngine.receivedInputs[inputIndex].firstMoverInput)
		assertPlayerInputEquals(testingObject, PlayerInput{}, gameEngine.receivedInputs[inputIndex].secondMoverInput)
	}
}

func TestExecuteSingleActorStepSkipsEmptyOutboundPayload(testingObject *testing.T) {
	testCases := []struct {
		name              string
		outboundPayload   string
		responseLine      string
		expectedInput     PlayerInput
		expectedSendCount int
		expectedReadCount int
	}{
		{
			name:              "skips send and read when outbound payload is empty",
			outboundPayload:   "",
			expectedInput:     PlayerInput{},
			expectedSendCount: 0,
			expectedReadCount: 0,
		},
		{
			name:              "sends and reads when outbound payload is present",
			outboundPayload:   "move 1",
			responseLine:      "accepted",
			expectedInput:     PlayerInput{Payload: "accepted"},
			expectedSendCount: 1,
			expectedReadCount: 1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			session := &fakeBotSession{readOutcomes: []lineReadOutcome{{responseLine: testCase.responseLine}}}
			judgeSubject := NewJudge(&fakeSandboxPool{}, &fakeGameEngine{})

			actualInput := judgeSubject.executeSingleActorStep(context.Background(), session, testCase.outboundPayload)

			assertPlayerInputEquals(testingObject, testCase.expectedInput, actualInput)
			assertIntegerEquals(testingObject, testCase.expectedSendCount, len(session.sentPayloads))
			assertIntegerEquals(testingObject, testCase.expectedReadCount, session.readCallCount)
		})
	}
}

func TestRunMatchPropagatesBotFailuresAsPlayerInputErrors(testingObject *testing.T) {
	testCases := []botInputFailureCase{
		{
			name:              "maps deadline exceeded read error to turn timeout",
			readError:         fmt.Errorf("read response line: %w", context.DeadlineExceeded),
			expectedInput:     PlayerInput{Error: "turn_timeout"},
			expectedReadCount: 1,
		},
		{
			name:              "maps send failure to send input failed",
			sendError:         errors.New("write pipe is closed"),
			expectedInput:     PlayerInput{Error: "send_input_failed"},
			expectedReadCount: 0,
		},
		{
			name:              "maps read io failure to process io error",
			readError:         errors.New("read pipe is closed"),
			expectedInput:     PlayerInput{Error: "process_io_error"},
			expectedReadCount: 1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fixture := newTwoGameFixture(
				newFakeGameEngine(newDrawGameResult(), newDrawGameResult()),
				newTwoGameFailingSessions(testCase.sendError, testCase.readError, "one-stderr"),
				newTwoGameFailingSessions(testCase.sendError, testCase.readError, "two-stderr"),
			)

			actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

			assertBotInputFailureCase(testingObject, testCase, fixture, actualReport, actualError)
		})
	}
}

func TestRunMatchHandlesSandboxAcquireFailure(testingObject *testing.T) {
	acquireFailure := errors.New("docker daemon is unreachable")
	testCases := []sandboxAcquireFailureCase{
		{
			name:                         "returns error when the first acquire fails",
			failingAcquireIndex:          0,
			expectedAcquireCallCount:     1,
			expectedFragment:             "acquire player one sandbox",
			expectedFirstSandboxReleased: false,
		},
		{
			name:                         "releases the first sandbox when the second acquire fails",
			failingAcquireIndex:          1,
			expectedAcquireCallCount:     2,
			expectedFragment:             "acquire player two sandbox",
			expectedFirstSandboxReleased: true,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			playerOneSandbox := newSandboxRunnerWithBotSessions()
			sandboxPool := &fakeSandboxPool{acquireOutcomes: buildAcquireOutcomes(playerOneSandbox, testCase.failingAcquireIndex, acquireFailure)}
			gameEngine := &fakeGameEngine{}
			judgeSubject := NewJudge(sandboxPool, gameEngine)

			actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

			assertErrorMatches(testingObject, acquireFailure, actualError, testCase.expectedFragment)
			assertMatchReportIsEmpty(testingObject, actualReport)
			assertIntegerEquals(testingObject, testCase.expectedAcquireCallCount, sandboxPool.acquireCallCount)
			assertIntegerEquals(testingObject, 0, gameEngine.initializeCallCount)
			if testCase.expectedFirstSandboxReleased {
				assertReleasedSandboxes(testingObject, sandboxPool, playerOneSandbox)
				return
			}
			assertReleasedSandboxes(testingObject, sandboxPool)
		})
	}
}

func TestRunMatchHandlesBotStartFailure(testingObject *testing.T) {
	startFailure := errors.New("image entrypoint is missing")
	testCases := []botStartFailureCase{
		{
			name:                                 "aborts when the player one bot fails to start",
			failingPlayerIndex:                   1,
			expectedFragments:                    []string{"game 1", "start player one bot"},
			expectedPlayerOneStartCallCount:      1,
			expectedPlayerTwoStartCallCount:      0,
			expectedPlayerOneStartedSessionCount: 0,
			expectedPlayerOneSessionCloseCount:   0,
		},
		{
			name:                                 "closes the player one session when the player two bot fails to start",
			failingPlayerIndex:                   2,
			expectedFragments:                    []string{"game 1", "start player two bot"},
			expectedPlayerOneStartCallCount:      1,
			expectedPlayerTwoStartCallCount:      1,
			expectedPlayerOneStartedSessionCount: 1,
			expectedPlayerOneSessionCloseCount:   1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fixture := newTwoGameFixture(&fakeGameEngine{},
				newTwoGameIdleSessions("one-stderr"),
				newTwoGameIdleSessions("two-stderr"),
			)
			applyStartFailure(testCase.failingPlayerIndex, fixture.playerOneSandbox, fixture.playerTwoSandbox, startFailure)

			actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

			assertBotStartFailureCase(testingObject, testCase, startFailure, fixture, actualReport, actualError)
		})
	}
}

func TestRunMatchDeclaresDrawWhenMaxStepsExceeded(testingObject *testing.T) {
	maxStepLimit := 3
	unfinishedResult := TurnExecutionResult{NextFirstMoverPayload: "", NextSecondMoverPayload: "", IsGameOver: false}
	fixture := newTwoGameFixture(
		&fakeGameEngine{turnResults: slices.Repeat([]TurnExecutionResult{unfinishedResult}, maxStepLimit*2)},
		newTwoGameIdleSessions("one-stderr"),
		newTwoGameIdleSessions("two-stderr"),
	)
	fixture.judgeSubject.maxSteps = maxStepLimit
	expectedGameOne := GameOutcome{
		GameNumber: 1, FirstMover: PlayerSideOne, Winner: PlayerSideDraw, TerminationReason: "max_steps_exceeded",
		PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
	}
	expectedGameTwo := GameOutcome{
		GameNumber: 2, FirstMover: PlayerSideTwo, Winner: PlayerSideDraw, TerminationReason: "max_steps_exceeded",
		PlayerOneStderr: "one-stderr", PlayerTwoStderr: "two-stderr",
	}

	actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, maxStepLimit*2, fixture.gameEngine.turnCallCount)
	assertIntegerEquals(testingObject, 2, len(actualReport.Games))
	assertGameOutcomeEquals(testingObject, expectedGameOne, actualReport.Games[0])
	assertGameOutcomeEquals(testingObject, expectedGameTwo, actualReport.Games[1])
	assertMatchSummaryEquals(testingObject, fixture.request, PlayerSideDraw, 0, 0, actualReport)
	assertTwoGameStartLifecycle(testingObject, fixture)
	assertSessionReadCounts(testingObject, fixture, 0, 0)
	assertReleasedSandboxes(testingObject, fixture.sandboxPool, fixture.playerOneSandbox, fixture.playerTwoSandbox)
}

func TestRunMatchAbortsAndReleasesResourcesOnEngineFailure(testingObject *testing.T) {
	engineFailure := errors.New("engine failed to resolve the move")
	testCases := []engineFailureCase{
		{
			name:                        "aborts when initialize match fails",
			initializeErrors:            []error{engineFailure},
			expectedFragment:            "initialize match match-1 game 1",
			expectedInitializeCallCount: 1,
			expectedTurnCallCount:       0,
		},
		{
			name:                        "aborts when the first game turn fails",
			turnErrors:                  []error{engineFailure},
			expectedFragment:            "execute step 0 for match match-1 game 1",
			expectedInitializeCallCount: 1,
			expectedTurnCallCount:       1,
			expectedPlayerOneSends:      [2][]string{{testFirstMoverInitialPayload}, {}},
			expectedPlayerTwoSends:      [2][]string{{testSecondMoverInitialPayload}, {}},
			expectedPlayerOneReadCount:  [2]int{1, 0},
			expectedPlayerTwoReadCount:  [2]int{1, 0},
		},
		{
			name:                        "aborts when the second game turn fails and keeps the first game sessions closed",
			turnErrors:                  []error{nil, engineFailure},
			expectedFragment:            "execute step 0 for match match-1 game 2",
			expectedInitializeCallCount: 2,
			expectedTurnCallCount:       2,
			expectedPlayerOneSends:      [2][]string{{testFirstMoverInitialPayload}, {testSecondMoverInitialPayload}},
			expectedPlayerTwoSends:      [2][]string{{testSecondMoverInitialPayload}, {testFirstMoverInitialPayload}},
			expectedPlayerOneReadCount:  [2]int{1, 1},
			expectedPlayerTwoReadCount:  [2]int{1, 1},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			gameEngine := newFakeGameEngine(TurnExecutionResult{
				Winner: PlayerSideOne, FirstMoverScore: 3, SecondMoverScore: 1,
				IsGameOver: true, TerminationReason: "five_in_a_row",
			})
			gameEngine.initializeErrors = testCase.initializeErrors
			gameEngine.turnErrors = testCase.turnErrors
			fixture := newTwoGameFixture(gameEngine,
				newTwoGameRespondingSessions("one-move", "one-stderr"),
				newTwoGameRespondingSessions("two-move", "two-stderr"),
			)

			actualReport, actualError := fixture.judgeSubject.RunMatch(context.Background(), fixture.request)

			assertEngineFailureCase(testingObject, testCase, engineFailure, fixture, actualReport, actualError)
		})
	}
}

// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===

type sandboxAcquireOutcome struct {
	sandbox      SandboxRunner
	acquireError error
}

type fakeSandboxPool struct {
	acquireOutcomes   []sandboxAcquireOutcome
	acquireCallCount  int
	releasedSandboxes []SandboxRunner
}

func (pool *fakeSandboxPool) Acquire(ctx context.Context) (SandboxRunner, error) {
	acquireIndex := pool.acquireCallCount
	pool.acquireCallCount++

	if acquireIndex >= len(pool.acquireOutcomes) {
		return nil, fmt.Errorf("unexpected sandbox acquire call %d", acquireIndex)
	}
	acquireOutcome := pool.acquireOutcomes[acquireIndex]
	return acquireOutcome.sandbox, acquireOutcome.acquireError
}

func (pool *fakeSandboxPool) Release(runner SandboxRunner) {
	pool.releasedSandboxes = append(pool.releasedSandboxes, runner)
}

type processStartOutcome struct {
	startedSession BotSession
	startError     error
}

type fakeSandboxRunner struct {
	startOutcomes   []processStartOutcome
	startCallCount  int
	requestedCodes  []string
	startedSessions []BotSession
}

func (runner *fakeSandboxRunner) StartProcess(ctx context.Context, playerCode string) (BotSession, error) {
	startIndex := runner.startCallCount
	runner.startCallCount++
	runner.requestedCodes = append(runner.requestedCodes, playerCode)

	if startIndex >= len(runner.startOutcomes) {
		return nil, fmt.Errorf("unexpected process start call %d", startIndex)
	}
	startOutcome := runner.startOutcomes[startIndex]
	if startOutcome.startError != nil {
		return nil, startOutcome.startError
	}
	runner.startedSessions = append(runner.startedSessions, startOutcome.startedSession)
	return startOutcome.startedSession, nil
}

type lineReadOutcome struct {
	responseLine string
	readError    error
}

type fakeBotSession struct {
	sendError      error
	sentPayloads   []string
	readOutcomes   []lineReadOutcome
	readCallCount  int
	stderrOutput   string
	closeCallCount int
}

func (session *fakeBotSession) SendLine(payload string) error {
	session.sentPayloads = append(session.sentPayloads, payload)
	return session.sendError
}

func (session *fakeBotSession) ReadLine(ctx context.Context) (string, error) {
	readIndex := session.readCallCount
	session.readCallCount++

	if readIndex >= len(session.readOutcomes) {
		return "", io.EOF
	}
	readOutcome := session.readOutcomes[readIndex]
	return readOutcome.responseLine, readOutcome.readError
}

func (session *fakeBotSession) Stderr() string {
	return session.stderrOutput
}

func (session *fakeBotSession) Close() {
	session.closeCallCount++
}

type turnInputPair struct {
	firstMoverInput  PlayerInput
	secondMoverInput PlayerInput
}

type fakeGameEngine struct {
	initialFirstPayload  string
	initialSecondPayload string
	initialFrames        []json.RawMessage
	initializeErrors     []error
	turnResults          []TurnExecutionResult
	turnErrors           []error
	initializeCallCount  int
	turnCallCount        int
	receivedSeeds        []int64
	receivedInputs       []turnInputPair
}

func (engine *fakeGameEngine) InitializeMatch(ctx context.Context, seed int64) (string, string, json.RawMessage, error) {
	initializeIndex := engine.initializeCallCount
	engine.initializeCallCount++
	engine.receivedSeeds = append(engine.receivedSeeds, seed)

	if initializeError := valueOrZero(engine.initializeErrors, initializeIndex); initializeError != nil {
		return "", "", nil, initializeError
	}
	return engine.initialFirstPayload, engine.initialSecondPayload, valueOrZero(engine.initialFrames, initializeIndex), nil
}

func (engine *fakeGameEngine) ExecuteTurn(
	ctx context.Context,
	firstMoverInput PlayerInput,
	secondMoverInput PlayerInput,
) (TurnExecutionResult, error) {
	turnIndex := engine.turnCallCount
	engine.turnCallCount++
	engine.receivedInputs = append(engine.receivedInputs, turnInputPair{
		firstMoverInput:  firstMoverInput,
		secondMoverInput: secondMoverInput,
	})

	if turnError := valueOrZero(engine.turnErrors, turnIndex); turnError != nil {
		return TurnExecutionResult{}, turnError
	}
	if turnIndex >= len(engine.turnResults) {
		return TurnExecutionResult{}, fmt.Errorf("unexpected turn execution call %d", turnIndex)
	}
	return engine.turnResults[turnIndex], nil
}

func valueOrZero[Value any](values []Value, index int) Value {
	var zeroValue Value
	if index >= len(values) {
		return zeroValue
	}
	return values[index]
}

type twoGameFixture struct {
	request           MatchRequest
	playerOneSessions []*fakeBotSession
	playerTwoSessions []*fakeBotSession
	playerOneSandbox  *fakeSandboxRunner
	playerTwoSandbox  *fakeSandboxRunner
	sandboxPool       *fakeSandboxPool
	gameEngine        *fakeGameEngine
	judgeSubject      *Judge
}

func newTwoGameFixture(
	gameEngine *fakeGameEngine,
	playerOneSessions []*fakeBotSession,
	playerTwoSessions []*fakeBotSession,
) *twoGameFixture {
	playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSessions...)
	playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSessions...)
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	return &twoGameFixture{
		request:           newStandardMatchRequest(),
		playerOneSessions: playerOneSessions,
		playerTwoSessions: playerTwoSessions,
		playerOneSandbox:  playerOneSandbox,
		playerTwoSandbox:  playerTwoSandbox,
		sandboxPool:       sandboxPool,
		gameEngine:        gameEngine,
		judgeSubject:      NewJudge(sandboxPool, gameEngine),
	}
}

func newStandardMatchRequest() MatchRequest {
	return MatchRequest{
		MatchID:       "match-1",
		GameType:      "gomoku",
		Seed:          20240517,
		PlayerOneCode: testPlayerOneCode,
		PlayerTwoCode: testPlayerTwoCode,
	}
}

func newDrawGameResult() TurnExecutionResult {
	return TurnExecutionResult{Winner: PlayerSideDraw, IsGameOver: true, TerminationReason: "draw"}
}

func newTwoGameRespondingSessions(responseLine string, stderrOutput string) []*fakeBotSession {
	return []*fakeBotSession{
		{readOutcomes: []lineReadOutcome{{responseLine: responseLine}}, stderrOutput: stderrOutput},
		{readOutcomes: []lineReadOutcome{{responseLine: responseLine}}, stderrOutput: stderrOutput},
	}
}

func newTwoGameFailingSessions(sendError error, readError error, stderrOutput string) []*fakeBotSession {
	return []*fakeBotSession{
		{sendError: sendError, readOutcomes: []lineReadOutcome{{readError: readError}}, stderrOutput: stderrOutput},
		{sendError: sendError, readOutcomes: []lineReadOutcome{{readError: readError}}, stderrOutput: stderrOutput},
	}
}

func newTwoGameIdleSessions(stderrOutput string) []*fakeBotSession {
	return []*fakeBotSession{newIdleBotSession(stderrOutput), newIdleBotSession(stderrOutput)}
}

func newIdleBotSession(stderrOutput string) *fakeBotSession {
	return &fakeBotSession{stderrOutput: stderrOutput}
}

func newSandboxRunnerWithBotSessions(sessions ...*fakeBotSession) *fakeSandboxRunner {
	startOutcomes := make([]processStartOutcome, 0, len(sessions))
	for _, session := range sessions {
		startOutcomes = append(startOutcomes, processStartOutcome{startedSession: session})
	}
	return &fakeSandboxRunner{startOutcomes: startOutcomes}
}

func newFakeSandboxPool(sandboxes ...SandboxRunner) *fakeSandboxPool {
	acquireOutcomes := make([]sandboxAcquireOutcome, 0, len(sandboxes))
	for _, sandbox := range sandboxes {
		acquireOutcomes = append(acquireOutcomes, sandboxAcquireOutcome{sandbox: sandbox})
	}
	return &fakeSandboxPool{acquireOutcomes: acquireOutcomes}
}

func newFakeGameEngine(turnResults ...TurnExecutionResult) *fakeGameEngine {
	return &fakeGameEngine{
		initialFirstPayload:  testFirstMoverInitialPayload,
		initialSecondPayload: testSecondMoverInitialPayload,
		initialFrames:        []json.RawMessage{json.RawMessage(`{"init":1}`), json.RawMessage(`{"init":2}`)},
		turnResults:          turnResults,
	}
}

func buildAcquireOutcomes(
	playerOneSandbox SandboxRunner,
	failingAcquireIndex int,
	acquireFailure error,
) []sandboxAcquireOutcome {
	acquireOutcomes := make([]sandboxAcquireOutcome, 0, 2)
	for acquireIndex := 0; acquireIndex < 2; acquireIndex++ {
		if acquireIndex == failingAcquireIndex {
			acquireOutcomes = append(acquireOutcomes, sandboxAcquireOutcome{acquireError: acquireFailure})
			continue
		}
		acquireOutcomes = append(acquireOutcomes, sandboxAcquireOutcome{sandbox: playerOneSandbox})
	}
	return acquireOutcomes
}

func buildExpectedGameOutcome(
	gameNumber int,
	firstMover PlayerSide,
	terminationReason string,
	playerOneStderr string,
	playerTwoStderr string,
	initialFrame json.RawMessage,
) GameOutcome {
	return GameOutcome{
		GameNumber:        gameNumber,
		FirstMover:        firstMover,
		Winner:            PlayerSideDraw,
		TerminationReason: terminationReason,
		ReplayFrames:      []json.RawMessage{initialFrame},
		PlayerOneStderr:   playerOneStderr,
		PlayerTwoStderr:   playerTwoStderr,
	}
}

func applyStartFailure(
	failingPlayerIndex int,
	playerOneSandbox *fakeSandboxRunner,
	playerTwoSandbox *fakeSandboxRunner,
	startFailure error,
) {
	if failingPlayerIndex == 1 {
		playerOneSandbox.startOutcomes = []processStartOutcome{{startError: startFailure}}
		return
	}
	playerTwoSandbox.startOutcomes = []processStartOutcome{{startError: startFailure}}
}

func allSessionsOf(playerOneSessions []*fakeBotSession, playerTwoSessions []*fakeBotSession) []*fakeBotSession {
	combinedSessions := make([]*fakeBotSession, 0, len(playerOneSessions)+len(playerTwoSessions))
	combinedSessions = append(combinedSessions, playerOneSessions...)
	return append(combinedSessions, playerTwoSessions...)
}

func assertAlternatingMatchCase(
	testingObject *testing.T,
	testCase alternatingMatchCase,
	fixture *twoGameFixture,
	actualReport MatchReport,
) {
	testingObject.Helper()

	assertIntegerEquals(testingObject, 2, len(actualReport.Games))
	assertGameOutcomeEquals(testingObject, testCase.expectedGameOne, actualReport.Games[0])
	assertGameOutcomeEquals(testingObject, testCase.expectedGameTwo, actualReport.Games[1])
	assertMatchSummaryEquals(testingObject, fixture.request, testCase.expectedMatchWinner,
		testCase.expectedPlayerOneTotal, testCase.expectedPlayerTwoTotal, actualReport)
	assertTwoGameSessionLifecycle(testingObject, fixture)
	assertSessionReadCounts(testingObject, fixture, 1, 1)
	assertSliceEquals(testingObject, []int64{fixture.request.Seed, fixture.request.Seed}, fixture.gameEngine.receivedSeeds)
	assertReleasedSandboxes(testingObject, fixture.sandboxPool, fixture.playerOneSandbox, fixture.playerTwoSandbox)
}

func assertBotInputFailureCase(
	testingObject *testing.T,
	testCase botInputFailureCase,
	fixture *twoGameFixture,
	actualReport MatchReport,
	actualError error,
) {
	testingObject.Helper()

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, 2, fixture.gameEngine.turnCallCount)
	for _, receivedInputPair := range fixture.gameEngine.receivedInputs {
		assertPlayerInputEquals(testingObject, testCase.expectedInput, receivedInputPair.firstMoverInput)
		assertPlayerInputEquals(testingObject, testCase.expectedInput, receivedInputPair.secondMoverInput)
	}
	assertGameOutcomeEquals(testingObject, buildExpectedGameOutcome(
		1, PlayerSideOne, "draw", "one-stderr", "two-stderr", json.RawMessage(`{"init":1}`),
	), actualReport.Games[0])
	assertGameOutcomeEquals(testingObject, buildExpectedGameOutcome(
		2, PlayerSideTwo, "draw", "one-stderr", "two-stderr", json.RawMessage(`{"init":2}`),
	), actualReport.Games[1])
	assertMatchSummaryEquals(testingObject, fixture.request, PlayerSideDraw, 0, 0, actualReport)
	assertTwoGameSessionLifecycle(testingObject, fixture)
	assertSessionReadCounts(testingObject, fixture, testCase.expectedReadCount, testCase.expectedReadCount)
}

func assertBotStartFailureCase(
	testingObject *testing.T,
	testCase botStartFailureCase,
	startFailure error,
	fixture *twoGameFixture,
	actualReport MatchReport,
	actualError error,
) {
	testingObject.Helper()

	assertErrorMatches(testingObject, startFailure, actualError, testCase.expectedFragments...)
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertIntegerEquals(testingObject, testCase.expectedPlayerOneStartCallCount, fixture.playerOneSandbox.startCallCount)
	assertIntegerEquals(testingObject, testCase.expectedPlayerTwoStartCallCount, fixture.playerTwoSandbox.startCallCount)
	assertIntegerEquals(testingObject, testCase.expectedPlayerOneStartedSessionCount, len(fixture.playerOneSandbox.startedSessions))
	assertIntegerEquals(testingObject, 0, len(fixture.playerTwoSandbox.startedSessions))
	assertIntegerEquals(testingObject, testCase.expectedPlayerOneSessionCloseCount, fixture.playerOneSessions[0].closeCallCount)
	assertIntegerEquals(testingObject, 0, fixture.playerTwoSessions[0].closeCallCount)
	assertIntegerEquals(testingObject, 0, len(fixture.playerOneSessions[0].sentPayloads))
	assertIntegerEquals(testingObject, 0, len(fixture.playerTwoSessions[0].sentPayloads))
	assertIntegerEquals(testingObject, 0, fixture.gameEngine.initializeCallCount)
	assertReleasedSandboxes(testingObject, fixture.sandboxPool, fixture.playerOneSandbox, fixture.playerTwoSandbox)
}

func assertEngineFailureCase(
	testingObject *testing.T,
	testCase engineFailureCase,
	engineFailure error,
	fixture *twoGameFixture,
	actualReport MatchReport,
	actualError error,
) {
	testingObject.Helper()

	assertErrorMatches(testingObject, engineFailure, actualError, testCase.expectedFragment)
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertIntegerEquals(testingObject, testCase.expectedInitializeCallCount, fixture.gameEngine.initializeCallCount)
	assertIntegerEquals(testingObject, testCase.expectedTurnCallCount, fixture.gameEngine.turnCallCount)
	for _, receivedSeed := range fixture.gameEngine.receivedSeeds {
		assertInteger64Equals(testingObject, fixture.request.Seed, receivedSeed)
	}
	isSecondGameStarted := len(testCase.expectedPlayerOneSends[1]) > 0
	assertSliceEquals(testingObject, testCase.expectedPlayerOneSends[0], fixture.playerOneSessions[0].sentPayloads)
	assertSliceEquals(testingObject, testCase.expectedPlayerOneSends[1], fixture.playerOneSessions[1].sentPayloads)
	assertSliceEquals(testingObject, testCase.expectedPlayerTwoSends[0], fixture.playerTwoSessions[0].sentPayloads)
	assertSliceEquals(testingObject, testCase.expectedPlayerTwoSends[1], fixture.playerTwoSessions[1].sentPayloads)
	assertIntegerEquals(testingObject, testCase.expectedPlayerOneReadCount[0], fixture.playerOneSessions[0].readCallCount)
	assertIntegerEquals(testingObject, testCase.expectedPlayerTwoReadCount[0], fixture.playerTwoSessions[0].readCallCount)
	assertIntegerEquals(testingObject, testCase.expectedPlayerOneReadCount[1], fixture.playerOneSessions[1].readCallCount)
	assertIntegerEquals(testingObject, testCase.expectedPlayerTwoReadCount[1], fixture.playerTwoSessions[1].readCallCount)
	assertIntegerEquals(testingObject, 1, fixture.playerOneSessions[0].closeCallCount)
	assertIntegerEquals(testingObject, 1, fixture.playerTwoSessions[0].closeCallCount)
	assertIntegerEquals(testingObject, expectedCloseCount(isSecondGameStarted), fixture.playerOneSessions[1].closeCallCount)
	assertIntegerEquals(testingObject, expectedCloseCount(isSecondGameStarted), fixture.playerTwoSessions[1].closeCallCount)
	assertReleasedSandboxes(testingObject, fixture.sandboxPool, fixture.playerOneSandbox, fixture.playerTwoSandbox)
}

func assertTwoGameSessionLifecycle(testingObject *testing.T, fixture *twoGameFixture) {
	testingObject.Helper()

	assertTwoGameStartLifecycle(testingObject, fixture)
	assertSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, fixture.playerOneSessions[0].sentPayloads)
	assertSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, fixture.playerOneSessions[1].sentPayloads)
	assertSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, fixture.playerTwoSessions[0].sentPayloads)
	assertSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, fixture.playerTwoSessions[1].sentPayloads)
}

func assertTwoGameStartLifecycle(testingObject *testing.T, fixture *twoGameFixture) {
	testingObject.Helper()

	assertIntegerEquals(testingObject, 2, fixture.playerOneSandbox.startCallCount)
	assertIntegerEquals(testingObject, 2, fixture.playerTwoSandbox.startCallCount)
	assertSliceEquals(testingObject, []string{testPlayerOneCode, testPlayerOneCode}, fixture.playerOneSandbox.requestedCodes)
	assertSliceEquals(testingObject, []string{testPlayerTwoCode, testPlayerTwoCode}, fixture.playerTwoSandbox.requestedCodes)
	assertSessionsAreDistinct(testingObject, fixture.playerOneSandbox.startedSessions[0], fixture.playerOneSandbox.startedSessions[1])
	assertSessionsAreDistinct(testingObject, fixture.playerTwoSandbox.startedSessions[0], fixture.playerTwoSandbox.startedSessions[1])
	for _, session := range allSessionsOf(fixture.playerOneSessions, fixture.playerTwoSessions) {
		assertIntegerEquals(testingObject, 1, session.closeCallCount)
	}
}

func assertSessionReadCounts(
	testingObject *testing.T,
	fixture *twoGameFixture,
	expectedFirstGameReadCount int,
	expectedSecondGameReadCount int,
) {
	testingObject.Helper()

	assertIntegerEquals(testingObject, expectedFirstGameReadCount, fixture.playerOneSessions[0].readCallCount)
	assertIntegerEquals(testingObject, expectedFirstGameReadCount, fixture.playerTwoSessions[0].readCallCount)
	assertIntegerEquals(testingObject, expectedSecondGameReadCount, fixture.playerOneSessions[1].readCallCount)
	assertIntegerEquals(testingObject, expectedSecondGameReadCount, fixture.playerTwoSessions[1].readCallCount)
}

func expectedCloseCount(isSessionStarted bool) int {
	if isSessionStarted {
		return 1
	}
	return 0
}

func assertReleasedSandboxes(testingObject *testing.T, sandboxPool *fakeSandboxPool, expectedSandboxes ...SandboxRunner) {
	testingObject.Helper()

	assertSliceEquals(testingObject, expectedSandboxes, sandboxPool.releasedSandboxes)
}

func assertSessionsAreDistinct(testingObject *testing.T, firstSession BotSession, secondSession BotSession) {
	testingObject.Helper()

	if firstSession == secondSession {
		testingObject.Fatal("expected a freshly started bot session for each game, but both games reused the same session")
	}
}

func assertMatchSummaryEquals(
	testingObject *testing.T,
	request MatchRequest,
	expectedWinner PlayerSide,
	expectedPlayerOneTotal int,
	expectedPlayerTwoTotal int,
	actualReport MatchReport,
) {
	testingObject.Helper()

	if actualReport.MatchID != request.MatchID {
		testingObject.Fatalf("expected match id %q, but got %q", request.MatchID, actualReport.MatchID)
	}
	assertInteger64Equals(testingObject, request.Seed, actualReport.Seed)
	if actualReport.Winner != expectedWinner {
		testingObject.Fatalf("expected player side %q, but got %q", expectedWinner, actualReport.Winner)
	}
	assertIntegerEquals(testingObject, expectedPlayerOneTotal, actualReport.PlayerOneTotalScore)
	assertIntegerEquals(testingObject, expectedPlayerTwoTotal, actualReport.PlayerTwoTotalScore)
}

func assertGameOutcomeEquals(testingObject *testing.T, expected GameOutcome, actual GameOutcome) {
	testingObject.Helper()

	if !reflect.DeepEqual(expected, actual) {
		testingObject.Fatalf("expected game outcome %+v, but got %+v", expected, actual)
	}
}

func assertMatchReportIsEmpty(testingObject *testing.T, actualReport MatchReport) {
	testingObject.Helper()

	if !reflect.DeepEqual(MatchReport{}, actualReport) {
		testingObject.Fatalf("expected empty match report, but got %+v", actualReport)
	}
}

func assertPlayerInputEquals(testingObject *testing.T, expected PlayerInput, actual PlayerInput) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected player input %+v, but got %+v", expected, actual)
	}
}

func assertSliceEquals[Item comparable](testingObject *testing.T, expected []Item, actual []Item) {
	testingObject.Helper()

	if !slices.Equal(actual, expected) {
		testingObject.Fatalf("expected slice %v, but got %v", expected, actual)
	}
}

func assertInteger64Equals(testingObject *testing.T, expected int64, actual int64) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected integer %d, but got %d", expected, actual)
	}
}

func assertIntegerEquals(testingObject *testing.T, expected int, actual int) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected integer %d, but got %d", expected, actual)
	}
}

func assertNoError(testingObject *testing.T, actualError error) {
	testingObject.Helper()

	if actualError != nil {
		testingObject.Fatalf("expected no error, but got: %v", actualError)
	}
}

func assertErrorMatches(testingObject *testing.T, expectedCause error, actualError error, expectedFragments ...string) {
	testingObject.Helper()

	if !errors.Is(actualError, expectedCause) {
		testingObject.Fatalf("expected error %v, but got: %v", expectedCause, actualError)
	}
	remainingMessage := actualError.Error()
	for _, expectedFragment := range expectedFragments {
		fragmentIndex := strings.Index(remainingMessage, expectedFragment)
		if fragmentIndex < 0 {
			testingObject.Fatalf("expected error message %q to contain %q in order, remaining: %q",
				actualError.Error(), expectedFragment, remainingMessage)
		}
		remainingMessage = remainingMessage[fragmentIndex+len(expectedFragment):]
	}
}
