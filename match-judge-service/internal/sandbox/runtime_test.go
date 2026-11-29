package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/docker/docker/client"
)

// === === === === === === === === === === === === === === === === ===
// Bot process stdout line reading
// === === === === === === === === === === === === === === === === ===

func TestStartStdoutLineReaderReadsNormalLinesUntilEndOfFile(testingObject *testing.T) {
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader("alpha\nbeta\n"), stopSignal)}

	actualLines := readAllLines(testingObject, botProcessSubject)

	assertStringSliceEquals(testingObject, []string{"alpha", "beta"}, actualLines)
}

func TestStartStdoutLineReaderReturnsFinalLineWithoutTrailingNewline(testingObject *testing.T) {
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader("alpha\nbeta"), stopSignal)}

	actualLines := readAllLines(testingObject, botProcessSubject)

	assertStringSliceEquals(testingObject, []string{"alpha", "beta"}, actualLines)
}

func TestStartStdoutLineReaderTrimsSurroundingWhitespace(testingObject *testing.T) {
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader("  alpha  \n\tbeta\t\n\n"), stopSignal)}

	actualLines := readAllLines(testingObject, botProcessSubject)

	assertStringSliceEquals(testingObject, []string{"alpha", "beta", ""}, actualLines)
}

func TestStartStdoutLineReaderReturnsNoLinesForEmptyOutput(testingObject *testing.T) {
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader(""), stopSignal)}

	actualLines := readAllLines(testingObject, botProcessSubject)

	assertStringSliceEquals(testingObject, []string{}, actualLines)
}

func TestReadLineReturnsTooLongErrorWhenLineExceedsMaximum(testingObject *testing.T) {
	oversizedLine := strings.Repeat("x", maxStdoutLineBytes+1)
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader(oversizedLine), stopSignal)}

	_, actualError := botProcessSubject.ReadLine(context.Background())
	_, endOfFileError := botProcessSubject.ReadLine(context.Background())

	assertErrorIs(testingObject, bufio.ErrTooLong, actualError)
	assertErrorIs(testingObject, io.EOF, endOfFileError)
}

func TestReadLineReturnsCanceledContextError(testingObject *testing.T) {
	contextObject, cancelFunction := context.WithCancel(context.Background())
	cancelFunction()
	botProcessSubject := &BotProcess{stdoutLines: make(chan lineReadResult)}

	_, actualError := botProcessSubject.ReadLine(contextObject)

	assertErrorIs(testingObject, context.Canceled, actualError)
}

func TestReadLineReturnsEndOfFileWhenLineChannelIsClosed(testingObject *testing.T) {
	closedLineChannel := make(chan lineReadResult)
	close(closedLineChannel)
	botProcessSubject := &BotProcess{stdoutLines: closedLineChannel}

	_, actualError := botProcessSubject.ReadLine(context.Background())

	assertErrorIs(testingObject, io.EOF, actualError)
}

func TestReadLineReturnsWrappedReaderError(testingObject *testing.T) {
	expectedError := errors.New("stdout stream failure")
	errorLineChannel := make(chan lineReadResult, 1)
	errorLineChannel <- lineReadResult{err: expectedError}
	close(errorLineChannel)
	botProcessSubject := &BotProcess{stdoutLines: errorLineChannel}

	_, actualError := botProcessSubject.ReadLine(context.Background())

	assertErrorIs(testingObject, expectedError, actualError)
}

func TestStartStdoutLineReaderReturnsReaderError(testingObject *testing.T) {
	expectedError := errors.New("broken stdout stream")
	combinedReader := io.MultiReader(strings.NewReader("alpha\n"), failingReader{errorToReturn: expectedError})
	stopSignal := make(chan struct{})
	botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(combinedReader, stopSignal)}

	actualFirstLine, firstError := botProcessSubject.ReadLine(context.Background())
	_, secondError := botProcessSubject.ReadLine(context.Background())

	assertNoError(testingObject, firstError)
	assertStringEquals(testingObject, "alpha", actualFirstLine)
	assertErrorIs(testingObject, expectedError, secondError)
}

func TestPublishLineResultReportsFalseWhenStopSignalIsClosed(testingObject *testing.T) {
	stopSignal := make(chan struct{})
	close(stopSignal)
	lineChannel := make(chan lineReadResult)

	wasPublished := publishLineResult(lineChannel, stopSignal, lineReadResult{content: "ignored"})

	assertBooleanEquals(testingObject, false, wasPublished)
}

func TestPublishLineResultSendsResultWhenNoStopSignal(testingObject *testing.T) {
	lineChannel := make(chan lineReadResult, 1)

	wasPublished := publishLineResult(lineChannel, make(chan struct{}), lineReadResult{content: "alpha"})
	actualResult := <-lineChannel

	assertBooleanEquals(testingObject, true, wasPublished)
	assertStringEquals(testingObject, "alpha", actualResult.content)
}

// === === === === === === === === === === === === === === === === ===
// Bot process stdin, stderr and close behavior
// === === === === === === === === === === === === === === === === ===

func TestSendLineWritesPayloadWithTrailingNewline(testingObject *testing.T) {
	stdinRecorder := &recordingWriteCloser{}
	botProcessSubject := &BotProcess{stdin: stdinRecorder}

	actualError := botProcessSubject.SendLine("hello")

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "hello\n", stdinRecorder.String())
}

func TestSendLineWritesNewlineForEmptyPayload(testingObject *testing.T) {
	stdinRecorder := &recordingWriteCloser{}
	botProcessSubject := &BotProcess{stdin: stdinRecorder}

	actualError := botProcessSubject.SendLine("")

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "\n", stdinRecorder.String())
}

func TestSendLineWrapsStdinWriteError(testingObject *testing.T) {
	expectedError := errors.New("stdin already closed")
	stdinRecorder := &recordingWriteCloser{writeError: expectedError}
	botProcessSubject := &BotProcess{stdin: stdinRecorder}

	actualError := botProcessSubject.SendLine("hello")

	assertErrorIs(testingObject, expectedError, actualError)
	assertErrorContains(testingObject, actualError, "write to process stdin")
}

func TestStderrReturnsContentWithinLimit(testingObject *testing.T) {
	botProcessSubject := &BotProcess{stderrBuffer: newBoundedBuffer(maxStderrBytes)}

	actualWrittenLength, actualError := botProcessSubject.stderrBuffer.Write([]byte("traceback"))

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, len("traceback"), actualWrittenLength)
	assertStringEquals(testingObject, "traceback", botProcessSubject.Stderr())
}

func TestStderrTruncatesOutputAtMaximumStderrBytes(testingObject *testing.T) {
	exactContent := strings.Repeat("e", maxStderrBytes)
	overflowContent := exactContent + "overflow"
	botProcessSubject := &BotProcess{stderrBuffer: newBoundedBuffer(maxStderrBytes)}

	actualWrittenLength, actualError := botProcessSubject.stderrBuffer.Write([]byte(overflowContent))

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, len(overflowContent), actualWrittenLength)
	assertStringEquals(testingObject, exactContent, botProcessSubject.Stderr())
}

func TestCloseInvokesCleanupOnlyOnce(testingObject *testing.T) {
	var cleanupCallCount atomic.Int64
	botProcessSubject := &BotProcess{cleanup: func() { cleanupCallCount.Add(1) }}

	botProcessSubject.Close()
	botProcessSubject.Close()
	botProcessSubject.Close()

	assertIntegerEquals(testingObject, 1, int(cleanupCallCount.Load()))
}

func TestCloseIsSafeUnderConcurrentCalls(testingObject *testing.T) {
	const callerCount = 64

	var cleanupCallCount atomic.Int64
	botProcessSubject := &BotProcess{cleanup: func() { cleanupCallCount.Add(1) }}
	waitGroup := &sync.WaitGroup{}
	startSignal := make(chan struct{})

	for callerIndex := 0; callerIndex < callerCount; callerIndex++ {
		waitGroup.Add(1)
		go closeBotProcess(waitGroup, startSignal, botProcessSubject)
	}

	close(startSignal)
	waitGroup.Wait()

	assertIntegerEquals(testingObject, 1, int(cleanupCallCount.Load()))
}

func TestCloseDoesNotPanicWhenCleanupIsNil(testingObject *testing.T) {
	botProcessSubject := &BotProcess{stderrBuffer: newBoundedBuffer(maxStderrBytes)}

	botProcessSubject.Close()
	botProcessSubject.Close()

	assertStringEquals(testingObject, "", botProcessSubject.Stderr())
}

// === === === === === === === === === === === === === === === === ===
// Environment configuration validation
// === === === === === === === === === === === === === === === === ===

func TestSandboxEnvironmentToDockerConfigsRejectsInvalidValues(testingObject *testing.T) {
	testCases := []struct {
		name              string
		environmentConfig SandboxEnvironmentConfig
		expectedError     error
	}{
		{
			name:              "rejects empty image name",
			environmentConfig: SandboxEnvironmentConfig{},
			expectedError:     ErrEmptyImageName,
		},
		{
			name:              "rejects whitespace only image name",
			environmentConfig: SandboxEnvironmentConfig{ImageName: "   "},
			expectedError:     ErrEmptyImageName,
		},
		{
			name:              "rejects negative memory limit",
			environmentConfig: SandboxEnvironmentConfig{ImageName: "image", MemoryLimitMB: -1},
			expectedError:     ErrInvalidMemoryLimit,
		},
		{
			name:              "rejects negative cpu quota",
			environmentConfig: SandboxEnvironmentConfig{ImageName: "image", CPUQuotaCores: -0.5},
			expectedError:     ErrInvalidCPUQuota,
		},
		{
			name:              "rejects negative process limit",
			environmentConfig: SandboxEnvironmentConfig{ImageName: "image", MaxProcessCount: -1},
			expectedError:     ErrInvalidPidsLimit,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			_, _, actualError := testCase.environmentConfig.toDockerConfigs()

			assertErrorIs(testingObject, testCase.expectedError, actualError)
		})
	}
}

func TestSandboxEnvironmentToDockerConfigsBuildsResourceLimits(testingObject *testing.T) {
	environmentConfig := SandboxEnvironmentConfig{
		Name:            "python",
		ImageName:       "python:3.13-slim",
		WorkingDir:      "/custom",
		EntryFileName:   "main.py",
		Cmd:             []string{"python3", "main.py"},
		MemoryLimitMB:   128,
		CPUQuotaCores:   0.5,
		MaxProcessCount: 64,
		NetworkDisabled: true,
	}

	containerConfig, hostConfig, actualError := environmentConfig.toDockerConfigs()

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "python:3.13-slim", containerConfig.Image)
	assertStringEquals(testingObject, "/custom", containerConfig.WorkingDir)
	assertStringSliceEquals(testingObject, []string{"python3", "main.py"}, containerConfig.Cmd)
	assertBooleanEquals(testingObject, true, containerConfig.NetworkDisabled)
	assertBooleanEquals(testingObject, false, containerConfig.Tty)
	assertIntegerEquals(testingObject, 128*bytesPerMB, int(hostConfig.Resources.Memory))
	assertIntegerEquals(testingObject, 128*bytesPerMB, int(hostConfig.Resources.MemorySwap))
	assertIntegerEquals(testingObject, 500_000_000, int(hostConfig.Resources.NanoCPUs))
	assertBooleanEquals(testingObject, true, hostConfig.Resources.PidsLimit != nil)
	assertIntegerEquals(testingObject, 64, int(*hostConfig.Resources.PidsLimit))
	assertStringEquals(testingObject, "none", string(hostConfig.NetworkMode))
}

func TestSandboxEnvironmentToDockerConfigsOmitsZeroLimits(testingObject *testing.T) {
	environmentConfig := SandboxEnvironmentConfig{ImageName: "image"}

	containerConfig, hostConfig, actualError := environmentConfig.toDockerConfigs()

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, defaultWorkingDir, containerConfig.WorkingDir)
	assertStringSliceEquals(testingObject, []string{"sleep", "infinity"}, containerConfig.Cmd)
	assertBooleanEquals(testingObject, false, containerConfig.NetworkDisabled)
	assertIntegerEquals(testingObject, 0, int(hostConfig.Resources.Memory))
	assertIntegerEquals(testingObject, 0, int(hostConfig.Resources.MemorySwap))
	assertIntegerEquals(testingObject, 0, int(hostConfig.Resources.NanoCPUs))
	assertBooleanEquals(testingObject, true, hostConfig.Resources.PidsLimit == nil)
	assertStringEquals(testingObject, "", string(hostConfig.NetworkMode))
}

func TestSandboxEnvironmentToDockerConfigsAcceptsMinimumLimits(testingObject *testing.T) {
	environmentConfig := SandboxEnvironmentConfig{
		ImageName:       "image",
		MemoryLimitMB:   1,
		CPUQuotaCores:   0,
		MaxProcessCount: 0,
	}

	_, hostConfig, actualError := environmentConfig.toDockerConfigs()

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, bytesPerMB, int(hostConfig.Resources.Memory))
	assertIntegerEquals(testingObject, bytesPerMB, int(hostConfig.Resources.MemorySwap))
	assertIntegerEquals(testingObject, 0, int(hostConfig.Resources.NanoCPUs))
	assertBooleanEquals(testingObject, true, hostConfig.Resources.PidsLimit == nil)
}

func TestSandboxEnvironmentResolvesDefaultWorkingDirectoryAndCommand(testingObject *testing.T) {
	testCases := []struct {
		name               string
		workingDir         string
		command            []string
		expectedWorkingDir string
		expectedCommand    []string
	}{
		{
			name:               "uses default working directory when empty",
			workingDir:         "",
			command:            nil,
			expectedWorkingDir: defaultWorkingDir,
			expectedCommand:    []string{"sleep", "infinity"},
		},
		{
			name:               "uses default command when command is nil",
			workingDir:         "/custom",
			command:            nil,
			expectedWorkingDir: "/custom",
			expectedCommand:    []string{"sleep", "infinity"},
		},
		{
			name:               "uses default command when command is empty slice",
			workingDir:         "/custom",
			command:            []string{},
			expectedWorkingDir: "/custom",
			expectedCommand:    []string{"sleep", "infinity"},
		},
		{
			name:               "preserves custom working directory and command",
			workingDir:         "/custom",
			command:            []string{"run"},
			expectedWorkingDir: "/custom",
			expectedCommand:    []string{"run"},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			environmentConfig := SandboxEnvironmentConfig{WorkingDir: testCase.workingDir, Cmd: testCase.command}

			actualWorkingDir := environmentConfig.resolvedWorkingDir()
			actualCommand := environmentConfig.resolvedCmd()

			assertStringEquals(testingObject, testCase.expectedWorkingDir, actualWorkingDir)
			assertStringSliceEquals(testingObject, testCase.expectedCommand, actualCommand)
		})
	}
}

func TestSandboxEnvironmentToDockerConfigsRejectsOverflowingMemoryLimit(testingObject *testing.T) {
	environmentConfig := SandboxEnvironmentConfig{ImageName: "image", MemoryLimitMB: math.MaxInt64}

	_, hostConfig, actualError := environmentConfig.toDockerConfigs()

	if actualError == nil {
		testingObject.Fatalf(
			"BUG_REPORT: MemoryLimitMB %d must be rejected with ErrInvalidMemoryLimit, but no error was returned with Memory=%d and MemorySwap=%d",
			int64(math.MaxInt64),
			hostConfig.Resources.Memory,
			hostConfig.Resources.MemorySwap,
		)
	}
	assertErrorIs(testingObject, ErrInvalidMemoryLimit, actualError)
}

// === === === === === === === === === === === === === === === === ===
// Docker container lifecycle
// === === === === === === === === === === === === === === === === ===

func TestPoolCreateContainerReturnsConfigurationErrorBeforeDockerCall(testingObject *testing.T) {
	sandboxPool := &Pool{environment: SandboxEnvironmentConfig{}}

	_, actualError := sandboxPool.createContainer(context.Background())

	assertErrorIs(testingObject, ErrEmptyImageName, actualError)
}

func TestPoolCreateWarmContainerPropagatesConfigurationError(testingObject *testing.T) {
	sandboxPool := &Pool{environment: SandboxEnvironmentConfig{}}

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorIs(testingObject, ErrEmptyImageName, actualError)
}

func TestPoolCreateContainerReturnsCreatedIdentifier(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithDefaultDockerBehavior)

	actualIdentifier, actualError := sandboxPool.createContainer(context.Background())

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "container-123", actualIdentifier)
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 1, len(recordedRequests))
	assertStringEquals(testingObject, http.MethodPost, recordedRequests[0].method)
	assertStringEquals(testingObject, "/v1.45/containers/create", recordedRequests[0].path)
	actualCreateRequest := decodeContainerCreateBody(testingObject, recordedRequests[0].bodyContent)
	assertStringEquals(testingObject, "test-image", actualCreateRequest.Image)
	assertStringEquals(testingObject, "/workspace", actualCreateRequest.WorkingDir)
	assertStringSliceEquals(testingObject, []string{"sleep", "infinity"}, actualCreateRequest.Cmd)
	assertIntegerEquals(testingObject, 0, int(actualCreateRequest.HostConfig.Memory))
	assertStringEquals(testingObject, "", actualCreateRequest.HostConfig.NetworkMode)
}

func TestPoolCreateContainerWrapsDockerFailure(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithCreateFailure)

	_, actualError := sandboxPool.createContainer(context.Background())

	assertErrorContains(testingObject, actualError, "create test container")
	assertErrorContains(testingObject, actualError, "docker daemon failure")
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 1, len(recordedRequests))
	assertStringEquals(testingObject, http.MethodPost, recordedRequests[0].method)
	assertStringEquals(testingObject, "/v1.45/containers/create", recordedRequests[0].path)
}

func TestPoolStartContainerWrapsDockerFailure(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithStartFailure)

	actualError := sandboxPool.startContainer(context.Background(), "container-123")

	assertErrorContains(testingObject, actualError, "start test container")
	assertErrorContains(testingObject, actualError, "docker daemon failure")
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 1, len(recordedRequests))
	assertStringEquals(testingObject, http.MethodPost, recordedRequests[0].method)
	assertStringEquals(testingObject, "/v1.45/containers/container-123/start", recordedRequests[0].path)
}

func TestPoolCreateWarmContainerReturnsStartedSandbox(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithDefaultDockerBehavior)

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "container-123", actualSandbox.ID)
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 2, len(recordedRequests))
	assertStringEquals(testingObject, http.MethodPost, recordedRequests[0].method)
	assertStringEquals(testingObject, "/v1.45/containers/create", recordedRequests[0].path)
	assertStringEquals(testingObject, http.MethodPost, recordedRequests[1].method)
	assertStringEquals(testingObject, "/v1.45/containers/container-123/start", recordedRequests[1].path)
}

func TestPoolCreateWarmContainerRemovesContainerWhenStartFails(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithStartFailure)

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorContains(testingObject, actualError, "start test container")
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 3, len(recordedRequests))
	assertStringEquals(testingObject, "/v1.45/containers/create", recordedRequests[0].path)
	assertStringEquals(testingObject, "/v1.45/containers/container-123/start", recordedRequests[1].path)
	assertStringEquals(testingObject, http.MethodDelete, recordedRequests[2].method)
	assertStringEquals(testingObject, "/v1.45/containers/container-123", recordedRequests[2].path)
	assertStringEquals(testingObject, "force=1", recordedRequests[2].rawQuery)
}

func TestPoolCleanupContainerForceRemovesContainer(testingObject *testing.T) {
	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithDefaultDockerBehavior)

	sandboxPool.cleanupContainer("container-123")

	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, 1, len(recordedRequests))
	assertStringEquals(testingObject, http.MethodDelete, recordedRequests[0].method)
	assertStringEquals(testingObject, "/v1.45/containers/container-123", recordedRequests[0].path)
	assertStringEquals(testingObject, "force=1", recordedRequests[0].rawQuery)
}

func TestPoolDestroyAllWithNoTargetsReturnsNil(testingObject *testing.T) {
	sandboxPool := &Pool{}

	nilTargetsError := sandboxPool.destroyAll(context.Background(), nil)
	emptyTargetsError := sandboxPool.destroyAll(context.Background(), []*Sandbox{})

	assertNoError(testingObject, nilTargetsError)
	assertNoError(testingObject, emptyTargetsError)
}

func TestPoolDestroyAllAggregatesConcurrentRemovalErrors(testingObject *testing.T) {
	const targetCount = 8

	sandboxPool, transport := newFakeDockerPool(testingObject, validTestEnvironmentConfig(), respondWithRemoveFailure)
	targets := createTestSandboxes(targetCount)

	actualError := sandboxPool.destroyAll(context.Background(), targets)

	assertBooleanEquals(testingObject, true, actualError != nil)
	for targetIndex := 0; targetIndex < targetCount; targetIndex++ {
		assertBooleanEquals(testingObject, strings.Contains(actualError.Error(), fmt.Sprintf("container-%d", targetIndex)), true)
	}
	recordedRequests := transport.recordedRequestSnapshot()
	assertIntegerEquals(testingObject, targetCount, len(recordedRequests))
	for recordedIndex := 0; recordedIndex < len(recordedRequests); recordedIndex++ {
		assertStringEquals(testingObject, http.MethodDelete, recordedRequests[recordedIndex].method)
		assertStringEquals(testingObject, "force=1", recordedRequests[recordedIndex].rawQuery)
	}
}

// === === === === === === === === === === === === === === === === ===
// Docker test doubles
// === === === === === === === === === === === === === === === === ===

type recordedDockerRequest struct {
	method      string
	path        string
	rawQuery    string
	bodyContent []byte
}

type fakeDockerTransport struct {
	lock             sync.Mutex
	recordedRequests []recordedDockerRequest
	responder        func(requestIndex int, request *http.Request) *http.Response
}

func (transport *fakeDockerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	var bodyContent []byte
	if request.Body != nil {
		bodyContent, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(bodyContent))
	}

	transport.lock.Lock()
	requestIndex := len(transport.recordedRequests)
	transport.recordedRequests = append(transport.recordedRequests, recordedDockerRequest{
		method:      request.Method,
		path:        request.URL.Path,
		rawQuery:    request.URL.RawQuery,
		bodyContent: bodyContent,
	})
	transport.lock.Unlock()

	return transport.responder(requestIndex, request), nil
}

func (transport *fakeDockerTransport) recordedRequestSnapshot() []recordedDockerRequest {
	transport.lock.Lock()
	defer transport.lock.Unlock()

	snapshot := make([]recordedDockerRequest, len(transport.recordedRequests))
	copy(snapshot, transport.recordedRequests)
	return snapshot
}

func newFakeDockerPool(testingObject *testing.T, environmentConfig SandboxEnvironmentConfig, responder func(requestIndex int, request *http.Request) *http.Response) (*Pool, *fakeDockerTransport) {
	transport := &fakeDockerTransport{responder: responder}
	dockerClient, actualError := client.NewClientWithOpts(
		client.WithHost("http://docker.test"),
		client.WithVersion("1.45"),
		client.WithHTTPClient(&http.Client{Transport: transport}),
	)
	if actualError != nil {
		testingObject.Fatalf("create fake docker client: %v", actualError)
	}

	testingObject.Cleanup(func() { _ = dockerClient.Close() })
	return &Pool{client: dockerClient, environment: environmentConfig}, transport
}

type capturedContainerCreateRequest struct {
	Image      string   `json:"Image"`
	WorkingDir string   `json:"WorkingDir"`
	Cmd        []string `json:"Cmd"`
	HostConfig struct {
		Memory      int64  `json:"Memory"`
		MemorySwap  int64  `json:"MemorySwap"`
		NanoCPUs    int64  `json:"NanoCPUs"`
		PidsLimit   *int64 `json:"PidsLimit"`
		NetworkMode string `json:"NetworkMode"`
	} `json:"HostConfig"`
}

type capturedExecCreateRequest struct {
	WorkingDir   string   `json:"WorkingDir"`
	Cmd          []string `json:"Cmd"`
	AttachStdin  bool     `json:"AttachStdin"`
	AttachStdout bool     `json:"AttachStdout"`
	AttachStderr bool     `json:"AttachStderr"`
	Tty          bool     `json:"Tty"`
}

func decodeContainerCreateRequest(request *http.Request) (capturedContainerCreateRequest, error) {
	var captured capturedContainerCreateRequest
	bodyContent, readError := io.ReadAll(request.Body)
	if readError != nil {
		return captured, readError
	}
	return captured, json.Unmarshal(bodyContent, &captured)
}

func decodeContainerCreateBody(testingObject *testing.T, bodyContent []byte) capturedContainerCreateRequest {
	testingObject.Helper()

	var captured capturedContainerCreateRequest
	if actualError := json.Unmarshal(bodyContent, &captured); actualError != nil {
		testingObject.Fatalf("decode container create body: %v", actualError)
	}
	return captured
}

func decodeExecCreateRequest(request *http.Request) (capturedExecCreateRequest, error) {
	var captured capturedExecCreateRequest
	bodyContent, readError := io.ReadAll(request.Body)
	if readError != nil {
		return captured, readError
	}
	return captured, json.Unmarshal(bodyContent, &captured)
}

func isContainerCreateRequest(request *http.Request) bool {
	return request.Method == http.MethodPost && request.URL.Path == "/v1.45/containers/create"
}

func extractDockerContainerIdentifier(requestPath string, suffix string) (string, bool) {
	const containersPrefix = "/v1.45/containers/"
	if !strings.HasPrefix(requestPath, containersPrefix) || !strings.HasSuffix(requestPath, suffix) {
		return "", false
	}
	containerIdentifier := strings.TrimSuffix(strings.TrimPrefix(requestPath, containersPrefix), suffix)
	if containerIdentifier == "" || strings.Contains(containerIdentifier, "/") {
		return "", false
	}
	return containerIdentifier, true
}

func extractDockerExecIdentifier(requestPath string) (string, bool) {
	const (
		execPrefix = "/v1.45/exec/"
		execSuffix = "/start"
	)
	if !strings.HasPrefix(requestPath, execPrefix) || !strings.HasSuffix(requestPath, execSuffix) {
		return "", false
	}
	execIdentifier := strings.TrimSuffix(strings.TrimPrefix(requestPath, execPrefix), execSuffix)
	if execIdentifier == "" || strings.Contains(execIdentifier, "/") {
		return "", false
	}
	return execIdentifier, true
}

func isValidTestContainerCreateRequest(captured capturedContainerCreateRequest) bool {
	return captured.Image == "test-image" &&
		captured.WorkingDir == "/workspace" &&
		slices.Equal(captured.Cmd, []string{"sleep", "infinity"}) &&
		captured.HostConfig.Memory == 0 &&
		captured.HostConfig.NetworkMode == ""
}

func isValidTestExecCreateRequest(captured capturedExecCreateRequest) bool {
	return captured.WorkingDir == "/workspace" &&
		slices.Equal(captured.Cmd, []string{"python3", "main.py"}) &&
		captured.AttachStdin &&
		captured.AttachStdout &&
		captured.AttachStderr &&
		!captured.Tty
}

func newDockerJSONResponse(request *http.Request, statusCode int, bodyContent string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Status:     http.StatusText(statusCode),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(bodyContent)),
		Request:    request,
	}
}

func respondWithDefaultDockerBehavior(_ int, request *http.Request) *http.Response {
	if isContainerCreateRequest(request) {
		capturedRequest, decodeError := decodeContainerCreateRequest(request)
		if decodeError != nil || !isValidTestContainerCreateRequest(capturedRequest) {
			return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"invalid container create request"}`)
		}
		return newDockerJSONResponse(request, http.StatusCreated, `{"Id":"container-123","Warnings":[]}`)
	}
	if request.Method == http.MethodPost {
		if containerIdentifier, isStartRequest := extractDockerContainerIdentifier(request.URL.Path, "/start"); isStartRequest && containerIdentifier == "container-123" {
			return newDockerJSONResponse(request, http.StatusNoContent, "")
		}
	}
	if request.Method == http.MethodDelete {
		if _, isRemoveRequest := extractDockerContainerIdentifier(request.URL.Path, ""); isRemoveRequest && request.URL.Query().Get("force") == "1" {
			return newDockerJSONResponse(request, http.StatusNoContent, "")
		}
	}
	return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"unexpected docker request"}`)
}

func respondWithCreateFailure(_ int, request *http.Request) *http.Response {
	if !isContainerCreateRequest(request) {
		return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"unexpected docker request"}`)
	}
	capturedRequest, decodeError := decodeContainerCreateRequest(request)
	if decodeError != nil || !isValidTestContainerCreateRequest(capturedRequest) {
		return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"invalid container create request"}`)
	}
	return newDockerJSONResponse(request, http.StatusInternalServerError, `{"message":"docker daemon failure"}`)
}

func respondWithStartFailure(_ int, request *http.Request) *http.Response {
	if isContainerCreateRequest(request) {
		return respondWithDefaultDockerBehavior(0, request)
	}
	if request.Method == http.MethodPost {
		if containerIdentifier, isStartRequest := extractDockerContainerIdentifier(request.URL.Path, "/start"); isStartRequest && containerIdentifier == "container-123" {
			return newDockerJSONResponse(request, http.StatusInternalServerError, `{"message":"docker daemon failure"}`)
		}
	}
	return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"unexpected docker request"}`)
}

func respondWithRemoveFailure(_ int, request *http.Request) *http.Response {
	if request.Method == http.MethodDelete {
		if _, isRemoveRequest := extractDockerContainerIdentifier(request.URL.Path, ""); isRemoveRequest && request.URL.Query().Get("force") == "1" {
			return newDockerJSONResponse(request, http.StatusInternalServerError, `{"message":"docker daemon failure"}`)
		}
	}
	return newDockerJSONResponse(request, http.StatusNotFound, `{"message":"unexpected docker request"}`)
}

func validTestEnvironmentConfig() SandboxEnvironmentConfig {
	return SandboxEnvironmentConfig{Name: "test", ImageName: "test-image"}
}

func createTestSandboxes(targetCount int) []*Sandbox {
	targets := make([]*Sandbox, 0, targetCount)
	for targetIndex := 0; targetIndex < targetCount; targetIndex++ {
		targets = append(targets, &Sandbox{ID: fmt.Sprintf("container-%d", targetIndex)})
	}
	return targets
}

// === === === === === === === === === === === === === === === === ===
// Bot process test doubles
// === === === === === === === === === === === === === === === === ===

type recordingWriteCloser struct {
	lock           sync.Mutex
	writtenContent bytes.Buffer
	writeError     error
}

func (recorder *recordingWriteCloser) Write(data []byte) (int, error) {
	recorder.lock.Lock()
	defer recorder.lock.Unlock()

	if recorder.writeError != nil {
		return 0, recorder.writeError
	}
	return recorder.writtenContent.Write(data)
}

func (recorder *recordingWriteCloser) Close() error {
	return nil
}

func (recorder *recordingWriteCloser) String() string {
	recorder.lock.Lock()
	defer recorder.lock.Unlock()

	return recorder.writtenContent.String()
}

type failingReader struct {
	errorToReturn error
}

func (reader failingReader) Read(_ []byte) (int, error) {
	return 0, reader.errorToReturn
}

// === === === === === === === === === === === === === === === === ===
// Shared test helpers
// === === === === === === === === === === === === === === === === ===

func readAllLines(testingObject *testing.T, botProcess *BotProcess) []string {
	collectedLines := make([]string, 0)
	for {
		actualLine, actualError := botProcess.ReadLine(context.Background())
		if errors.Is(actualError, io.EOF) {
			return collectedLines
		}
		assertNoError(testingObject, actualError)
		collectedLines = append(collectedLines, actualLine)
	}
}

func closeBotProcess(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, botProcess *BotProcess) {
	defer waitGroup.Done()
	<-startSignal

	botProcess.Close()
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
