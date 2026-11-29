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

func TestRunMatchAlternatesFirstMoverAndMapsEngineOutcomeToPlayers(testingObject *testing.T) {
	testCases := []struct {
		name                   string
		gameOneEngineResult    TurnExecutionResult
		gameTwoEngineResult    TurnExecutionResult
		expectedGameOne        GameOutcome
		expectedGameTwo        GameOutcome
		expectedMatchWinner    PlayerSide
		expectedPlayerOneTotal int
		expectedPlayerTwoTotal int
	}{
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
			request := newStandardMatchRequest()
			playerOneSessions := []*fakeBotSession{
				newRespondingBotSession("one-move", "one-stderr"),
				newRespondingBotSession("one-move", "one-stderr"),
			}
			playerTwoSessions := []*fakeBotSession{
				newRespondingBotSession("two-move", "two-stderr"),
				newRespondingBotSession("two-move", "two-stderr"),
			}
			playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSessions...)
			playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSessions...)
			sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
			gameEngine := newFakeGameEngine(testCase.gameOneEngineResult, testCase.gameTwoEngineResult)
			judgeSubject := NewJudge(sandboxPool, gameEngine)

			actualReport, actualError := judgeSubject.RunMatch(context.Background(), request)

			assertNoError(testingObject, actualError)
			assertIntegerEquals(testingObject, 2, len(actualReport.Games))
			assertGameOutcomeEquals(testingObject, testCase.expectedGameOne, actualReport.Games[0])
			assertGameOutcomeEquals(testingObject, testCase.expectedGameTwo, actualReport.Games[1])
			assertMatchSummaryEquals(testingObject, request, testCase.expectedMatchWinner,
				testCase.expectedPlayerOneTotal, testCase.expectedPlayerTwoTotal, actualReport)
			assertAlternatingGameSessions(testingObject, playerOneSandbox, playerTwoSandbox, playerOneSessions, playerTwoSessions)
			assertInteger64SliceEquals(testingObject, []int64{request.Seed, request.Seed}, gameEngine.receivedSeeds)
			assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
		})
	}
}

func TestRunMatchSkipsSendAndReadForEmptyNextMoverPayloads(testingObject *testing.T) {
	request := newStandardMatchRequest()
	playerOneSessions := []*fakeBotSession{
		newRespondingBotSession("one-move", "one-stderr"),
		newRespondingBotSession("one-move", "one-stderr"),
	}
	playerTwoSessions := []*fakeBotSession{
		newRespondingBotSession("two-move", "two-stderr"),
		newRespondingBotSession("two-move", "two-stderr"),
	}
	playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSessions...)
	playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSessions...)
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	intermediateResult := TurnExecutionResult{NextFirstMoverPayload: "", NextSecondMoverPayload: "", IsGameOver: false}
	closingResult := TurnExecutionResult{Winner: PlayerSideDraw, IsGameOver: true, TerminationReason: "board_full"}
	gameEngine := &fakeGameEngine{
		initialFirstPayload:  testFirstMoverInitialPayload,
		initialSecondPayload: testSecondMoverInitialPayload,
		turnResults:          slices.Repeat([]TurnExecutionResult{intermediateResult, closingResult}, 2),
	}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), request)

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, 4, gameEngine.turnCallCount)
	assertStringSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, playerOneSessions[0].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, playerOneSessions[1].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, playerTwoSessions[0].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, playerTwoSessions[1].sentPayloads)
	for _, session := range append(playerOneSessions, playerTwoSessions...) {
		assertIntegerEquals(testingObject, 1, session.readCallCount)
	}
	for inputIndex := 1; inputIndex < len(gameEngine.receivedInputs); inputIndex += 2 {
		assertEmptyPlayerInput(testingObject, gameEngine.receivedInputs[inputIndex].firstMoverInput)
		assertEmptyPlayerInput(testingObject, gameEngine.receivedInputs[inputIndex].secondMoverInput)
	}
	assertIntegerEquals(testingObject, 2, len(actualReport.Games))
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
	testCases := []struct {
		name              string
		sendError         error
		readError         error
		expectedInput     PlayerInput
		expectedReadCount int
	}{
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
			request := newStandardMatchRequest()
			playerOneSessions := []*fakeBotSession{
				{sendError: testCase.sendError, readOutcomes: []lineReadOutcome{{readError: testCase.readError}}},
				{sendError: testCase.sendError, readOutcomes: []lineReadOutcome{{readError: testCase.readError}}},
			}
			playerTwoSessions := []*fakeBotSession{
				{sendError: testCase.sendError, readOutcomes: []lineReadOutcome{{readError: testCase.readError}}},
				{sendError: testCase.sendError, readOutcomes: []lineReadOutcome{{readError: testCase.readError}}},
			}
			gameEngine := newFakeGameEngine(
				TurnExecutionResult{Winner: PlayerSideDraw, IsGameOver: true, TerminationReason: "draw"},
				TurnExecutionResult{Winner: PlayerSideDraw, IsGameOver: true, TerminationReason: "draw"},
			)
			judgeSubject := NewJudge(newFakeSandboxPool(
				newSandboxRunnerWithBotSessions(playerOneSessions...),
				newSandboxRunnerWithBotSessions(playerTwoSessions...),
			), gameEngine)

			_, actualError := judgeSubject.RunMatch(context.Background(), request)

			assertNoError(testingObject, actualError)
			assertIntegerEquals(testingObject, 2, gameEngine.turnCallCount)
			for _, receivedInputPair := range gameEngine.receivedInputs {
				assertPlayerInputEquals(testingObject, testCase.expectedInput, receivedInputPair.firstMoverInput)
				assertPlayerInputEquals(testingObject, testCase.expectedInput, receivedInputPair.secondMoverInput)
			}
			for _, session := range append(playerOneSessions, playerTwoSessions...) {
				assertIntegerEquals(testingObject, 1, len(session.sentPayloads))
				assertIntegerEquals(testingObject, testCase.expectedReadCount, session.readCallCount)
			}
		})
	}
}

func TestRunMatchReleasesFirstSandboxWhenSecondAcquireFails(testingObject *testing.T) {
	acquireFailure := errors.New("docker daemon is unreachable")
	playerOneSandbox := newSandboxRunnerWithBotSessions()
	sandboxPool := &fakeSandboxPool{acquireOutcomes: []sandboxAcquireOutcome{
		{sandbox: playerOneSandbox},
		{acquireError: acquireFailure},
	}}
	gameEngine := &fakeGameEngine{}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertErrorIs(testingObject, acquireFailure, actualError)
	assertErrorContains(testingObject, actualError, "acquire player two sandbox")
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox}, sandboxPool.releasedSandboxes)
	assertIntegerEquals(testingObject, 0, gameEngine.initializeCallCount)
}

func TestRunMatchClosesFirstSessionWhenSecondBotStartFails(testingObject *testing.T) {
	startFailure := errors.New("image entrypoint is missing")
	playerOneSession := newRespondingBotSession("unused", "one-stderr")
	playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSession)
	playerTwoSandbox := &fakeSandboxRunner{startOutcomes: []processStartOutcome{{startError: startFailure}}}
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	gameEngine := &fakeGameEngine{}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertErrorIs(testingObject, startFailure, actualError)
	assertErrorContains(testingObject, actualError, "start player two bot")
	assertErrorContains(testingObject, actualError, "game 1")
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertIntegerEquals(testingObject, 1, playerOneSession.closeCallCount)
	assertIntegerEquals(testingObject, 0, len(playerOneSession.sentPayloads))
	assertIntegerEquals(testingObject, 0, playerOneSession.readCallCount)
	assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
	assertIntegerEquals(testingObject, 0, gameEngine.initializeCallCount)
}

func TestRunMatchDeclaresDrawWhenMaxStepsExceeded(testingObject *testing.T) {
	playerOneSessions := []*fakeBotSession{
		{stderrOutput: "one-stderr"},
		{stderrOutput: "one-stderr"},
	}
	playerTwoSessions := []*fakeBotSession{
		{stderrOutput: "two-stderr"},
		{stderrOutput: "two-stderr"},
	}
	playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSessions...)
	playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSessions...)
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	unfinishedResult := TurnExecutionResult{NextFirstMoverPayload: "", NextSecondMoverPayload: "", IsGameOver: false}
	gameEngine := &fakeGameEngine{turnResults: slices.Repeat([]TurnExecutionResult{unfinishedResult}, 6)}
	judgeSubject := NewJudge(sandboxPool, gameEngine)
	judgeSubject.maxSteps = 3

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, 6, gameEngine.turnCallCount)
	assertIntegerEquals(testingObject, 2, len(actualReport.Games))
	for _, actualGame := range actualReport.Games {
		assertPlayerSideEquals(testingObject, PlayerSideDraw, actualGame.Winner)
		assertStringEquals(testingObject, "max_steps_exceeded", actualGame.TerminationReason)
		assertIntegerEquals(testingObject, 0, actualGame.PlayerOneScore)
		assertIntegerEquals(testingObject, 0, actualGame.PlayerTwoScore)
		assertIntegerEquals(testingObject, 0, len(actualGame.ReplayFrames))
	}
	assertPlayerSideEquals(testingObject, PlayerSideDraw, actualReport.Winner)
	assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
	for _, session := range append(playerOneSessions, playerTwoSessions...) {
		assertIntegerEquals(testingObject, 1, session.closeCallCount)
		assertIntegerEquals(testingObject, 0, session.readCallCount)
	}
}

func TestRunMatchAbortsAndReleasesResourcesOnEngineFailure(testingObject *testing.T) {
	engineFailure := errors.New("engine failed to resolve the move")
	testCases := []struct {
		name                  string
		initializeErrors      []error
		turnErrors            []error
		expectedFragment      string
		expectedSendCount     int
		expectedReadCount     int
		expectedTurnCallCount int
	}{
		{
			name:                  "aborts when initialize match fails",
			initializeErrors:      []error{engineFailure},
			expectedFragment:      "initialize match match-1 game 1",
			expectedSendCount:     0,
			expectedReadCount:     0,
			expectedTurnCallCount: 0,
		},
		{
			name:                  "aborts when execute turn fails",
			turnErrors:            []error{engineFailure},
			expectedFragment:      "execute step 0 for match match-1 game 1",
			expectedSendCount:     1,
			expectedReadCount:     1,
			expectedTurnCallCount: 1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			playerOneSession := newRespondingBotSession("one-move", "one-stderr")
			playerTwoSession := newRespondingBotSession("two-move", "two-stderr")
			playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSession)
			playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSession)
			sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
			gameEngine := &fakeGameEngine{
				initialFirstPayload:  testFirstMoverInitialPayload,
				initialSecondPayload: testSecondMoverInitialPayload,
				initializeErrors:     testCase.initializeErrors,
				turnErrors:           testCase.turnErrors,
			}
			judgeSubject := NewJudge(sandboxPool, gameEngine)

			actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

			assertErrorIs(testingObject, engineFailure, actualError)
			assertErrorContains(testingObject, actualError, testCase.expectedFragment)
			assertMatchReportIsEmpty(testingObject, actualReport)
			assertIntegerEquals(testingObject, testCase.expectedTurnCallCount, gameEngine.turnCallCount)
			assertIntegerEquals(testingObject, testCase.expectedSendCount, len(playerOneSession.sentPayloads))
			assertIntegerEquals(testingObject, testCase.expectedReadCount, playerOneSession.readCallCount)
			assertIntegerEquals(testingObject, 1, playerOneSession.closeCallCount)
			assertIntegerEquals(testingObject, 1, playerTwoSession.closeCallCount)
			assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
		})
	}
}

func TestRunMatchReturnsErrorWhenFirstAcquireFails(testingObject *testing.T) {
	acquireFailure := errors.New("docker daemon is unreachable")
	sandboxPool := &fakeSandboxPool{acquireOutcomes: []sandboxAcquireOutcome{{acquireError: acquireFailure}}}
	gameEngine := &fakeGameEngine{}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertErrorIs(testingObject, acquireFailure, actualError)
	assertErrorContains(testingObject, actualError, "acquire player one sandbox")
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertIntegerEquals(testingObject, 0, len(sandboxPool.releasedSandboxes))
	assertIntegerEquals(testingObject, 0, gameEngine.initializeCallCount)
}

func TestRunMatchReleasesBothSandboxesWhenFirstBotStartFails(testingObject *testing.T) {
	startFailure := errors.New("image entrypoint is missing")
	playerOneSandbox := &fakeSandboxRunner{startOutcomes: []processStartOutcome{{startError: startFailure}}}
	playerTwoSession := newRespondingBotSession("unused", "two-stderr")
	playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSession)
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	gameEngine := &fakeGameEngine{}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertErrorIs(testingObject, startFailure, actualError)
	assertErrorContains(testingObject, actualError, "start player one bot")
	assertErrorContains(testingObject, actualError, "game 1")
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertIntegerEquals(testingObject, 0, playerTwoSandbox.startCallCount)
	assertIntegerEquals(testingObject, 0, playerTwoSession.closeCallCount)
	assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
	assertIntegerEquals(testingObject, 0, gameEngine.initializeCallCount)
}

func TestRunMatchAbortsSecondGameAndReleasesResources(testingObject *testing.T) {
	engineFailure := errors.New("engine failed to resolve the move")
	playerOneSessions := []*fakeBotSession{
		newRespondingBotSession("one-move", "one-stderr"),
		newRespondingBotSession("one-move", "one-stderr"),
	}
	playerTwoSessions := []*fakeBotSession{
		newRespondingBotSession("two-move", "two-stderr"),
		newRespondingBotSession("two-move", "two-stderr"),
	}
	playerOneSandbox := newSandboxRunnerWithBotSessions(playerOneSessions...)
	playerTwoSandbox := newSandboxRunnerWithBotSessions(playerTwoSessions...)
	sandboxPool := newFakeSandboxPool(playerOneSandbox, playerTwoSandbox)
	gameEngine := newFakeGameEngine(TurnExecutionResult{Winner: PlayerSideOne, FirstMoverScore: 3, SecondMoverScore: 1, IsGameOver: true, TerminationReason: "five_in_a_row"})
	gameEngine.turnErrors = []error{nil, engineFailure}
	judgeSubject := NewJudge(sandboxPool, gameEngine)

	actualReport, actualError := judgeSubject.RunMatch(context.Background(), newStandardMatchRequest())

	assertErrorIs(testingObject, engineFailure, actualError)
	assertErrorContains(testingObject, actualError, "execute step 0 for match match-1 game 2")
	assertMatchReportIsEmpty(testingObject, actualReport)
	assertStringSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, playerOneSessions[1].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, playerTwoSessions[1].sentPayloads)
	for _, session := range append(playerOneSessions, playerTwoSessions...) {
		assertIntegerEquals(testingObject, 1, session.closeCallCount)
	}
	assertSandboxSliceEquals(testingObject, []SandboxRunner{playerOneSandbox, playerTwoSandbox}, sandboxPool.releasedSandboxes)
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

func newStandardMatchRequest() MatchRequest {
	return MatchRequest{
		MatchID:       "match-1",
		GameType:      "gomoku",
		Seed:          20240517,
		PlayerOneCode: testPlayerOneCode,
		PlayerTwoCode: testPlayerTwoCode,
	}
}

func newRespondingBotSession(responseLine string, stderrOutput string) *fakeBotSession {
	return &fakeBotSession{
		readOutcomes: []lineReadOutcome{{responseLine: responseLine}},
		stderrOutput: stderrOutput,
	}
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
		initialFrames: []json.RawMessage{
			json.RawMessage(`{"init":1}`),
			json.RawMessage(`{"init":2}`),
		},
		turnResults: turnResults,
	}
}

func assertAlternatingGameSessions(
	testingObject *testing.T,
	playerOneSandbox *fakeSandboxRunner,
	playerTwoSandbox *fakeSandboxRunner,
	playerOneSessions []*fakeBotSession,
	playerTwoSessions []*fakeBotSession,
) {
	testingObject.Helper()

	assertIntegerEquals(testingObject, 2, playerOneSandbox.startCallCount)
	assertIntegerEquals(testingObject, 2, playerTwoSandbox.startCallCount)
	assertStringSliceEquals(testingObject, []string{testPlayerOneCode, testPlayerOneCode}, playerOneSandbox.requestedCodes)
	assertStringSliceEquals(testingObject, []string{testPlayerTwoCode, testPlayerTwoCode}, playerTwoSandbox.requestedCodes)
	assertBooleanEquals(testingObject, true, playerOneSandbox.startedSessions[0] != playerOneSandbox.startedSessions[1])
	assertBooleanEquals(testingObject, true, playerTwoSandbox.startedSessions[0] != playerTwoSandbox.startedSessions[1])
	assertStringSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, playerOneSessions[0].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, playerOneSessions[1].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testSecondMoverInitialPayload}, playerTwoSessions[0].sentPayloads)
	assertStringSliceEquals(testingObject, []string{testFirstMoverInitialPayload}, playerTwoSessions[1].sentPayloads)

	for _, session := range append(playerOneSessions, playerTwoSessions...) {
		assertIntegerEquals(testingObject, 1, session.closeCallCount)
		assertIntegerEquals(testingObject, 1, session.readCallCount)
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

	assertStringEquals(testingObject, request.MatchID, actualReport.MatchID)
	assertInteger64Equals(testingObject, request.Seed, actualReport.Seed)
	assertPlayerSideEquals(testingObject, expectedWinner, actualReport.Winner)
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

func assertEmptyPlayerInput(testingObject *testing.T, actualInput PlayerInput) {
	testingObject.Helper()

	assertPlayerInputEquals(testingObject, PlayerInput{}, actualInput)
}

func assertPlayerInputEquals(testingObject *testing.T, expected PlayerInput, actual PlayerInput) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected player input %+v, but got %+v", expected, actual)
	}
}

func assertPlayerSideEquals(testingObject *testing.T, expected PlayerSide, actual PlayerSide) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected player side %q, but got %q", expected, actual)
	}
}

func assertSandboxSliceEquals(testingObject *testing.T, expected []SandboxRunner, actual []SandboxRunner) {
	testingObject.Helper()

	if len(actual) != len(expected) {
		testingObject.Fatalf("expected released sandboxes %d, but got %d: %v", len(expected), len(actual), actual)
	}
	for sandboxIndex := range expected {
		if actual[sandboxIndex] != expected[sandboxIndex] {
			testingObject.Fatalf("expected released sandbox at index %d to be %v, but got %v", sandboxIndex, expected[sandboxIndex], actual[sandboxIndex])
		}
	}
}

func assertInteger64SliceEquals(testingObject *testing.T, expected []int64, actual []int64) {
	testingObject.Helper()

	if !slices.Equal(actual, expected) {
		testingObject.Fatalf("expected integer slice %v, but got %v", expected, actual)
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

func assertStringEquals(testingObject *testing.T, expected string, actual string) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected string %q, but got %q", expected, actual)
	}
}

func assertStringSliceEquals(testingObject *testing.T, expected []string, actual []string) {
	testingObject.Helper()

	if !slices.Equal(actual, expected) {
		testingObject.Fatalf("expected string slice %v, but got %v", expected, actual)
	}
}

func assertBooleanEquals(testingObject *testing.T, expected bool, actual bool) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected boolean %t, but got %t", expected, actual)
	}
}

func assertNoError(testingObject *testing.T, actualError error) {
	testingObject.Helper()

	if actualError != nil {
		testingObject.Fatalf("expected no error, but got: %v", actualError)
	}
}

func assertErrorIs(testingObject *testing.T, expectedError error, actualError error) {
	testingObject.Helper()

	if !errors.Is(actualError, expectedError) {
		testingObject.Fatalf("expected error %v, but got: %v", expectedError, actualError)
	}
}

func assertErrorContains(testingObject *testing.T, actualError error, expectedFragment string) {
	testingObject.Helper()

	if actualError == nil {
		testingObject.Fatalf("expected error containing %q, but got nil", expectedFragment)
	}
	if !strings.Contains(actualError.Error(), expectedFragment) {
		testingObject.Fatalf("expected error containing %q, but got: %v", expectedFragment, actualError)
	}
}
