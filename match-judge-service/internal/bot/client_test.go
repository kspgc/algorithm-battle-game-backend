package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"match-judge-service/internal/sandbox"
)

var _ Process = (*sandbox.BotProcess)(nil)

func TestFormatBoard(testingObject *testing.T) {
	testCases := []struct {
		name     string
		board    [][]string
		expected string
	}{
		{
			name:     "returns empty string for nil board",
			board:    nil,
			expected: "",
		},
		{
			name:     "returns empty string for empty board",
			board:    [][]string{},
			expected: "",
		},
		{
			name:     "formats single cell",
			board:    [][]string{{"P1"}},
			expected: "P1",
		},
		{
			name:     "formats single row separated by spaces",
			board:    [][]string{{".", "A", "B"}},
			expected: ". A B",
		},
		{
			name: "formats multiple rows separated by newlines",
			board: [][]string{
				{"A", ".", "B"},
				{".", "C", "."},
				{"D", "E", "F"},
			},
			expected: "A . B\n. C .\nD E F",
		},
		{
			name: "preserves empty rows and jagged row widths",
			board: [][]string{
				{"A"},
				{},
				{"B", "C"},
			},
			expected: "A\n\nB C",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			actual := formatBoard(testCase.board)

			assertStringEquals(testingObject, testCase.expected, actual)
		})
	}
}

func TestClientInitRequestSucceeds(testingObject *testing.T) {
	type contextKey string
	const testKey contextKey = "trace-id"

	expectedContext := context.WithValue(context.Background(), testKey, "init-trace")
	fakeProcess := &fakeBotProcess{
		readResponse: "ready",
	}
	clientSubject := NewClient(fakeProcess)

	actualResponse, actualError := clientSubject.InitRequest(expectedContext, "b")

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "ready", actualResponse)
	assertStringSliceEquals(testingObject, []string{"init b"}, fakeProcess.sentPayloadsSnapshot())
	assertIntegerEquals(testingObject, 1, fakeProcess.readCallCountSnapshot())
	assertBooleanEquals(testingObject, true, fakeProcess.lastReadContextSnapshot() == expectedContext)
}

func TestClientInitRequestErrors(testingObject *testing.T) {
	sendFailure := errors.New("stdin broken")
	readFailure := errors.New("stdout broken")

	testCases := []struct {
		name              string
		sendError         error
		readError         error
		expectedError     error
		expectedFragment  string
		expectedReadCalls int
	}{
		{
			name:              "wraps send error and skips read",
			sendError:         sendFailure,
			expectedError:     sendFailure,
			expectedFragment:  "send request",
			expectedReadCalls: 0,
		},
		{
			name:              "wraps read error",
			readError:         readFailure,
			expectedError:     readFailure,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
		{
			name:              "wraps canceled context error from read",
			readError:         context.Canceled,
			expectedError:     context.Canceled,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
		{
			name:              "wraps deadline exceeded error from read",
			readError:         context.DeadlineExceeded,
			expectedError:     context.DeadlineExceeded,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
		{
			name:              "wraps end of file error from read",
			readError:         io.EOF,
			expectedError:     io.EOF,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fakeProcess := &fakeBotProcess{
				sendError: testCase.sendError,
				readError: testCase.readError,
			}
			clientSubject := NewClient(fakeProcess)

			actualResponse, actualError := clientSubject.InitRequest(context.Background(), "b")

			assertStringEquals(testingObject, "", actualResponse)
			assertErrorIs(testingObject, testCase.expectedError, actualError)
			assertErrorContains(testingObject, actualError, testCase.expectedFragment)
			assertStringSliceEquals(testingObject, []string{"init b"}, fakeProcess.sentPayloadsSnapshot())
			assertIntegerEquals(testingObject, testCase.expectedReadCalls, fakeProcess.readCallCountSnapshot())
		})
	}
}

func TestClientActionRequestSucceeds(testingObject *testing.T) {
	type contextKey string
	const testKey contextKey = "trace-id"

	testCases := []struct {
		name            string
		unit            string
		board           [][]string
		response        string
		expectedPayload string
	}{
		{
			name: "sends unit and formatted multi-row board",
			unit: "warrior-1",
			board: [][]string{
				{".", "W", "."},
				{"E", ".", "."},
			},
			response:        "MOVE 1 0",
			expectedPayload: "warrior-1\n. W .\nE . .",
		},
		{
			name:            "sends unit and single-row board",
			unit:            "archer",
			board:           [][]string{{"A", "B"}},
			response:        "ATTACK 0 1",
			expectedPayload: "archer\nA B",
		},
		{
			name:            "sends unit with trailing newline for empty board",
			unit:            "mage",
			board:           nil,
			response:        "WAIT",
			expectedPayload: "mage\n",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			expectedContext := context.WithValue(context.Background(), testKey, testCase.unit)
			fakeProcess := &fakeBotProcess{
				readResponse: testCase.response,
			}
			clientSubject := NewClient(fakeProcess)

			actualResponse, actualError := clientSubject.ActionRequest(expectedContext, testCase.unit, testCase.board)

			assertNoError(testingObject, actualError)
			assertStringEquals(testingObject, testCase.response, actualResponse)
			assertStringSliceEquals(testingObject, []string{testCase.expectedPayload}, fakeProcess.sentPayloadsSnapshot())
			assertIntegerEquals(testingObject, 1, fakeProcess.readCallCountSnapshot())
			assertBooleanEquals(testingObject, true, fakeProcess.lastReadContextSnapshot() == expectedContext)
		})
	}
}

func TestClientActionRequestErrors(testingObject *testing.T) {
	sendFailure := errors.New("broken pipe")
	readFailure := errors.New("unexpected disconnect")
	board := [][]string{{"A", "."}, {".", "B"}}

	testCases := []struct {
		name              string
		sendError         error
		readError         error
		expectedError     error
		expectedFragment  string
		expectedReadCalls int
	}{
		{
			name:              "wraps send error and skips read",
			sendError:         sendFailure,
			expectedError:     sendFailure,
			expectedFragment:  "send request",
			expectedReadCalls: 0,
		},
		{
			name:              "wraps read error",
			readError:         readFailure,
			expectedError:     readFailure,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
		{
			name:              "wraps deadline exceeded error from read",
			readError:         context.DeadlineExceeded,
			expectedError:     context.DeadlineExceeded,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
		{
			name:              "wraps end of file error from read",
			readError:         io.EOF,
			expectedError:     io.EOF,
			expectedFragment:  "read response",
			expectedReadCalls: 1,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fakeProcess := &fakeBotProcess{
				sendError: testCase.sendError,
				readError: testCase.readError,
			}
			clientSubject := NewClient(fakeProcess)

			actualResponse, actualError := clientSubject.ActionRequest(context.Background(), "unit-1", board)

			assertStringEquals(testingObject, "", actualResponse)
			assertErrorIs(testingObject, testCase.expectedError, actualError)
			assertErrorContains(testingObject, actualError, testCase.expectedFragment)
			assertStringSliceEquals(testingObject, []string{"unit-1\nA .\n. B"}, fakeProcess.sentPayloadsSnapshot())
			assertIntegerEquals(testingObject, testCase.expectedReadCalls, fakeProcess.readCallCountSnapshot())
		})
	}
}

func TestClientReleasesLockAfterFailedRequests(testingObject *testing.T) {
	sendFailure := errors.New("transient send error")
	readFailure := errors.New("transient read error")

	fakeProcess := &fakeBotProcess{
		sendError: sendFailure,
	}
	clientSubject := NewClient(fakeProcess)

	_, firstError := clientSubject.InitRequest(context.Background(), "b")
	assertErrorIs(testingObject, sendFailure, firstError)

	fakeProcess.setErrors(nil, readFailure)
	_, secondError := clientSubject.ActionRequest(context.Background(), "unit-1", [][]string{{"."}})
	assertErrorIs(testingObject, readFailure, secondError)

	fakeProcess.setErrors(nil, nil)
	fakeProcess.setReadResponse("MOVE 0 1")
	actualResponse, thirdError := clientSubject.ActionRequest(context.Background(), "unit-2", [][]string{{"X"}})

	assertNoError(testingObject, thirdError)
	assertStringEquals(testingObject, "MOVE 0 1", actualResponse)
}

func TestClientSerializesOverlappingRequests(testingObject *testing.T) {
	firstReadStarted := make(chan struct{})
	releaseFirstRead := make(chan struct{})
	secondSendObserved := make(chan struct{}, 1)

	fakeProcess := &blockingBotProcess{
		onSend: func(payload string, callIndex int) error {
			if callIndex == 2 {
				secondSendObserved <- struct{}{}
			}
			return nil
		},
		onRead: func(_ context.Context, callIndex int) (string, error) {
			if callIndex == 1 {
				close(firstReadStarted)
				<-releaseFirstRead
				return "init-ok", nil
			}
			return "action-ok", nil
		},
	}
	clientSubject := NewClient(fakeProcess)

	firstOutcomeChannel := make(chan requestOutcome, 1)
	secondOutcomeChannel := make(chan requestOutcome, 1)

	go func() {
		response, requestError := clientSubject.InitRequest(context.Background(), "b")
		firstOutcomeChannel <- requestOutcome{response: response, err: requestError}
	}()

	waitForSignal(testingObject, firstReadStarted, "first request read to begin")

	go func() {
		response, requestError := clientSubject.ActionRequest(context.Background(), "hero", [][]string{{"H"}})
		secondOutcomeChannel <- requestOutcome{response: response, err: requestError}
	}()

	select {
	case <-secondSendObserved:
		testingObject.Fatal("second request invoked SendLine while first request was still waiting for ReadLine")
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseFirstRead)

	firstOutcome := receiveRequestOutcome(testingObject, firstOutcomeChannel)
	secondOutcome := receiveRequestOutcome(testingObject, secondOutcomeChannel)

	assertNoError(testingObject, firstOutcome.err)
	assertStringEquals(testingObject, "init-ok", firstOutcome.response)
	assertNoError(testingObject, secondOutcome.err)
	assertStringEquals(testingObject, "action-ok", secondOutcome.response)
	assertStringSliceEquals(testingObject, []string{"send:init b", "read:init-ok", "send:hero\nH", "read:action-ok"}, fakeProcess.eventsSnapshot())
}

func TestClientConcurrentRequestsNeverInterleave(testingObject *testing.T) {
	const workerCount = 32

	fakeProcess := &strictEchoBotProcess{}
	clientSubject := NewClient(fakeProcess)

	startSignal := make(chan struct{})
	waitGroup := &sync.WaitGroup{}
	errorChannel := make(chan error, workerCount)

	for workerIndex := 0; workerIndex < workerCount; workerIndex++ {
		waitGroup.Add(1)
		go func(index int) {
			defer waitGroup.Done()
			<-startSignal

			var (
				response     string
				requestError error
				expected     string
			)
			if index%2 == 0 {
				response, requestError = clientSubject.InitRequest(context.Background(), "b")
				expected = "reply:init b"
			} else {
				unitName := fmt.Sprintf("unit-%d", index)
				response, requestError = clientSubject.ActionRequest(context.Background(), unitName, [][]string{{unitName}})
				expected = fmt.Sprintf("reply:%s\n%s", unitName, unitName)
			}

			if requestError != nil {
				errorChannel <- fmt.Errorf("worker %d unexpected error: %w", index, requestError)
				return
			}
			if response != expected {
				errorChannel <- fmt.Errorf("worker %d expected response %q, got %q", index, expected, response)
			}
		}(workerIndex)
	}

	close(startSignal)
	waitGroup.Wait()
	close(errorChannel)

	for workerError := range errorChannel {
		testingObject.Fatal(workerError)
	}
	assertIntegerEquals(testingObject, workerCount, fakeProcess.completedPairsSnapshot())
}

func TestClientStderrDelegatesToProcess(testingObject *testing.T) {
	testCases := []struct {
		name           string
		stderrOutput   string
		expectedOutput string
	}{
		{name: "returns empty string when stderr is empty", stderrOutput: "", expectedOutput: ""},
		{name: "returns process stderr content", stderrOutput: "Traceback (most recent call last):\nValueError\n", expectedOutput: "Traceback (most recent call last):\nValueError\n"},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			fakeProcess := &fakeBotProcess{stderrOutput: testCase.stderrOutput}
			clientSubject := NewClient(fakeProcess)

			actualStderr := clientSubject.Stderr()

			assertStringEquals(testingObject, testCase.expectedOutput, actualStderr)
		})
	}
}

func TestClientCloseDelegatesToProcess(testingObject *testing.T) {
	fakeProcess := &fakeBotProcess{}
	clientSubject := NewClient(fakeProcess)

	clientSubject.Close()
	clientSubject.Close()

	assertIntegerEquals(testingObject, 2, fakeProcess.closeCallCountSnapshot())
}

// === === === === === === === === === === === === === === === === ===
// Bot process test doubles
// === === === === === === === === === === === === === === === === ===

type fakeBotProcess struct {
	lock            sync.Mutex
	sentPayloads    []string
	readCallCount   int
	lastReadContext context.Context
	readResponse    string
	sendError       error
	readError       error
	stderrOutput    string
	closeCallCount  int
}

func (process *fakeBotProcess) SendLine(payload string) error {
	process.lock.Lock()
	defer process.lock.Unlock()

	process.sentPayloads = append(process.sentPayloads, payload)
	return process.sendError
}

func (process *fakeBotProcess) ReadLine(ctx context.Context) (string, error) {
	process.lock.Lock()
	defer process.lock.Unlock()

	process.readCallCount++
	process.lastReadContext = ctx
	if process.readError != nil {
		return "", process.readError
	}
	return process.readResponse, nil
}

func (process *fakeBotProcess) Stderr() string {
	process.lock.Lock()
	defer process.lock.Unlock()

	return process.stderrOutput
}

func (process *fakeBotProcess) Close() {
	process.lock.Lock()
	defer process.lock.Unlock()

	process.closeCallCount++
}

func (process *fakeBotProcess) setErrors(sendError error, readError error) {
	process.lock.Lock()
	defer process.lock.Unlock()

	process.sendError = sendError
	process.readError = readError
}

func (process *fakeBotProcess) setReadResponse(response string) {
	process.lock.Lock()
	defer process.lock.Unlock()

	process.readResponse = response
}

func (process *fakeBotProcess) sentPayloadsSnapshot() []string {
	process.lock.Lock()
	defer process.lock.Unlock()

	snapshot := make([]string, len(process.sentPayloads))
	copy(snapshot, process.sentPayloads)
	return snapshot
}

func (process *fakeBotProcess) readCallCountSnapshot() int {
	process.lock.Lock()
	defer process.lock.Unlock()

	return process.readCallCount
}

func (process *fakeBotProcess) lastReadContextSnapshot() context.Context {
	process.lock.Lock()
	defer process.lock.Unlock()

	return process.lastReadContext
}

func (process *fakeBotProcess) closeCallCountSnapshot() int {
	process.lock.Lock()
	defer process.lock.Unlock()

	return process.closeCallCount
}

type blockingBotProcess struct {
	lock      sync.Mutex
	sendCalls int
	readCalls int
	events    []string
	onSend    func(payload string, callIndex int) error
	onRead    func(ctx context.Context, callIndex int) (string, error)
}

func (process *blockingBotProcess) SendLine(payload string) error {
	process.lock.Lock()
	process.sendCalls++
	callIndex := process.sendCalls
	process.events = append(process.events, "send:"+payload)
	process.lock.Unlock()

	if process.onSend != nil {
		return process.onSend(payload, callIndex)
	}
	return nil
}

func (process *blockingBotProcess) ReadLine(ctx context.Context) (string, error) {
	process.lock.Lock()
	process.readCalls++
	callIndex := process.readCalls
	process.lock.Unlock()

	var (
		response string
		err      error
	)
	if process.onRead != nil {
		response, err = process.onRead(ctx, callIndex)
	}

	process.lock.Lock()
	process.events = append(process.events, "read:"+response)
	process.lock.Unlock()
	return response, err
}

func (process *blockingBotProcess) Stderr() string {
	return ""
}

func (process *blockingBotProcess) Close() {}

func (process *blockingBotProcess) eventsSnapshot() []string {
	process.lock.Lock()
	defer process.lock.Unlock()

	snapshot := make([]string, len(process.events))
	copy(snapshot, process.events)
	return snapshot
}

type strictEchoBotProcess struct {
	lock           sync.Mutex
	awaitingRead   bool
	pendingPayload string
	completedPairs int
}

func (process *strictEchoBotProcess) SendLine(payload string) error {
	process.lock.Lock()
	defer process.lock.Unlock()

	if process.awaitingRead {
		return fmt.Errorf("interleaved SendLine(%q) before previous payload %q was read", payload, process.pendingPayload)
	}
	process.awaitingRead = true
	process.pendingPayload = payload
	return nil
}

func (process *strictEchoBotProcess) ReadLine(_ context.Context) (string, error) {
	process.lock.Lock()
	defer process.lock.Unlock()

	if !process.awaitingRead {
		return "", errors.New("ReadLine called without a preceding SendLine")
	}
	response := "reply:" + process.pendingPayload
	process.awaitingRead = false
	process.pendingPayload = ""
	process.completedPairs++
	return response, nil
}

func (process *strictEchoBotProcess) Stderr() string {
	return ""
}

func (process *strictEchoBotProcess) Close() {}

func (process *strictEchoBotProcess) completedPairsSnapshot() int {
	process.lock.Lock()
	defer process.lock.Unlock()

	return process.completedPairs
}

// === === === === === === === === === === === === === === === === ===
// Shared test helpers
// === === === === === === === === === === === === === === === === ===

type requestOutcome struct {
	response string
	err      error
}

func waitForSignal(testingObject *testing.T, signal <-chan struct{}, description string) {
	testingObject.Helper()

	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		testingObject.Fatalf("timed out waiting for %s", description)
	}
}

func receiveRequestOutcome(testingObject *testing.T, outcomeChannel <-chan requestOutcome) requestOutcome {
	testingObject.Helper()

	select {
	case outcome := <-outcomeChannel:
		return outcome
	case <-time.After(2 * time.Second):
		testingObject.Fatal("timed out waiting for request outcome")
		return requestOutcome{}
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

func assertStringEquals(testingObject *testing.T, expected string, actual string) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected string %q, but got %q", expected, actual)
	}
}

func assertIntegerEquals(testingObject *testing.T, expected int, actual int) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected integer %d, but got %d", expected, actual)
	}
}

func assertBooleanEquals(testingObject *testing.T, expected bool, actual bool) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected boolean %t, but got %t", expected, actual)
	}
}

func assertStringSliceEquals(testingObject *testing.T, expected []string, actual []string) {
	testingObject.Helper()

	if !slices.Equal(actual, expected) {
		testingObject.Fatalf("expected string slice %v, but got %v", expected, actual)
	}
}
