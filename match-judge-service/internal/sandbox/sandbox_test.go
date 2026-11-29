package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildTarArchive(testingObject *testing.T) {
	testCases := []struct {
		name            string
		files           map[string][]byte
		expectedEntries map[string][]byte
	}{
		{
			name:            "returns empty archive for nil file map",
			files:           nil,
			expectedEntries: map[string][]byte{},
		},
		{
			name:            "returns empty archive for empty file map",
			files:           map[string][]byte{},
			expectedEntries: map[string][]byte{},
		},
		{
			name: "stores text, empty and binary files with headers",
			files: map[string][]byte{
				"main.py":   []byte("print('hello')"),
				"empty.txt": {},
				"data.bin":  {0x00, 0x01, 0x02, 0xfe, 0xff},
			},
			expectedEntries: map[string][]byte{
				"main.py":   []byte("print('hello')"),
				"empty.txt": {},
				"data.bin":  {0x00, 0x01, 0x02, 0xfe, 0xff},
			},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			archiveReader, actualError := buildTarArchive(testCase.files)

			assertNoError(testingObject, actualError)
			assertArchiveEntries(testingObject, readTarEntries(testingObject, archiveReader), testCase.expectedEntries)
		})
	}
}

func TestSandboxInjectFiles(testingObject *testing.T) {
	testCases := []struct {
		name            string
		sdkFiles        map[string][]byte
		expectedEntries map[string][]byte
	}{
		{
			name: "prefers sdk file over player code on name collision",
			sdkFiles: map[string][]byte{
				"main.py":   []byte("sdk content"),
				"helper.py": []byte("helper content"),
			},
			expectedEntries: map[string][]byte{
				"main.py":   []byte("sdk content"),
				"helper.py": []byte("helper content"),
			},
		},
		{
			name:     "injects player code without sdk files",
			sdkFiles: nil,
			expectedEntries: map[string][]byte{
				"main.py": []byte("player content"),
			},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			archiveCapture := &archiveRequestCapture{}
			server := newFakeDockerHTTPServer(testingObject, archiveCapture.handle)
			sandboxSubject := newSandboxWithDockerServer(testingObject, server)
			sandboxSubject.sdkFiles = testCase.sdkFiles

			actualError := sandboxSubject.injectFiles(context.Background(), "player content")

			assertNoError(testingObject, actualError)
			assertStringEquals(testingObject, "/workspace", archiveCapture.workingDirectory)
			assertArchiveEntries(testingObject, readTarEntries(testingObject, bytes.NewReader(archiveCapture.archiveContent)), testCase.expectedEntries)
		})
	}
}

func TestSandboxInjectFilesReturnsCopyFailure(testingObject *testing.T) {
	server := newFakeDockerHTTPServer(testingObject, respondWithInjectFailure)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualError := sandboxSubject.injectFiles(context.Background(), "player content")

	assertErrorContains(testingObject, actualError, "archive copy failed")
}

func TestSandboxStartProcessWrapsStageFailures(testingObject *testing.T) {
	testCases := []struct {
		name              string
		handler           http.HandlerFunc
		expectedFragments []string
	}{
		{
			name:              "wraps file injection failure",
			handler:           respondWithInjectFailure,
			expectedFragments: []string{"inject files into sandbox container-123", "archive copy failed"},
		},
		{
			name:              "wraps exec create failure",
			handler:           respondWithExecCreateFailure,
			expectedFragments: []string{"create exec", "exec create failed"},
		},
		{
			name:              "wraps exec attach failure",
			handler:           respondWithExecAttachFailure,
			expectedFragments: []string{"attach exec", "received 500"},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			server := newFakeDockerHTTPServer(testingObject, testCase.handler)
			sandboxSubject := newSandboxWithDockerServer(testingObject, server)

			actualProcess, actualError := sandboxSubject.StartProcess(context.Background(), "player content")

			assertBooleanEquals(testingObject, true, actualProcess == nil)
			for _, expectedFragment := range testCase.expectedFragments {
				assertErrorContains(testingObject, actualError, expectedFragment)
			}
		})
	}
}

func TestSandboxStartProcessSucceedsAndExchangesIO(testingObject *testing.T) {
	fakeDocker := &startProcessDockerFake{inputChannel: make(chan []byte, 1)}
	server := newFakeDockerHTTPServer(testingObject, fakeDocker.handle)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualProcess, actualError := sandboxSubject.StartProcess(context.Background(), "player content")

	assertNoError(testingObject, actualError)
	assertBooleanEquals(testingObject, true, actualProcess != nil)

	actualLine, actualLineError := actualProcess.ReadLine(context.Background())
	assertNoError(testingObject, actualLineError)
	assertStringEquals(testingObject, "hello", actualLine)

	actualSendError := actualProcess.SendLine("ping")
	assertNoError(testingObject, actualSendError)

	actualStderr := actualProcess.Stderr()
	_, endOfFileError := actualProcess.ReadLine(context.Background())
	actualProcess.Close()
	actualProcess.Close()

	assertStringEquals(testingObject, "warning\n", actualStderr)
	assertErrorIs(testingObject, io.EOF, endOfFileError)
	assertStringEquals(testingObject, "/workspace", fakeDocker.archivePathSnapshot())
	assertArchiveEntries(
		testingObject,
		readTarEntries(testingObject, bytes.NewReader(fakeDocker.archiveContentSnapshot())),
		map[string][]byte{"main.py": []byte("player content"), "helper.py": []byte("helper")},
	)
	actualExecRequest := fakeDocker.execCreateRequestSnapshot()
	assertStringEquals(testingObject, "/workspace", actualExecRequest.WorkingDir)
	assertStringSliceEquals(testingObject, []string{"python3", "main.py"}, actualExecRequest.Cmd)
	assertBooleanEquals(testingObject, true, actualExecRequest.AttachStdin)
	assertBooleanEquals(testingObject, false, actualExecRequest.Tty)
	assertReceivedProcessInput(testingObject, fakeDocker.inputChannel, "ping\n")
}

func TestSandboxDemultiplexOutputStreams(testingObject *testing.T) {
	testCases := []struct {
		name           string
		frames         []dockerStreamFrame
		expectedStdout string
		expectedStderr string
	}{
		{
			name: "separates stdout and stderr frames",
			frames: []dockerStreamFrame{
				{streamType: 2, payload: []byte("warning\n")},
				{streamType: 1, payload: []byte("hello\nworld\n")},
			},
			expectedStdout: "hello\nworld\n",
			expectedStderr: "warning\n",
		},
		{
			name:           "handles empty stream",
			frames:         nil,
			expectedStdout: "",
			expectedStderr: "",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			streamContent := buildDockerMultiplexedStream(testCase.frames)
			sandboxSubject := &Sandbox{}

			stdoutStream, stderrBuffer := sandboxSubject.demultiplexOutputStreams(bytes.NewReader(streamContent))
			actualStdout, actualError := io.ReadAll(stdoutStream)

			assertNoError(testingObject, actualError)
			assertStringEquals(testingObject, testCase.expectedStdout, string(actualStdout))
			assertStringEquals(testingObject, testCase.expectedStderr, stderrBuffer.String())
		})
	}
}

func TestSandboxDemultiplexOutputStreamsTruncatesStderrAtLimit(testingObject *testing.T) {
	oversizedStderr := strings.Repeat("e", maxStderrBytes+1)
	streamContent := buildDockerMultiplexedStream([]dockerStreamFrame{{streamType: 2, payload: []byte(oversizedStderr)}})
	sandboxSubject := &Sandbox{}

	stdoutStream, stderrBuffer := sandboxSubject.demultiplexOutputStreams(bytes.NewReader(streamContent))
	actualStdout, actualError := io.ReadAll(stdoutStream)

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "", string(actualStdout))
	assertStringEquals(testingObject, strings.Repeat("e", maxStderrBytes), stderrBuffer.String())
}

func TestPoolRegisterAndEnqueueState(testingObject *testing.T) {
	testCases := []struct {
		name           string
		poolSize       int
		closePool      bool
		enqueue        bool
		prefillIdle    bool
		registerTwice  bool
		expectedResult bool
		expectedActive int
		expectedIdle   int
	}{
		{name: "registers and deduplicates sandbox", poolSize: 2, expectedResult: true, expectedActive: 1},
		{name: "rejects registration after close", poolSize: 2, closePool: true, expectedResult: false},
		{name: "enqueues sandbox into idle channel", poolSize: 2, enqueue: true, expectedResult: true, expectedActive: 1, expectedIdle: 1},
		{name: "rejects enqueue after close", poolSize: 2, closePool: true, enqueue: true, expectedResult: false},
		{name: "rejects enqueue without blocking when idle is full", poolSize: 1, enqueue: true, prefillIdle: true, expectedResult: false, expectedActive: 1, expectedIdle: 1},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			sandboxPool := newStateTestPool(testCase.poolSize)
			if testCase.closePool {
				sandboxPool.closeAndDrain()
			}
			if testCase.prefillIdle {
				assertBooleanEquals(testingObject, true, sandboxPool.registerAndEnqueue(&Sandbox{ID: "container-prefill"}))
			}
			sandbox := &Sandbox{ID: "container-target"}

			var actualResult bool
			if testCase.enqueue {
				actualResult = sandboxPool.registerAndEnqueue(sandbox)
			} else {
				actualResult = sandboxPool.register(sandbox)
			}
			if testCase.registerTwice {
				assertBooleanEquals(testingObject, true, sandboxPool.register(sandbox))
			}

			assertBooleanEquals(testingObject, testCase.expectedResult, actualResult)
			assertPoolState(testingObject, sandboxPool, testCase.closePool, testCase.expectedActive, testCase.expectedIdle)
		})
	}
}

func TestPoolUnregisterState(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	sandbox := &Sandbox{ID: "container-1"}
	unknownSandbox := &Sandbox{ID: "container-2"}
	sandboxPool.register(sandbox)

	firstUnregistration := sandboxPool.unregister(sandbox)
	secondUnregistration := sandboxPool.unregister(sandbox)
	unknownUnregistration := sandboxPool.unregister(unknownSandbox)

	assertBooleanEquals(testingObject, true, firstUnregistration)
	assertBooleanEquals(testingObject, false, secondUnregistration)
	assertBooleanEquals(testingObject, false, unknownUnregistration)
	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolCloseAndDrainState(testingObject *testing.T) {
	testCases := []struct {
		name                string
		sandboxCount        int
		expectedTargetCount int
	}{
		{name: "drains active sandboxes and closes idle channel", sandboxCount: 2, expectedTargetCount: 2},
		{name: "returns no targets for empty pool", sandboxCount: 0, expectedTargetCount: 0},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			sandboxPool := newStateTestPool(4)
			expectedTargets := make([]*Sandbox, 0, testCase.sandboxCount)
			for sandboxIndex := 0; sandboxIndex < testCase.sandboxCount; sandboxIndex++ {
				sandbox := &Sandbox{ID: fmt.Sprintf("container-%d", sandboxIndex)}
				expectedTargets = append(expectedTargets, sandbox)
				sandboxPool.register(sandbox)
			}

			actualTargets, wasClosed := sandboxPool.closeAndDrain()
			_, isIdleChannelOpen := <-sandboxPool.idle
			secondTargets, secondWasClosed := sandboxPool.closeAndDrain()

			assertBooleanEquals(testingObject, true, wasClosed)
			assertIntegerEquals(testingObject, testCase.expectedTargetCount, len(actualTargets))
			for _, expectedTarget := range expectedTargets {
				assertBooleanEquals(testingObject, true, slices.Contains(actualTargets, expectedTarget))
			}
			assertBooleanEquals(testingObject, false, isIdleChannelOpen)
			assertBooleanEquals(testingObject, false, secondWasClosed)
			assertIntegerEquals(testingObject, 0, len(secondTargets))
			assertPoolState(testingObject, sandboxPool, true, 0, 0)
		})
	}
}

func TestPoolStateTransitionsAreSafeUnderConcurrentAccess(testingObject *testing.T) {
	const (
		participantCount   = 128
		closerCount        = 8
		sharedSandboxCount = 8
	)

	sharedSandboxes := make([]*Sandbox, 0, sharedSandboxCount)
	sandboxPool := newStateTestPool(participantCount)
	for sharedIndex := 0; sharedIndex < sharedSandboxCount; sharedIndex++ {
		sharedSandbox := &Sandbox{ID: fmt.Sprintf("container-%d", sharedIndex)}
		sharedSandboxes = append(sharedSandboxes, sharedSandbox)
		sandboxPool.register(sharedSandbox)
	}

	startSignal := make(chan struct{})
	waitGroup := &sync.WaitGroup{}
	for participantIndex := 0; participantIndex < participantCount; participantIndex++ {
		waitGroup.Add(1)
		go registerAndUnregisterSharedSandboxes(waitGroup, startSignal, sandboxPool, sharedSandboxes, participantIndex)
	}
	for closerIndex := 0; closerIndex < closerCount; closerIndex++ {
		waitGroup.Add(1)
		go closeAndDrainStateTestPool(waitGroup, startSignal, sandboxPool)
	}

	close(startSignal)
	waitGroup.Wait()
	actualTargets, wasClosed := sandboxPool.closeAndDrain()

	assertBooleanEquals(testingObject, false, wasClosed)
	assertIntegerEquals(testingObject, 0, len(actualTargets))
	assertBooleanEquals(testingObject, true, sandboxPool.isClosed())
	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
}

func TestSandboxDomainErrors(testingObject *testing.T) {
	testCases := []struct {
		name            string
		domainError     error
		expectedMessage string
	}{
		{name: "closed pool error", domainError: ErrPoolClosed, expectedMessage: "sandbox pool is closed"},
		{name: "invalid pool size error", domainError: ErrInvalidPoolSize, expectedMessage: "pool size must be greater than 0"},
		{name: "empty image name error", domainError: ErrEmptyImageName, expectedMessage: "image name cannot be empty"},
		{name: "invalid memory limit error", domainError: ErrInvalidMemoryLimit, expectedMessage: "memory limit must be greater than or equal to 0"},
		{name: "invalid cpu quota error", domainError: ErrInvalidCPUQuota, expectedMessage: "cpu quota must be greater than or equal to 0"},
		{name: "invalid process limit error", domainError: ErrInvalidPidsLimit, expectedMessage: "max process count must be greater than or equal to 0"},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			wrappedError := fmt.Errorf("outer operation: %w", testCase.domainError)

			assertStringEquals(testingObject, testCase.expectedMessage, testCase.domainError.Error())
			assertErrorIs(testingObject, testCase.domainError, wrappedError)
		})
	}
}

func TestSandboxDomainErrorsAreDistinct(testingObject *testing.T) {
	domainErrors := []error{
		ErrPoolClosed,
		ErrInvalidPoolSize,
		ErrEmptyImageName,
		ErrInvalidMemoryLimit,
		ErrInvalidCPUQuota,
		ErrInvalidPidsLimit,
	}

	for firstIndex := 0; firstIndex < len(domainErrors); firstIndex++ {
		for secondIndex := firstIndex + 1; secondIndex < len(domainErrors); secondIndex++ {
			assertBooleanEquals(testingObject, false, errors.Is(domainErrors[firstIndex], domainErrors[secondIndex]))
		}
	}
}

// === === === === === === === === === === === === === === === === ===
// Sandbox dependency test doubles
// === === === === === === === === === === === === === === === === ===

type archiveRequestCapture struct {
	lock             sync.Mutex
	workingDirectory string
	archiveContent   []byte
}

func (capture *archiveRequestCapture) handle(responseWriter http.ResponseWriter, request *http.Request) {
	if !isExpectedArchiveUpload(request) {
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
		return
	}

	archiveContent, readError := io.ReadAll(request.Body)
	capture.lock.Lock()
	capture.workingDirectory = request.URL.Query().Get("path")
	capture.archiveContent = archiveContent
	capture.lock.Unlock()

	if readError != nil {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "read archive failed")
		return
	}
	responseWriter.WriteHeader(http.StatusOK)
}

type dockerStreamFrame struct {
	streamType byte
	payload    []byte
}

func buildDockerMultiplexedStream(frames []dockerStreamFrame) []byte {
	var stream bytes.Buffer
	for _, streamFrame := range frames {
		header := make([]byte, 8)
		header[0] = streamFrame.streamType
		binary.BigEndian.PutUint32(header[4:], uint32(len(streamFrame.payload)))
		stream.Write(header)
		stream.Write(streamFrame.payload)
	}
	return stream.Bytes()
}

func newFakeDockerHTTPServer(testingObject *testing.T, handler http.HandlerFunc) *httptest.Server {
	server := httptest.NewServer(handler)
	testingObject.Cleanup(server.Close)
	return server
}

func newSandboxWithDockerServer(testingObject *testing.T, server *httptest.Server) *Sandbox {
	return &Sandbox{
		ID:            "container-123",
		client:        newDockerClientForServer(testingObject, server),
		workingDir:    "/workspace",
		entryFileName: "main.py",
		sdkFiles:      map[string][]byte{"helper.py": []byte("helper")},
		runCommand:    []string{"python3", "main.py"},
	}
}

func respondWithDockerHTTPError(responseWriter http.ResponseWriter, statusCode int, message string) {
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(statusCode)
	_, _ = fmt.Fprintf(responseWriter, `{"message":%q}`, message)
}

type startProcessDockerFake struct {
	lock              sync.Mutex
	archivePath       string
	archiveContent    []byte
	execCreateRequest capturedExecCreateRequest
	inputChannel      chan []byte
}

func (fakeDocker *startProcessDockerFake) handle(responseWriter http.ResponseWriter, request *http.Request) {
	if isExpectedArchiveUpload(request) {
		fakeDocker.handleArchiveUpload(responseWriter, request)
		return
	}
	if isExpectedExecCreateRequest(request) {
		fakeDocker.handleExecCreate(responseWriter, request)
		return
	}
	if isExpectedExecAttachRequest(request) {
		fakeDocker.handleExecAttach(responseWriter, request)
		return
	}
	respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
}

func (fakeDocker *startProcessDockerFake) handleArchiveUpload(responseWriter http.ResponseWriter, request *http.Request) {
	archiveContent, readError := io.ReadAll(request.Body)
	if readError != nil {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "read archive failed")
		return
	}

	fakeDocker.lock.Lock()
	fakeDocker.archivePath = request.URL.Query().Get("path")
	fakeDocker.archiveContent = archiveContent
	fakeDocker.lock.Unlock()
	responseWriter.WriteHeader(http.StatusOK)
}

func (fakeDocker *startProcessDockerFake) handleExecCreate(responseWriter http.ResponseWriter, request *http.Request) {
	capturedRequest, decodeError := decodeExecCreateRequest(request)
	if decodeError != nil || !isValidTestExecCreateRequest(capturedRequest) {
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "invalid exec create request")
		return
	}

	fakeDocker.lock.Lock()
	fakeDocker.execCreateRequest = capturedRequest
	fakeDocker.lock.Unlock()
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusOK)
	_, _ = responseWriter.Write([]byte(`{"Id":"exec-123"}`))
}

func (fakeDocker *startProcessDockerFake) handleExecAttach(responseWriter http.ResponseWriter, request *http.Request) {
	hijacker, canHijack := responseWriter.(http.Hijacker)
	if !canHijack {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "hijack unsupported")
		return
	}

	_, _ = io.Copy(io.Discard, request.Body)
	connection, bufferedReadWriter, hijackError := hijacker.Hijack()
	if hijackError != nil {
		return
	}
	defer connection.Close()

	_, _ = bufferedReadWriter.WriteString("HTTP/1.1 101 Switching Protocols\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
	_, _ = bufferedReadWriter.Write(buildDockerMultiplexedStream([]dockerStreamFrame{
		{streamType: 2, payload: []byte("warning\n")},
		{streamType: 1, payload: []byte("hello\n")},
	}))
	_ = bufferedReadWriter.Flush()

	receivedInput, _ := bufferedReadWriter.ReadString('\n')
	fakeDocker.lock.Lock()
	fakeDocker.inputChannel <- []byte(receivedInput)
	fakeDocker.lock.Unlock()
}

func (fakeDocker *startProcessDockerFake) archivePathSnapshot() string {
	fakeDocker.lock.Lock()
	defer fakeDocker.lock.Unlock()

	return fakeDocker.archivePath
}

func (fakeDocker *startProcessDockerFake) archiveContentSnapshot() []byte {
	fakeDocker.lock.Lock()
	defer fakeDocker.lock.Unlock()

	snapshot := make([]byte, len(fakeDocker.archiveContent))
	copy(snapshot, fakeDocker.archiveContent)
	return snapshot
}

func (fakeDocker *startProcessDockerFake) execCreateRequestSnapshot() capturedExecCreateRequest {
	fakeDocker.lock.Lock()
	defer fakeDocker.lock.Unlock()

	return fakeDocker.execCreateRequest
}

func respondWithInjectFailure(responseWriter http.ResponseWriter, request *http.Request) {
	if !isExpectedArchiveUpload(request) {
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
		return
	}
	respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "archive copy failed")
}

func respondWithExecCreateFailure(responseWriter http.ResponseWriter, request *http.Request) {
	if isExpectedArchiveUpload(request) {
		responseWriter.WriteHeader(http.StatusOK)
		return
	}
	if isExpectedExecCreateRequest(request) {
		capturedRequest, decodeError := decodeExecCreateRequest(request)
		if decodeError == nil && isValidTestExecCreateRequest(capturedRequest) {
			respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "exec create failed")
			return
		}
	}
	respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
}

func respondWithExecAttachFailure(responseWriter http.ResponseWriter, request *http.Request) {
	if isExpectedArchiveUpload(request) {
		responseWriter.WriteHeader(http.StatusOK)
		return
	}
	if isExpectedExecCreateRequest(request) {
		capturedRequest, decodeError := decodeExecCreateRequest(request)
		if decodeError == nil && isValidTestExecCreateRequest(capturedRequest) {
			responseWriter.Header().Set("Content-Type", "application/json")
			responseWriter.WriteHeader(http.StatusOK)
			_, _ = responseWriter.Write([]byte(`{"Id":"exec-123"}`))
			return
		}
	}
	if isExpectedExecAttachRequest(request) {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "exec attach failed")
		return
	}
	respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
}

func isExpectedArchiveUpload(request *http.Request) bool {
	return request.Method == http.MethodPut &&
		request.URL.Path == "/v1.45/containers/container-123/archive" &&
		request.URL.Query().Get("path") == "/workspace"
}

func isExpectedExecCreateRequest(request *http.Request) bool {
	return request.Method == http.MethodPost && request.URL.Path == "/v1.45/containers/container-123/exec"
}

func isExpectedExecAttachRequest(request *http.Request) bool {
	if request.Method != http.MethodPost {
		return false
	}
	execIdentifier, isAttachRequest := extractDockerExecIdentifier(request.URL.Path)
	return isAttachRequest && execIdentifier == "exec-123"
}

// === === === === === === === === === === === === === === === === ===
// Shared test helpers
// === === === === === === === === === === === === === === === === ===

func readTarEntries(testingObject *testing.T, archiveReader io.Reader) map[string][]byte {
	tarReader := tar.NewReader(archiveReader)
	entries := make(map[string][]byte)
	for {
		header, actualError := tarReader.Next()
		if errors.Is(actualError, io.EOF) {
			return entries
		}
		assertNoError(testingObject, actualError)
		content, readError := io.ReadAll(tarReader)
		assertNoError(testingObject, readError)
		assertIntegerEquals(testingObject, 0o644, int(header.Mode))
		assertIntegerEquals(testingObject, len(content), int(header.Size))
		entries[header.Name] = content
	}
}

func assertArchiveEntries(testingObject *testing.T, actualEntries map[string][]byte, expectedEntries map[string][]byte) {
	testingObject.Helper()

	assertIntegerEquals(testingObject, len(expectedEntries), len(actualEntries))
	for fileName, expectedContent := range expectedEntries {
		actualContent, exists := actualEntries[fileName]
		assertBooleanEquals(testingObject, true, exists)
		assertBooleanEquals(testingObject, true, bytes.Equal(expectedContent, actualContent))
	}
}

func newStateTestPool(size int) *Pool {
	return &Pool{
		idle:   make(chan *Sandbox, size),
		active: make(map[*Sandbox]struct{}, size),
	}
}

func activeSandboxSnapshot(sandboxPool *Pool) map[*Sandbox]struct{} {
	sandboxPool.activeLock.Lock()
	defer sandboxPool.activeLock.Unlock()

	snapshot := make(map[*Sandbox]struct{}, len(sandboxPool.active))
	for sandbox := range sandboxPool.active {
		snapshot[sandbox] = struct{}{}
	}
	return snapshot
}

func assertPoolState(testingObject *testing.T, sandboxPool *Pool, expectedClosed bool, expectedActiveCount int, expectedIdleCount int) {
	testingObject.Helper()

	assertBooleanEquals(testingObject, expectedClosed, sandboxPool.isClosed())
	assertIntegerEquals(testingObject, expectedActiveCount, len(activeSandboxSnapshot(sandboxPool)))
	assertIntegerEquals(testingObject, expectedIdleCount, len(sandboxPool.idle))
}

func registerAndUnregisterSharedSandboxes(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, sandboxPool *Pool, sharedSandboxes []*Sandbox, participantIndex int) {
	defer waitGroup.Done()
	<-startSignal

	for iteration := 0; iteration < 20; iteration++ {
		sharedSandbox := sharedSandboxes[(participantIndex+iteration)%len(sharedSandboxes)]
		sandboxPool.register(sharedSandbox)
		sandboxPool.unregister(sharedSandbox)
	}
}

func closeAndDrainStateTestPool(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, sandboxPool *Pool) {
	defer waitGroup.Done()
	<-startSignal

	sandboxPool.closeAndDrain()
}

func assertReceivedProcessInput(testingObject *testing.T, inputChannel <-chan []byte, expectedInput string) {
	testingObject.Helper()

	select {
	case actualInput := <-inputChannel:
		assertStringEquals(testingObject, expectedInput, string(actualInput))
	case <-time.After(2 * time.Second):
		testingObject.Fatal("timed out waiting for process input")
	}
}
