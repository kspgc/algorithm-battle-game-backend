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
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/docker/docker/client"
)

func TestStartStdoutLineReaderReturnsExpectedLines(testingObject *testing.T) {
	testCases := []struct {
		name          string
		outputContent string
		expectedLines []string
	}{
		{name: "reads newline terminated lines", outputContent: "alpha\nbeta\n", expectedLines: []string{"alpha", "beta"}},
		{name: "reads final line without trailing newline", outputContent: "alpha\nbeta", expectedLines: []string{"alpha", "beta"}},
		{name: "trims surrounding whitespace and keeps blank lines", outputContent: "  alpha  \n\tbeta\t\n\n", expectedLines: []string{"alpha", "beta", ""}},
		{name: "returns no lines for empty output", outputContent: "", expectedLines: []string{}},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			stopSignal := make(chan struct{})
			botProcessSubject := &BotProcess{stdoutLines: startStdoutLineReader(strings.NewReader(testCase.outputContent), stopSignal)}

			actualLines := readAllLines(testingObject, botProcessSubject)

			assertStringSliceEquals(testingObject, testCase.expectedLines, actualLines)
		})
	}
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

func TestPublishLineResult(testingObject *testing.T) {
	testCases := []struct {
		name                 string
		closeStopSignal      bool
		expectedWasPublished bool
		expectedContent      string
	}{
		{name: "reports false when stop signal is closed", closeStopSignal: true, expectedWasPublished: false},
		{name: "publishes result when stop signal is open", closeStopSignal: false, expectedWasPublished: true, expectedContent: "alpha"},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			stopSignal := make(chan struct{})
			lineChannel := make(chan lineReadResult, 1)
			if testCase.closeStopSignal {
				close(stopSignal)
				lineChannel = make(chan lineReadResult)
			}

			wasPublished := publishLineResult(lineChannel, stopSignal, lineReadResult{content: "alpha"})

			assertBooleanEquals(testingObject, testCase.expectedWasPublished, wasPublished)
			if testCase.expectedWasPublished {
				assertStringEquals(testingObject, testCase.expectedContent, (<-lineChannel).content)
			}
		})
	}
}

func TestSendLineWritesPayload(testingObject *testing.T) {
	testCases := []struct {
		name           string
		payload        string
		expectedOutput string
	}{
		{name: "writes payload with trailing newline", payload: "hello", expectedOutput: "hello\n"},
		{name: "writes newline for empty payload", payload: "", expectedOutput: "\n"},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			stdinRecorder := &recordingWriteCloser{}
			botProcessSubject := &BotProcess{stdin: stdinRecorder}

			actualError := botProcessSubject.SendLine(testCase.payload)

			assertNoError(testingObject, actualError)
			assertStringEquals(testingObject, testCase.expectedOutput, stdinRecorder.String())
		})
	}
}

func TestSendLineWrapsStdinWriteError(testingObject *testing.T) {
	expectedError := errors.New("stdin already closed")
	stdinRecorder := &recordingWriteCloser{writeError: expectedError}
	botProcessSubject := &BotProcess{stdin: stdinRecorder}

	actualError := botProcessSubject.SendLine("hello")

	assertErrorIs(testingObject, expectedError, actualError)
	assertErrorContains(testingObject, actualError, "write to process stdin")
}

func TestStderrContent(testingObject *testing.T) {
	maximumContent := strings.Repeat("e", maxStderrBytes)
	testCases := []struct {
		name            string
		contentToWrite  string
		expectedContent string
	}{
		{name: "stores stderr content within limit", contentToWrite: "traceback", expectedContent: "traceback"},
		{name: "stores exactly the maximum stderr content", contentToWrite: maximumContent, expectedContent: maximumContent},
		{name: "truncates stderr content beyond the limit", contentToWrite: maximumContent + "overflow", expectedContent: maximumContent},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			botProcessSubject := &BotProcess{stderrBuffer: newBoundedBuffer(maxStderrBytes)}

			actualWrittenLength, actualError := botProcessSubject.stderrBuffer.Write([]byte(testCase.contentToWrite))

			assertNoError(testingObject, actualError)
			assertIntegerEquals(testingObject, len(testCase.contentToWrite), actualWrittenLength)
			assertStringEquals(testingObject, testCase.expectedContent, botProcessSubject.Stderr())
		})
	}
}

func TestCloseIsIdempotent(testingObject *testing.T) {
	testCases := []struct {
		name              string
		useNilCleanup     bool
		expectedCallCount int
	}{
		{name: "does not panic when cleanup is nil", useNilCleanup: true, expectedCallCount: 0},
		{name: "invokes cleanup only once", useNilCleanup: false, expectedCallCount: 1},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			var cleanupCallCount atomic.Int64
			botProcessSubject := &BotProcess{stderrBuffer: newBoundedBuffer(maxStderrBytes)}
			if !testCase.useNilCleanup {
				botProcessSubject.cleanup = func() { cleanupCallCount.Add(1) }
			}

			botProcessSubject.Close()
			botProcessSubject.Close()
			botProcessSubject.Close()

			assertIntegerEquals(testingObject, testCase.expectedCallCount, int(cleanupCallCount.Load()))
		})
	}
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

func TestSandboxEnvironmentToDockerConfigsRejectsInvalidValues(testingObject *testing.T) {
	testCases := []struct {
		name              string
		environmentConfig SandboxEnvironmentConfig
		expectedError     error
	}{
		{name: "rejects empty image name", environmentConfig: SandboxEnvironmentConfig{}, expectedError: ErrEmptyImageName},
		{name: "rejects whitespace only image name", environmentConfig: SandboxEnvironmentConfig{ImageName: "   "}, expectedError: ErrEmptyImageName},
		{name: "rejects negative memory limit", environmentConfig: SandboxEnvironmentConfig{ImageName: "image", MemoryLimitMB: -1}, expectedError: ErrInvalidMemoryLimit},
		{name: "rejects negative cpu quota", environmentConfig: SandboxEnvironmentConfig{ImageName: "image", CPUQuotaCores: -0.5}, expectedError: ErrInvalidCPUQuota},
		{name: "rejects negative process limit", environmentConfig: SandboxEnvironmentConfig{ImageName: "image", MaxProcessCount: -1}, expectedError: ErrInvalidPidsLimit},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			_, _, actualError := testCase.environmentConfig.toDockerConfigs()

			assertErrorIs(testingObject, testCase.expectedError, actualError)
		})
	}
}

func TestSandboxEnvironmentToDockerConfigs(testingObject *testing.T) {
	testCases := []struct {
		name                string
		environmentConfig   SandboxEnvironmentConfig
		expectedImage       string
		expectedWorkingDir  string
		expectedCommand     []string
		expectedMemory      int64
		expectedNanoCPUs    int64
		expectedPidsLimit   *int64
		expectedNetworkMode string
	}{
		{
			name:                "uses defaults and omits zero limits",
			environmentConfig:   SandboxEnvironmentConfig{ImageName: "image"},
			expectedImage:       "image",
			expectedWorkingDir:  defaultWorkingDir,
			expectedCommand:     []string{"sleep", "infinity"},
			expectedNetworkMode: "",
		},
		{
			name: "builds full resource limits",
			environmentConfig: SandboxEnvironmentConfig{
				ImageName: "python:3.13-slim", WorkingDir: "/custom", Cmd: []string{"python3", "main.py"},
				MemoryLimitMB: 128, CPUQuotaCores: 0.5, MaxProcessCount: 64, NetworkDisabled: true,
			},
			expectedImage:       "python:3.13-slim",
			expectedWorkingDir:  "/custom",
			expectedCommand:     []string{"python3", "main.py"},
			expectedMemory:      128 * bytesPerMB,
			expectedNanoCPUs:    500_000_000,
			expectedPidsLimit:   int64Pointer(64),
			expectedNetworkMode: "none",
		},
		{
			name:                "accepts minimum memory limit without other limits",
			environmentConfig:   SandboxEnvironmentConfig{ImageName: "image", MemoryLimitMB: 1},
			expectedImage:       "image",
			expectedWorkingDir:  defaultWorkingDir,
			expectedCommand:     []string{"sleep", "infinity"},
			expectedMemory:      bytesPerMB,
			expectedNetworkMode: "",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			containerConfig, hostConfig, actualError := testCase.environmentConfig.toDockerConfigs()

			assertNoError(testingObject, actualError)
			assertStringEquals(testingObject, testCase.expectedImage, containerConfig.Image)
			assertStringEquals(testingObject, testCase.expectedWorkingDir, containerConfig.WorkingDir)
			assertStringSliceEquals(testingObject, testCase.expectedCommand, containerConfig.Cmd)
			assertBooleanEquals(testingObject, testCase.environmentConfig.NetworkDisabled, containerConfig.NetworkDisabled)
			assertBooleanEquals(testingObject, false, containerConfig.Tty)
			assertIntegerEquals(testingObject, int(testCase.expectedMemory), int(hostConfig.Resources.Memory))
			assertIntegerEquals(testingObject, int(testCase.expectedMemory), int(hostConfig.Resources.MemorySwap))
			assertIntegerEquals(testingObject, int(testCase.expectedNanoCPUs), int(hostConfig.Resources.NanoCPUs))
			assertBooleanEquals(testingObject, testCase.expectedPidsLimit != nil, hostConfig.Resources.PidsLimit != nil)
			if testCase.expectedPidsLimit != nil {
				assertIntegerEquals(testingObject, int(*testCase.expectedPidsLimit), int(*hostConfig.Resources.PidsLimit))
			}
			assertStringEquals(testingObject, testCase.expectedNetworkMode, string(hostConfig.NetworkMode))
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

func TestPoolCreateWarmContainerReturnsStartedSandbox(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	sandboxPool := &Pool{client: newFakeDockerLifecycleClient(testingObject, lifecycle), environment: validTestEnvironmentConfig()}

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "container-1", actualSandbox.ID)
	actualCreateRequests := lifecycle.createRequestSnapshot()
	assertIntegerEquals(testingObject, 1, len(actualCreateRequests))
	assertTestContainerCreateRequest(testingObject, actualCreateRequests[0])
	assertStringSliceEquals(testingObject, []string{"container-1"}, lifecycle.startedIdentifierSnapshot())
}

func TestPoolCreateWarmContainerWrapsDockerFailures(testingObject *testing.T) {
	testCases := []struct {
		name                       string
		createStatusCode           int
		startStatusCode            int
		expectedFragments          []string
		expectedStartedIdentifiers []string
		expectedRemovedIdentifiers []string
	}{
		{
			name:              "wraps container create failure",
			createStatusCode:  http.StatusInternalServerError,
			expectedFragments: []string{"create test container", "create failure"},
		},
		{
			name:                       "wraps container start failure",
			startStatusCode:            http.StatusInternalServerError,
			expectedFragments:          []string{"start test container", "start failure"},
			expectedStartedIdentifiers: []string{"container-1"},
			expectedRemovedIdentifiers: []string{"container-1"},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			lifecycle := &fakeDockerLifecycle{createStatusCode: testCase.createStatusCode, startStatusCode: testCase.startStatusCode}
			sandboxPool := &Pool{client: newFakeDockerLifecycleClient(testingObject, lifecycle), environment: validTestEnvironmentConfig()}

			actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

			assertBooleanEquals(testingObject, true, actualSandbox == nil)
			for _, expectedFragment := range testCase.expectedFragments {
				assertErrorContains(testingObject, actualError, expectedFragment)
			}
			if testCase.expectedStartedIdentifiers != nil {
				assertStringSliceEquals(testingObject, testCase.expectedStartedIdentifiers, lifecycle.startedIdentifierSnapshot())
			}
			if testCase.expectedRemovedIdentifiers != nil {
				assertStringSliceEquals(testingObject, testCase.expectedRemovedIdentifiers, lifecycle.removedIdentifierSnapshot())
			}
		})
	}
}

func TestPoolCreateWarmContainerPropagatesConfigurationError(testingObject *testing.T) {
	sandboxPool := &Pool{environment: SandboxEnvironmentConfig{}}

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorIs(testingObject, ErrEmptyImageName, actualError)
}

func TestPoolCreateWarmContainerRemovesContainerWhenStartFails(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{startStatusCode: http.StatusInternalServerError}
	sandboxPool := &Pool{client: newFakeDockerLifecycleClient(testingObject, lifecycle), environment: validTestEnvironmentConfig()}

	actualSandbox, actualError := sandboxPool.createWarmContainer(context.Background())

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorContains(testingObject, actualError, "start test container")
	assertStringSliceEquals(testingObject, []string{"container-1"}, lifecycle.startedIdentifierSnapshot())
	assertStringSliceEquals(testingObject, []string{"container-1"}, lifecycle.removedIdentifierSnapshot())
}

func TestPoolDestroyAll(testingObject *testing.T) {
	testingObject.Run("returns nil without targets", func(testingObject *testing.T) {
		sandboxPool := &Pool{}

		nilTargetsError := sandboxPool.destroyAll(context.Background(), nil)
		emptyTargetsError := sandboxPool.destroyAll(context.Background(), []*Sandbox{})

		assertNoError(testingObject, nilTargetsError)
		assertNoError(testingObject, emptyTargetsError)
	})

	testingObject.Run("aggregates concurrent removal errors", func(testingObject *testing.T) {
		const targetCount = 8

		lifecycle := &fakeDockerLifecycle{removeStatusCode: http.StatusInternalServerError}
		sandboxPool := &Pool{client: newFakeDockerLifecycleClient(testingObject, lifecycle)}
		targets := createTestSandboxes(targetCount)

		actualError := sandboxPool.destroyAll(context.Background(), targets)

		assertBooleanEquals(testingObject, true, actualError != nil)
		for targetIndex := 0; targetIndex < targetCount; targetIndex++ {
			assertBooleanEquals(testingObject, true, strings.Contains(actualError.Error(), fmt.Sprintf("container-%d", targetIndex)))
		}
		assertIntegerEquals(testingObject, targetCount, len(lifecycle.removedIdentifierSnapshot()))
	})
}

// === === === === === === === === === === === === === === === === ===
// Docker test doubles
// === === === === === === === === === === === === === === === === ===

func newDockerClientForServer(testingObject *testing.T, server *httptest.Server) *client.Client {
	dockerClient, actualError := client.NewClientWithOpts(
		client.WithHost("tcp://"+server.Listener.Addr().String()),
		client.WithVersion("1.45"),
	)
	if actualError != nil {
		testingObject.Fatalf("create docker client for fake server: %v", actualError)
	}
	testingObject.Cleanup(func() { _ = dockerClient.Close() })
	return dockerClient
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

func isValidTestExecCreateRequest(captured capturedExecCreateRequest) bool {
	return captured.WorkingDir == "/workspace" &&
		slices.Equal(captured.Cmd, []string{"python3", "main.py"}) &&
		captured.AttachStdin &&
		captured.AttachStdout &&
		captured.AttachStderr &&
		!captured.Tty
}

func assertTestContainerCreateRequest(testingObject *testing.T, captured capturedContainerCreateRequest) {
	testingObject.Helper()

	assertStringEquals(testingObject, "test-image", captured.Image)
	assertStringEquals(testingObject, "/workspace", captured.WorkingDir)
	assertStringSliceEquals(testingObject, []string{"sleep", "infinity"}, captured.Cmd)
	assertIntegerEquals(testingObject, 0, int(captured.HostConfig.Memory))
	assertStringEquals(testingObject, "", captured.HostConfig.NetworkMode)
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

func int64Pointer(value int64) *int64 {
	return &value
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
