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

	"github.com/docker/docker/client"
)

// === === === === === === === === === === === === === === === === ===
// Tar archive building
// === === === === === === === === === === === === === === === === ===

func TestBuildTarArchiveReturnsEmptyArchiveForMissingFiles(testingObject *testing.T) {
	testCases := []struct {
		name  string
		files map[string][]byte
	}{
		{
			name:  "returns empty archive for nil file map",
			files: nil,
		},
		{
			name:  "returns empty archive for empty file map",
			files: map[string][]byte{},
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			archiveReader, actualError := buildTarArchive(testCase.files)

			assertNoError(testingObject, actualError)
			assertIntegerEquals(testingObject, 0, len(readTarEntries(testingObject, archiveReader)))
		})
	}
}

func TestBuildTarArchiveStoresFileHeadersAndContents(testingObject *testing.T) {
	files := map[string][]byte{
		"main.py":   []byte("print('hello')"),
		"empty.txt": {},
		"data.bin":  {0x00, 0x01, 0xff},
	}

	archiveReader, actualError := buildTarArchive(files)

	assertNoError(testingObject, actualError)
	actualEntries := readTarEntries(testingObject, archiveReader)
	assertIntegerEquals(testingObject, len(files), len(actualEntries))
	for fileName, expectedContent := range files {
		actualContent, exists := actualEntries[fileName]
		assertBooleanEquals(testingObject, true, exists)
		assertBooleanEquals(testingObject, true, bytes.Equal(expectedContent, actualContent))
	}
}

func TestBuildTarArchivePreservesBinaryContent(testingObject *testing.T) {
	expectedContent := []byte{0x00, 0x01, 0x02, 0xfe, 0xff}
	files := map[string][]byte{"binary.dat": expectedContent}

	archiveReader, actualError := buildTarArchive(files)

	assertNoError(testingObject, actualError)
	actualEntries := readTarEntries(testingObject, archiveReader)
	assertBooleanEquals(testingObject, true, bytes.Equal(expectedContent, actualEntries["binary.dat"]))
}

// === === === === === === === === === === === === === === === === ===
// File injection
// === === === === === === === === === === === === === === === === ===

func TestSandboxInjectFilesPrefersSdkFileOverPlayerCodeOnNameCollision(testingObject *testing.T) {
	archiveCapture := &archiveRequestCapture{}
	server := newFakeDockerHTTPServer(testingObject, archiveCapture.handle)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)
	sandboxSubject.entryFileName = "main.py"
	sandboxSubject.sdkFiles = map[string][]byte{
		"main.py":   []byte("sdk content"),
		"helper.py": []byte("helper content"),
	}

	actualError := sandboxSubject.injectFiles(context.Background(), "player content")

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "/workspace", archiveCapture.workingDirectory)
	actualEntries := readTarEntries(testingObject, bytes.NewReader(archiveCapture.archiveContent))
	assertIntegerEquals(testingObject, 2, len(actualEntries))
	assertBooleanEquals(testingObject, true, bytes.Equal([]byte("sdk content"), actualEntries["main.py"]))
	assertBooleanEquals(testingObject, true, bytes.Equal([]byte("helper content"), actualEntries["helper.py"]))
}

func TestSandboxInjectFilesSucceedsWithoutSdkFiles(testingObject *testing.T) {
	archiveCapture := &archiveRequestCapture{}
	server := newFakeDockerHTTPServer(testingObject, archiveCapture.handle)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)
	sandboxSubject.sdkFiles = nil

	actualError := sandboxSubject.injectFiles(context.Background(), "player content")

	assertNoError(testingObject, actualError)
	actualEntries := readTarEntries(testingObject, bytes.NewReader(archiveCapture.archiveContent))
	assertIntegerEquals(testingObject, 1, len(actualEntries))
	assertBooleanEquals(testingObject, true, bytes.Equal([]byte("player content"), actualEntries["main.py"]))
}

func TestSandboxInjectFilesReturnsCopyFailure(testingObject *testing.T) {
	server := newFakeDockerHTTPServer(testingObject, respondWithInjectFailure)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualError := sandboxSubject.injectFiles(context.Background(), "player content")

	assertErrorContains(testingObject, actualError, "archive copy failed")
}

// === === === === === === === === === === === === === === === === ===
// Process startup stages
// === === === === === === === === === === === === === === === === ===

func TestSandboxStartProcessWrapsFileInjectionFailure(testingObject *testing.T) {
	server := newFakeDockerHTTPServer(testingObject, respondWithInjectFailure)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualProcess, actualError := sandboxSubject.StartProcess(context.Background(), "player content")

	assertBooleanEquals(testingObject, true, actualProcess == nil)
	assertErrorContains(testingObject, actualError, "inject files into sandbox container-123")
	assertErrorContains(testingObject, actualError, "archive copy failed")
}

func TestSandboxStartProcessWrapsExecCreateFailure(testingObject *testing.T) {
	server := newFakeDockerHTTPServer(testingObject, respondWithExecCreateFailure)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualProcess, actualError := sandboxSubject.StartProcess(context.Background(), "player content")

	assertBooleanEquals(testingObject, true, actualProcess == nil)
	assertErrorContains(testingObject, actualError, "create exec")
	assertErrorContains(testingObject, actualError, "exec create failed")
}

func TestSandboxStartProcessWrapsExecAttachFailure(testingObject *testing.T) {
	server := newFakeDockerHTTPServer(testingObject, respondWithExecAttachFailure)
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)

	actualProcess, actualError := sandboxSubject.StartProcess(context.Background(), "player content")

	assertBooleanEquals(testingObject, true, actualProcess == nil)
	assertErrorContains(testingObject, actualError, "attach exec")
}

// === === === === === === === === === === === === === === === === ===
// Output stream demultiplexing
// === === === === === === === === === === === === === === === === ===

func TestSandboxDemultiplexOutputStreamsSeparatesStdoutAndStderr(testingObject *testing.T) {
	streamContent := buildDockerMultiplexedStream([]dockerStreamFrame{
		{streamType: 2, payload: []byte("warning\n")},
		{streamType: 1, payload: []byte("hello\nworld\n")},
	})
	sandboxSubject := &Sandbox{}

	stdoutStream, stderrBuffer := sandboxSubject.demultiplexOutputStreams(bytes.NewReader(streamContent))
	actualStdout, actualError := io.ReadAll(stdoutStream)

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "hello\nworld\n", string(actualStdout))
	assertStringEquals(testingObject, "warning\n", stderrBuffer.String())
}

func TestSandboxDemultiplexOutputStreamsHandlesEmptyStream(testingObject *testing.T) {
	sandboxSubject := &Sandbox{}

	stdoutStream, stderrBuffer := sandboxSubject.demultiplexOutputStreams(bytes.NewReader(nil))
	actualStdout, actualError := io.ReadAll(stdoutStream)

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "", string(actualStdout))
	assertStringEquals(testingObject, "", stderrBuffer.String())
}

func TestSandboxDemultiplexOutputStreamsTruncatesStderrAtLimit(testingObject *testing.T) {
	oversizedStderr := strings.Repeat("e", maxStderrBytes+1)
	streamContent := buildDockerMultiplexedStream([]dockerStreamFrame{
		{streamType: 2, payload: []byte(oversizedStderr)},
	})
	sandboxSubject := &Sandbox{}

	stdoutStream, stderrBuffer := sandboxSubject.demultiplexOutputStreams(bytes.NewReader(streamContent))
	actualStdout, actualError := io.ReadAll(stdoutStream)

	assertNoError(testingObject, actualError)
	assertStringEquals(testingObject, "", string(actualStdout))
	assertIntegerEquals(testingObject, maxStderrBytes, len(stderrBuffer.String()))
}

// === === === === === === === === === === === === === === === === ===
// Pool state transitions (state.go)
// === === === === === === === === === === === === === === === === ===

func TestPoolIsClosedReflectsCloseState(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)

	initialClosedState := sandboxPool.isClosed()
	sandboxPool.closeAndDrain()
	closedStateAfterDrain := sandboxPool.isClosed()

	assertBooleanEquals(testingObject, false, initialClosedState)
	assertBooleanEquals(testingObject, true, closedStateAfterDrain)
}

func TestPoolRegisterAddsAndDeduplicatesActiveSandbox(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	sandbox := &Sandbox{ID: "container-1"}

	firstRegistration := sandboxPool.register(sandbox)
	secondRegistration := sandboxPool.register(sandbox)

	assertBooleanEquals(testingObject, true, firstRegistration)
	assertBooleanEquals(testingObject, true, secondRegistration)
	assertIntegerEquals(testingObject, 1, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolRegisterRejectsSandboxAfterClose(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	sandboxPool.closeAndDrain()
	sandbox := &Sandbox{ID: "container-1"}

	actualRegistration := sandboxPool.register(sandbox)

	assertBooleanEquals(testingObject, false, actualRegistration)
	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolUnregisterRemovesOnlyRegisteredSandbox(testingObject *testing.T) {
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

func TestPoolRegisterAndEnqueueAddsSandboxToIdleChannel(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	sandbox := &Sandbox{ID: "container-1"}

	actualRegistration := sandboxPool.registerAndEnqueue(sandbox)

	assertBooleanEquals(testingObject, true, actualRegistration)
	assertIntegerEquals(testingObject, 1, len(sandboxPool.idle))
	assertIntegerEquals(testingObject, 1, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolRegisterAndEnqueueRejectsSandboxAfterClose(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	sandboxPool.closeAndDrain()
	sandbox := &Sandbox{ID: "container-1"}

	actualRegistration := sandboxPool.registerAndEnqueue(sandbox)

	assertBooleanEquals(testingObject, false, actualRegistration)
	assertIntegerEquals(testingObject, 0, len(sandboxPool.idle))
}

func TestPoolCloseAndDrainClosesIdleAndReturnsAllTargets(testingObject *testing.T) {
	sandboxPool := newStateTestPool(4)
	firstSandbox := &Sandbox{ID: "container-1"}
	secondSandbox := &Sandbox{ID: "container-2"}
	sandboxPool.register(firstSandbox)
	sandboxPool.register(secondSandbox)

	actualTargets, wasClosed := sandboxPool.closeAndDrain()
	_, isIdleChannelOpen := <-sandboxPool.idle
	secondTargets, secondWasClosed := sandboxPool.closeAndDrain()

	assertBooleanEquals(testingObject, true, wasClosed)
	assertIntegerEquals(testingObject, 2, len(actualTargets))
	assertBooleanEquals(testingObject, true, slices.Contains(actualTargets, firstSandbox))
	assertBooleanEquals(testingObject, true, slices.Contains(actualTargets, secondSandbox))
	assertBooleanEquals(testingObject, false, isIdleChannelOpen)
	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
	assertBooleanEquals(testingObject, false, secondWasClosed)
	assertIntegerEquals(testingObject, 0, len(secondTargets))
}

func TestPoolCloseAndDrainOnEmptyPoolReturnsNoTargets(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)

	actualTargets, wasClosed := sandboxPool.closeAndDrain()

	assertBooleanEquals(testingObject, true, wasClosed)
	assertIntegerEquals(testingObject, 0, len(actualTargets))
	assertBooleanEquals(testingObject, true, sandboxPool.isClosed())
}

func TestPoolStateTransitionsAreSafeUnderConcurrentAccess(testingObject *testing.T) {
	const participantCount = 128

	sandboxPool := newStateTestPool(participantCount)
	waitGroup := &sync.WaitGroup{}
	for participantIndex := 0; participantIndex < participantCount; participantIndex++ {
		sandbox := &Sandbox{ID: fmt.Sprintf("container-%d", participantIndex)}
		waitGroup.Add(1)
		go registerAndUnregisterSandbox(waitGroup, sandboxPool, sandbox)
	}

	waitGroup.Wait()
	actualTargets, wasClosed := sandboxPool.closeAndDrain()

	assertBooleanEquals(testingObject, true, wasClosed)
	assertIntegerEquals(testingObject, 0, len(actualTargets))
	assertBooleanEquals(testingObject, true, sandboxPool.isClosed())
}

// === === === === === === === === === === === === === === === === ===
// Domain errors (error.go)
// === === === === === === === === === === === === === === === === ===

func TestSandboxDomainErrorsHaveStableMessages(testingObject *testing.T) {
	testCases := []struct {
		name            string
		domainError     error
		expectedMessage string
	}{
		{
			name:            "closed pool error message",
			domainError:     ErrPoolClosed,
			expectedMessage: "sandbox pool is closed",
		},
		{
			name:            "invalid pool size error message",
			domainError:     ErrInvalidPoolSize,
			expectedMessage: "pool size must be greater than 0",
		},
		{
			name:            "empty image name error message",
			domainError:     ErrEmptyImageName,
			expectedMessage: "image name cannot be empty",
		},
		{
			name:            "invalid memory limit error message",
			domainError:     ErrInvalidMemoryLimit,
			expectedMessage: "memory limit must be greater than or equal to 0",
		},
		{
			name:            "invalid cpu quota error message",
			domainError:     ErrInvalidCPUQuota,
			expectedMessage: "cpu quota must be greater than or equal to 0",
		},
		{
			name:            "invalid process limit error message",
			domainError:     ErrInvalidPidsLimit,
			expectedMessage: "max process count must be greater than or equal to 0",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			assertStringEquals(testingObject, testCase.expectedMessage, testCase.domainError.Error())
		})
	}
}

func TestSandboxDomainErrorsRemainMatchableWhenWrapped(testingObject *testing.T) {
	testCases := []struct {
		name        string
		domainError error
	}{
		{name: "matches wrapped closed pool error", domainError: ErrPoolClosed},
		{name: "matches wrapped invalid pool size error", domainError: ErrInvalidPoolSize},
		{name: "matches wrapped empty image name error", domainError: ErrEmptyImageName},
		{name: "matches wrapped invalid memory limit error", domainError: ErrInvalidMemoryLimit},
		{name: "matches wrapped invalid cpu quota error", domainError: ErrInvalidCPUQuota},
		{name: "matches wrapped invalid process limit error", domainError: ErrInvalidPidsLimit},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			wrappedError := fmt.Errorf("outer operation: %w", testCase.domainError)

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
	if !isArchiveUpload(request) {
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
	dockerClient, actualError := client.NewClientWithOpts(
		client.WithHost("tcp://"+server.Listener.Addr().String()),
		client.WithVersion("1.45"),
	)
	if actualError != nil {
		testingObject.Fatalf("create fake docker client: %v", actualError)
	}
	testingObject.Cleanup(func() { _ = dockerClient.Close() })

	return &Sandbox{
		ID:            "container-123",
		client:        dockerClient,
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

func respondWithInjectFailure(responseWriter http.ResponseWriter, request *http.Request) {
	respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "archive copy failed")
}

func respondWithExecCreateFailure(responseWriter http.ResponseWriter, request *http.Request) {
	if isArchiveUpload(request) {
		responseWriter.WriteHeader(http.StatusOK)
		return
	}
	if isExecCreateRequest(request) {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "exec create failed")
		return
	}
	respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
}

func respondWithExecAttachFailure(responseWriter http.ResponseWriter, request *http.Request) {
	if isArchiveUpload(request) {
		responseWriter.WriteHeader(http.StatusOK)
		return
	}
	if isExecCreateRequest(request) {
		responseWriter.Header().Set("Content-Type", "application/json")
		responseWriter.WriteHeader(http.StatusOK)
		_, _ = responseWriter.Write([]byte(`{"Id":"exec-123"}`))
		return
	}
	if strings.HasSuffix(request.URL.Path, "/start") {
		respondWithDockerHTTPError(responseWriter, http.StatusInternalServerError, "exec attach failed")
		return
	}
	respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
}

func isArchiveUpload(request *http.Request) bool {
	return request.Method == http.MethodPut && strings.Contains(request.URL.Path, "/archive")
}

func isExecCreateRequest(request *http.Request) bool {
	return request.Method == http.MethodPost && strings.HasSuffix(request.URL.Path, "/exec")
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

func registerAndUnregisterSandbox(waitGroup *sync.WaitGroup, sandboxPool *Pool, sandbox *Sandbox) {
	defer waitGroup.Done()

	sandboxPool.register(sandbox)
	sandboxPool.unregister(sandbox)
}
