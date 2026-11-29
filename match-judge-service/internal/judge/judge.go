package judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	defaultTurnTimeoutDuration = 2 * time.Second
	defaultMaxSteps            = 100
)

type Judge struct {
	sandboxPool         SandboxPool
	gameEngine          GameEngine
	turnTimeoutDuration time.Duration
	maxSteps            int
}

func NewJudge(sandboxPool SandboxPool, gameEngine GameEngine) *Judge {
	return &Judge{
		sandboxPool:         sandboxPool,
		gameEngine:          gameEngine,
		turnTimeoutDuration: defaultTurnTimeoutDuration,
		maxSteps:            defaultMaxSteps,
	}
}

func (judge *Judge) RunMatch(ctx context.Context, request MatchRequest) (MatchReport, error) {
	playerOneSandbox, playerTwoSandbox, acquireError := judge.acquireSandboxPair(ctx)
	if acquireError != nil {
		return MatchReport{}, acquireError
	}
	defer judge.releaseSandboxPair(playerOneSandbox, playerTwoSandbox)

	firstGame, firstGameError := judge.playSingleGame(ctx, 1, PlayerSideOne, request, playerOneSandbox, playerTwoSandbox)
	if firstGameError != nil {
		return MatchReport{}, firstGameError
	}

	secondGame, secondGameError := judge.playSingleGame(ctx, 2, PlayerSideTwo, request, playerOneSandbox, playerTwoSandbox)
	if secondGameError != nil {
		return MatchReport{}, secondGameError
	}

	return buildFinalMatchReport(request, []GameOutcome{firstGame, secondGame}), nil
}

// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===

func (judge *Judge) playSingleGame(
	ctx context.Context,
	gameNumber int,
	firstMover PlayerSide,
	request MatchRequest,
	playerOneSandbox SandboxRunner, playerTwoSandbox SandboxRunner,
) (GameOutcome, error) {
	playerOneSession, playerTwoSession, startError := judge.startBotSessionPair(ctx, playerOneSandbox, playerTwoSandbox, request)
	if startError != nil {
		return GameOutcome{}, fmt.Errorf("game %d: %w", gameNumber, startError)
	}
	defer judge.closeBotSessionPair(playerOneSession, playerTwoSession)

	firstMoverSession, secondMoverSession := assignRoleSessions(firstMover, playerOneSession, playerTwoSession)
	finalResult, replayFrames, loopError := judge.executeTurnLoop(ctx, gameNumber, request, firstMoverSession, secondMoverSession)
	if loopError != nil {
		return GameOutcome{}, loopError
	}

	actualWinner, playerOneScore, playerTwoScore := mapOutcomeToPlayers(firstMover, finalResult)

	return GameOutcome{
		GameNumber:        gameNumber,
		FirstMover:        firstMover,
		Winner:            actualWinner,
		PlayerOneScore:    playerOneScore,
		PlayerTwoScore:    playerTwoScore,
		TerminationReason: finalResult.TerminationReason,
		ReplayFrames:      replayFrames,
		PlayerOneStderr:   playerOneSession.Stderr(),
		PlayerTwoStderr:   playerTwoSession.Stderr(),
	}, nil
}

func (judge *Judge) executeTurnLoop(
	ctx context.Context,
	gameNumber int,
	request MatchRequest,
	firstMoverSession BotSession,
	secondMoverSession BotSession,
) (TurnExecutionResult, []json.RawMessage, error) {
	nextFirstPayload, nextSecondPayload, initialFrame, initError := judge.gameEngine.InitializeMatch(ctx, request.Seed)
	if initError != nil {
		return TurnExecutionResult{}, nil, fmt.Errorf("initialize match %s game %d: %w", request.MatchID, gameNumber, initError)
	}

	replayFrames := appendFrameIfPresent(nil, initialFrame)

	for stepIndex := 0; stepIndex < judge.maxSteps; stepIndex++ {
		firstMoverInput := judge.executeSingleActorStep(ctx, firstMoverSession, nextFirstPayload)
		secondMoverInput := judge.executeSingleActorStep(ctx, secondMoverSession, nextSecondPayload)

		turnOutcome, engineError := judge.gameEngine.ExecuteTurn(ctx, firstMoverInput, secondMoverInput)
		if engineError != nil {
			return TurnExecutionResult{}, nil, fmt.Errorf("execute step %d for match %s game %d: %w", stepIndex, request.MatchID, gameNumber, engineError)
		}

		replayFrames = appendFrameIfPresent(replayFrames, turnOutcome.ReplayFrame)
		if turnOutcome.IsGameOver {
			return turnOutcome, replayFrames, nil
		}

		nextFirstPayload = turnOutcome.NextFirstMoverPayload
		nextSecondPayload = turnOutcome.NextSecondMoverPayload
	}

	maxStepsResult := TurnExecutionResult{
		Winner:            PlayerSideDraw,
		TerminationReason: "max_steps_exceeded",
	}
	return maxStepsResult, replayFrames, nil
}

func (judge *Judge) executeSingleActorStep(ctx context.Context, session BotSession, outboundPayload string) PlayerInput {
	if outboundPayload == "" {
		return PlayerInput{}
	}

	if sendError := session.SendLine(outboundPayload); sendError != nil {
		return PlayerInput{Error: "send_input_failed"}
	}

	turnCtx, cancelTurn := context.WithTimeout(ctx, judge.turnTimeoutDuration)
	defer cancelTurn()

	responsePayload, readError := session.ReadLine(turnCtx)
	if errors.Is(readError, context.DeadlineExceeded) {
		return PlayerInput{Error: "turn_timeout"}
	}
	if readError != nil {
		return PlayerInput{Error: "process_io_error"}
	}

	return PlayerInput{Payload: responsePayload}
}

// ==============
// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===
// LifeCycle
// ==============

func (judge *Judge) acquireSandboxPair(ctx context.Context) (SandboxRunner, SandboxRunner, error) {
	firstSandbox, err := judge.sandboxPool.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire player one sandbox: %w", err)
	}

	secondSandbox, err := judge.sandboxPool.Acquire(ctx)
	if err != nil {
		judge.sandboxPool.Release(firstSandbox)
		return nil, nil, fmt.Errorf("acquire player two sandbox: %w", err)
	}

	return firstSandbox, secondSandbox, nil
}

func (judge *Judge) releaseSandboxPair(firstSandbox SandboxRunner, secondSandbox SandboxRunner) {
	judge.sandboxPool.Release(firstSandbox)
	judge.sandboxPool.Release(secondSandbox)
}

func (judge *Judge) startBotSessionPair(
	ctx context.Context,
	firstSandbox SandboxRunner, secondSandbox SandboxRunner,
	request MatchRequest,
) (BotSession, BotSession, error) {
	firstSession, err := firstSandbox.StartProcess(ctx, request.PlayerOneCode)
	if err != nil {
		return nil, nil, fmt.Errorf("start player one bot: %w", err)
	}

	secondSession, err := secondSandbox.StartProcess(ctx, request.PlayerTwoCode)
	if err != nil {
		firstSession.Close()
		return nil, nil, fmt.Errorf("start player two bot: %w", err)
	}

	return firstSession, secondSession, nil
}

func (judge *Judge) closeBotSessionPair(firstSession BotSession, secondSession BotSession) {
	firstSession.Close()
	secondSession.Close()
}

// ==============
// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===
// Report Builers
// ==============

func appendFrameIfPresent(frames []json.RawMessage, frame json.RawMessage) []json.RawMessage {
	if len(frame) == 0 {
		return frames
	}
	return append(frames, frame)
}

// ==============
// === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === === ===
// Role Mapping
// ==============

func assignRoleSessions(
	firstMover PlayerSide,
	playerOneSession BotSession,
	playerTwoSession BotSession,
) (BotSession, BotSession) {
	if firstMover == PlayerSideTwo {
		return playerTwoSession, playerOneSession
	}
	return playerOneSession, playerTwoSession
}

func mapOutcomeToPlayers(firstMover PlayerSide, result TurnExecutionResult) (PlayerSide, int, int) {
	if firstMover == PlayerSideTwo {
		return invertWinnerSide(result.Winner), result.SecondMoverScore, result.FirstMoverScore
	}
	return result.Winner, result.FirstMoverScore, result.SecondMoverScore
}

func invertWinnerSide(winner PlayerSide) PlayerSide {
	switch winner {
	case PlayerSideOne:
		return PlayerSideTwo
	case PlayerSideTwo:
		return PlayerSideOne
	default:
		return winner
	}
}

func buildFinalMatchReport(request MatchRequest, games []GameOutcome) MatchReport {
	var playerOneTotal, playerTwoTotal int
	for _, game := range games {
		playerOneTotal += game.PlayerOneScore
		playerTwoTotal += game.PlayerTwoScore
	}

	overallWinner := PlayerSideDraw
	if playerOneTotal > playerTwoTotal {
		overallWinner = PlayerSideOne
	} else if playerTwoTotal > playerOneTotal {
		overallWinner = PlayerSideTwo
	}

	return MatchReport{
		MatchID:             request.MatchID,
		Seed:                request.Seed,
		Winner:              overallWinner,
		PlayerOneTotalScore: playerOneTotal,
		PlayerTwoTotalScore: playerTwoTotal,
		Games:               games,
	}
}
