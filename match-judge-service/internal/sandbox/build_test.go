package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSandboxStartProcessRunsBuildBeforeRuntime(t *testing.T) {
	fakeDocker := &buildDockerFake{buildExitCode: 0, buildOutput: "warning: unused variable\n"}
	server := newFakeDockerHTTPServer(t, fakeDocker.handle)
	sandboxSubject := newBuildTestSandbox(t, server)

	process, actualError := sandboxSubject.StartProcess(context.Background(), "int main() {}")

	assertNoError(t, actualError)
	assertBooleanEquals(t, true, process != nil)
	process.Close()

	requests := fakeDocker.execCreateRequestSnapshot()
	assertIntegerEquals(t, 2, len(requests))
	assertStringSliceEquals(t, []string{"g++", "-std=c++20", "-O2", "-pipe", "-o", "main", "main.cpp"}, requests[0].Cmd)
	assertStringSliceEquals(t, []string{"./main"}, requests[1].Cmd)
	assertBooleanEquals(t, true, requests[0].AttachStdout && requests[0].AttachStderr && !requests[0].AttachStdin)
}

func TestSandboxStartProcessReturnsBuildErrorOnNonZeroExit(t *testing.T) {
	fakeDocker := &buildDockerFake{buildExitCode: 1, buildOutput: "main.cpp:1: error: expected ';'\n"}
	server := newFakeDockerHTTPServer(t, fakeDocker.handle)
	sandboxSubject := newBuildTestSandbox(t, server)

	process, actualError := sandboxSubject.StartProcess(context.Background(), "int main() {")

	assertBooleanEquals(t, true, process == nil)
	var buildError *BuildError
	assertBooleanEquals(t, true, errors.As(actualError, &buildError))
	assertStringEquals(t, "main.cpp:1: error: expected ';'", strings.TrimSpace(buildError.Output))
	assertErrorContains(t, actualError, "build failed with exit code 1")
	assertErrorContains(t, actualError, "expected ';'")
	requests := fakeDocker.execCreateRequestSnapshot()
	assertIntegerEquals(t, 1, len(requests))
}

func TestSandboxStartProcessReturnsBuildErrorOnTimeout(t *testing.T) {
	hangRelease := make(chan struct{})
	defer close(hangRelease)
	fakeDocker := &buildDockerFake{buildHangs: true, hangRelease: hangRelease}
	server := newFakeDockerHTTPServer(t, fakeDocker.handle)
	sandboxSubject := newBuildTestSandbox(t, server)
	sandboxSubject.buildTimeout = 50 * time.Millisecond

	process, actualError := sandboxSubject.StartProcess(context.Background(), "int main() {}")

	assertBooleanEquals(t, true, process == nil)
	var buildError *BuildError
	assertBooleanEquals(t, true, errors.As(actualError, &buildError))
	assertErrorContains(t, actualError, "build timed out")
	assertBooleanEquals(t, true, errors.Is(actualError, context.DeadlineExceeded))
}

func newBuildTestSandbox(testingObject *testing.T, server *httptest.Server) *Sandbox {
	testingObject.Helper()
	sandboxSubject := newSandboxWithDockerServer(testingObject, server)
	sandboxSubject.entryFileName = "main.cpp"
	sandboxSubject.buildCommand = []string{"g++", "-std=c++20", "-O2", "-pipe", "-o", "main", "main.cpp"}
	sandboxSubject.buildTimeout = time.Second
	sandboxSubject.runCommand = []string{"./main"}
	return sandboxSubject
}

type buildDockerFake struct {
	lock          sync.Mutex
	execRequests  []capturedExecCreateRequest
	execCount     int
	buildExitCode int
	buildOutput   string
	buildHangs    bool
	hangRelease   <-chan struct{}
}

func (fakeDocker *buildDockerFake) handle(responseWriter http.ResponseWriter, request *http.Request) {
	path := request.URL.Path
	switch {
	case request.Method == http.MethodPut && strings.HasSuffix(path, "/archive"):
		_, _ = io.Copy(io.Discard, request.Body)
		responseWriter.WriteHeader(http.StatusOK)
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/exec"):
		fakeDocker.handleExecCreate(responseWriter, request)
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/start"):
		fakeDocker.handleExecAttach(responseWriter, request)
	case request.Method == http.MethodGet && strings.HasSuffix(path, "/json"):
		fakeDocker.handleExecInspect(responseWriter, request)
	default:
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
	}
}

func (fakeDocker *buildDockerFake) handleExecCreate(responseWriter http.ResponseWriter, request *http.Request) {
	capturedRequest, decodeError := decodeExecCreateRequest(request)
	if decodeError != nil {
		respondWithDockerHTTPError(responseWriter, http.StatusBadRequest, "invalid exec create request")
		return
	}

	fakeDocker.lock.Lock()
	fakeDocker.execCount++
	execID := fmt.Sprintf("exec-%d", fakeDocker.execCount)
	fakeDocker.execRequests = append(fakeDocker.execRequests, capturedRequest)
	fakeDocker.lock.Unlock()

	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(responseWriter, `{"Id":%q}`, execID)
}

func (fakeDocker *buildDockerFake) handleExecAttach(responseWriter http.ResponseWriter, request *http.Request) {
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
	if isBuildExecAttachRequest(request) {
		if fakeDocker.buildHangs {
			_ = bufferedReadWriter.Flush()
			<-fakeDocker.hangRelease
			return
		}
		_, _ = bufferedReadWriter.Write(buildDockerMultiplexedStream([]dockerStreamFrame{
			{streamType: 2, payload: []byte(fakeDocker.buildOutput)},
		}))
	} else {
		_, _ = bufferedReadWriter.Write(buildDockerMultiplexedStream([]dockerStreamFrame{
			{streamType: 1, payload: []byte("th tw la\n")},
		}))
	}
	_ = bufferedReadWriter.Flush()
}

func (fakeDocker *buildDockerFake) handleExecInspect(responseWriter http.ResponseWriter, request *http.Request) {
	exitCode := 0
	if isBuildExecAttachRequestPath(request.URL.Path) {
		exitCode = fakeDocker.buildExitCode
	}
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(responseWriter, `{"ID":"exec","Running":false,"ExitCode":%d}`, exitCode)
}

func (fakeDocker *buildDockerFake) execCreateRequestSnapshot() []capturedExecCreateRequest {
	fakeDocker.lock.Lock()
	defer fakeDocker.lock.Unlock()

	snapshot := make([]capturedExecCreateRequest, len(fakeDocker.execRequests))
	copy(snapshot, fakeDocker.execRequests)
	return snapshot
}

func isBuildExecAttachRequest(request *http.Request) bool {
	return isBuildExecAttachRequestPath(request.URL.Path)
}

func isBuildExecAttachRequestPath(requestPath string) bool {
	return requestPath == "/v1.45/exec/exec-1/start" || requestPath == "/v1.45/exec/exec-1/json"
}
