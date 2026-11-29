package sandbox

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/client"
)

// === === === === === === === === === === === === === === === === ===
// Pool construction
// === === === === === === === === === === === === === === === === ===

func TestNewPoolRejectsInvalidCapacity(testingObject *testing.T) {
	testCases := []struct {
		name          string
		size          int
		expectedError error
	}{
		{
			name:          "rejects zero capacity",
			size:          0,
			expectedError: ErrInvalidPoolSize,
		},
		{
			name:          "rejects negative capacity",
			size:          -1,
			expectedError: ErrInvalidPoolSize,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			dockerClient := newOfflineDockerClient(testingObject)

			actualPool, actualError := NewPool(context.Background(), dockerClient, validTestEnvironmentConfig(), testCase.size)
			closePoolIfPresent(actualPool)

			assertErrorIs(testingObject, testCase.expectedError, actualError)
		})
	}
}

func TestNewPoolRejectsNilDockerClient(testingObject *testing.T) {
	actualPool, actualError := NewPool(context.Background(), nil, validTestEnvironmentConfig(), 1)

	assertBooleanEquals(testingObject, true, actualPool == nil)
	assertErrorContains(testingObject, actualError, "docker client cannot be nil")
}

func TestNewPoolRejectsInvalidEnvironment(testingObject *testing.T) {
	dockerClient := newOfflineDockerClient(testingObject)

	actualPool, actualError := NewPool(context.Background(), dockerClient, SandboxEnvironmentConfig{}, 1)

	assertBooleanEquals(testingObject, true, actualPool == nil)
	assertErrorIs(testingObject, ErrEmptyImageName, actualError)
	assertErrorContains(testingObject, actualError, "invalid environment")
}

func TestNewPoolWarmsUpRequestedCapacity(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)

	actualPool, actualError := NewPool(context.Background(), dockerClient, validTestEnvironmentConfig(), 2)

	assertNoError(testingObject, actualError)
	assertIntegerEquals(testingObject, 2, len(actualPool.idle))
	assertIntegerEquals(testingObject, 2, len(activeSandboxSnapshot(actualPool)))
	assertIntegerEquals(testingObject, 2, lifecycle.createCountSnapshot())
	closeError := actualPool.Close(context.Background())
	assertNoError(testingObject, closeError)
	assertIntegerEquals(testingObject, 2, len(lifecycle.removedIdentifierSnapshot()))
}

func TestNewPoolWrapsWarmupBackendFailure(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{createStatusCode: http.StatusInternalServerError}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)

	actualPool, actualError := NewPool(context.Background(), dockerClient, validTestEnvironmentConfig(), 1)

	assertBooleanEquals(testingObject, true, actualPool == nil)
	assertErrorContains(testingObject, actualError, "warmup test pool")
	assertErrorContains(testingObject, actualError, "create test container")
}

func TestNewPoolRemovesCreatedContainerWhenStartFails(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{startStatusCode: http.StatusInternalServerError}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)

	actualPool, actualError := NewPool(context.Background(), dockerClient, validTestEnvironmentConfig(), 1)

	assertBooleanEquals(testingObject, true, actualPool == nil)
	assertErrorContains(testingObject, actualError, "start test container")
	assertBooleanEquals(testingObject, true, slices.Contains(lifecycle.removedIdentifierSnapshot(), "container-1"))
}

func TestNewPoolPropagatesCanceledContextDuringWarmup(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)
	contextObject, cancelFunction := context.WithCancel(context.Background())
	cancelFunction()

	actualPool, actualError := NewPool(contextObject, dockerClient, validTestEnvironmentConfig(), 1)

	assertBooleanEquals(testingObject, true, actualPool == nil)
	assertErrorIs(testingObject, context.Canceled, actualError)
}

// === === === === === === === === === === === === === === === === ===
// Acquire behavior
// === === === === === === === === === === === === === === === === ===

func TestPoolAcquireReturnsIdleSandbox(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	expectedSandbox := &Sandbox{ID: "container-1"}
	sandboxPool.idle <- expectedSandbox

	actualSandbox, actualError := sandboxPool.Acquire(context.Background())

	assertNoError(testingObject, actualError)
	assertBooleanEquals(testingObject, true, actualSandbox == expectedSandbox)
}

func TestPoolAcquireReturnsCanceledContextError(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)
	contextObject, cancelFunction := context.WithCancel(context.Background())
	cancelFunction()

	actualSandbox, actualError := sandboxPool.Acquire(contextObject)

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorIs(testingObject, context.Canceled, actualError)
	assertErrorContains(testingObject, actualError, "acquire sandbox")
}

func TestPoolAcquireTimesOutWhenResourcesAreExhausted(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)
	contextObject, cancelFunction := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelFunction()

	actualSandbox, actualError := sandboxPool.Acquire(contextObject)

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorIs(testingObject, context.DeadlineExceeded, actualError)
	assertErrorContains(testingObject, actualError, "acquire sandbox")
}

func TestPoolAcquireUnblocksWhenSandboxBecomesAvailable(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)
	expectedSandbox := &Sandbox{ID: "container-1"}
	outcomeChannel := make(chan acquireOutcome, 1)

	go acquireSandbox(context.Background(), sandboxPool, outcomeChannel)
	assertAcquireIsStillBlocked(testingObject, outcomeChannel)

	sandboxPool.idle <- expectedSandbox
	actualOutcome := receiveAcquireOutcome(testingObject, outcomeChannel)

	assertNoError(testingObject, actualOutcome.actualError)
	assertBooleanEquals(testingObject, true, actualOutcome.sandbox == expectedSandbox)
}

func TestPoolAcquireAfterCloseReturnsPoolClosed(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)
	sandboxPool.closeAndDrain()

	actualSandbox, actualError := sandboxPool.Acquire(context.Background())

	assertBooleanEquals(testingObject, true, actualSandbox == nil)
	assertErrorIs(testingObject, ErrPoolClosed, actualError)
}

func TestPoolConcurrentAcquireReturnsUniqueSandboxes(testingObject *testing.T) {
	const sandboxCount = 64

	sandboxPool := newStateTestPool(sandboxCount)
	waitGroup := &sync.WaitGroup{}
	outcomeChannel := make(chan acquireOutcome, sandboxCount)
	for sandboxIndex := 0; sandboxIndex < sandboxCount; sandboxIndex++ {
		sandboxPool.idle <- &Sandbox{ID: fmt.Sprintf("container-%d", sandboxIndex)}
	}

	for acquireIndex := 0; acquireIndex < sandboxCount; acquireIndex++ {
		waitGroup.Add(1)
		go acquireSandboxWithWaitGroup(waitGroup, context.Background(), sandboxPool, outcomeChannel)
	}

	waitGroup.Wait()
	close(outcomeChannel)
	actualIdentifiers := collectAcquiredIdentifiers(testingObject, outcomeChannel)
	assertIntegerEquals(testingObject, sandboxCount, len(actualIdentifiers))
}

func TestPoolConcurrentAcquireDuringCloseDoesNotBlock(testingObject *testing.T) {
	const acquireCount = 32

	sandboxPool := newStateTestPool(acquireCount)
	waitGroup := &sync.WaitGroup{}
	outcomeChannel := make(chan acquireOutcome, acquireCount)
	for sandboxIndex := 0; sandboxIndex < 8; sandboxIndex++ {
		sandboxPool.idle <- &Sandbox{ID: fmt.Sprintf("container-%d", sandboxIndex)}
	}

	for acquireIndex := 0; acquireIndex < acquireCount; acquireIndex++ {
		waitGroup.Add(1)
		go acquireSandboxWithWaitGroup(waitGroup, context.Background(), sandboxPool, outcomeChannel)
	}

	sandboxPool.closeAndDrain()
	waitGroup.Wait()
	close(outcomeChannel)
	assertAcquireOutcomesAreTerminal(testingObject, outcomeChannel)
}

// === === === === === === === === === === === === === === === === ===
// Release behavior
// === === === === === === === === === === === === === === === === ===

func TestPoolReleaseNilSandboxIsNoOp(testingObject *testing.T) {
	sandboxPool := &Pool{}

	sandboxPool.Release(nil)

	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolReleaseUnregisteredSandboxIsNoOp(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)

	sandboxPool.Release(&Sandbox{ID: "container-1"})

	assertIntegerEquals(testingObject, 0, len(sandboxPool.idle))
	assertIntegerEquals(testingObject, 0, len(activeSandboxSnapshot(sandboxPool)))
}

func TestPoolReleaseRegisteredSandboxReplacesIt(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)
	sandboxPool := newReplacementTestPool(dockerClient)
	oldSandbox := &Sandbox{ID: "container-old"}
	sandboxPool.register(oldSandbox)

	sandboxPool.Release(oldSandbox)
	waitForCondition(testingObject, func() bool { return len(sandboxPool.idle) == 1 })
	replacementSandbox := <-sandboxPool.idle

	assertBooleanEquals(testingObject, true, replacementSandbox.ID != oldSandbox.ID)
	assertIntegerEquals(testingObject, 1, len(activeSandboxSnapshot(sandboxPool)))
	assertBooleanEquals(testingObject, true, slices.Contains(lifecycle.removedIdentifierSnapshot(), "container-old"))
	assertIntegerEquals(testingObject, 1, lifecycle.createCountSnapshot())
	closeError := sandboxPool.Close(context.Background())
	assertNoError(testingObject, closeError)
}

func TestPoolDoubleReleaseDoesNotReplaceTwice(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)
	sandboxPool := newReplacementTestPool(dockerClient)
	oldSandbox := &Sandbox{ID: "container-old"}
	sandboxPool.register(oldSandbox)

	sandboxPool.Release(oldSandbox)
	waitForCondition(testingObject, func() bool { return len(sandboxPool.idle) == 1 })
	createCountAfterFirstRelease := lifecycle.createCountSnapshot()
	removedCountAfterFirstRelease := len(lifecycle.removedIdentifierSnapshot())

	sandboxPool.Release(oldSandbox)

	assertIntegerEquals(testingObject, createCountAfterFirstRelease, lifecycle.createCountSnapshot())
	assertIntegerEquals(testingObject, removedCountAfterFirstRelease, len(lifecycle.removedIdentifierSnapshot()))
	assertIntegerEquals(testingObject, 1, len(activeSandboxSnapshot(sandboxPool)))
	assertIntegerEquals(testingObject, 1, len(sandboxPool.idle))
	closeError := sandboxPool.Close(context.Background())
	assertNoError(testingObject, closeError)
}

// === === === === === === === === === === === === === === === === ===
// Worker replacement behavior
// === === === === === === === === === === === === === === === === ===

func TestWorkerReplaceSandboxStopsWhenPoolIsClosed(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	dockerClient := newDockerClientForServer(testingObject, server)
	sandboxPool := newReplacementTestPool(dockerClient)
	sandboxPool.closeAndDrain()

	sandboxPool.replaceSandbox(&Sandbox{ID: "container-old"})

	assertIntegerEquals(testingObject, 1, len(lifecycle.removedIdentifierSnapshot()))
	assertIntegerEquals(testingObject, 0, lifecycle.createCountSnapshot())
}

// === === === === === === === === === === === === === === === === ===
// Fake Docker daemon
// === === === === === === === === === === === === === === === === ===

type fakeDockerLifecycle struct {
	lock               sync.Mutex
	createCount        int
	removedIdentifiers []string
	createStatusCode   int
	startStatusCode    int
}

func (lifecycle *fakeDockerLifecycle) handle(responseWriter http.ResponseWriter, request *http.Request) {
	switch {
	case request.Method == http.MethodPost && strings.HasSuffix(request.URL.Path, "/containers/create"):
		lifecycle.handleCreate(responseWriter)
	case request.Method == http.MethodPost && strings.HasSuffix(request.URL.Path, "/start"):
		lifecycle.handleStart(responseWriter)
	case request.Method == http.MethodDelete && strings.Contains(request.URL.Path, "/containers/"):
		lifecycle.handleRemove(responseWriter, request)
	default:
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
	}
}

func (lifecycle *fakeDockerLifecycle) handleCreate(responseWriter http.ResponseWriter) {
	lifecycle.lock.Lock()
	lifecycle.createCount++
	createdIdentifier := fmt.Sprintf("container-%d", lifecycle.createCount)
	statusCode := lifecycle.createStatusCode
	lifecycle.lock.Unlock()

	if statusCode >= http.StatusBadRequest {
		respondWithDockerHTTPError(responseWriter, statusCode, "create failure")
		return
	}
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusCreated)
	_, _ = fmt.Fprintf(responseWriter, `{"Id":%q,"Warnings":[]}`, createdIdentifier)
}

func (lifecycle *fakeDockerLifecycle) handleStart(responseWriter http.ResponseWriter) {
	lifecycle.lock.Lock()
	statusCode := lifecycle.startStatusCode
	lifecycle.lock.Unlock()

	if statusCode >= http.StatusBadRequest {
		respondWithDockerHTTPError(responseWriter, statusCode, "start failure")
		return
	}
	responseWriter.WriteHeader(http.StatusNoContent)
}

func (lifecycle *fakeDockerLifecycle) handleRemove(responseWriter http.ResponseWriter, request *http.Request) {
	lifecycle.lock.Lock()
	lifecycle.removedIdentifiers = append(lifecycle.removedIdentifiers, path.Base(request.URL.Path))
	lifecycle.lock.Unlock()

	responseWriter.WriteHeader(http.StatusNoContent)
}

func (lifecycle *fakeDockerLifecycle) createCountSnapshot() int {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	return lifecycle.createCount
}

func (lifecycle *fakeDockerLifecycle) removedIdentifierSnapshot() []string {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	snapshot := make([]string, len(lifecycle.removedIdentifiers))
	copy(snapshot, lifecycle.removedIdentifiers)
	return snapshot
}

// === === === === === === === === === === === === === === === === ===
// Shared test helpers
// === === === === === === === === === === === === === === === === ===

type acquireOutcome struct {
	sandbox     *Sandbox
	actualError error
}

func newOfflineDockerClient(testingObject *testing.T) *client.Client {
	dockerClient, actualError := client.NewClientWithOpts(
		client.WithHost("tcp://127.0.0.1:1"),
		client.WithVersion("1.45"),
	)
	if actualError != nil {
		testingObject.Fatalf("create offline docker client: %v", actualError)
	}
	testingObject.Cleanup(func() { _ = dockerClient.Close() })
	return dockerClient
}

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

func newReplacementTestPool(dockerClient *client.Client) *Pool {
	sandboxPool := newStateTestPool(2)
	sandboxPool.client = dockerClient
	sandboxPool.environment = validTestEnvironmentConfig()
	return sandboxPool
}

func closePoolIfPresent(sandboxPool *Pool) {
	if sandboxPool != nil {
		_ = sandboxPool.Close(context.Background())
	}
}

func acquireSandbox(contextObject context.Context, sandboxPool *Pool, outcomeChannel chan<- acquireOutcome) {
	sandbox, actualError := sandboxPool.Acquire(contextObject)
	outcomeChannel <- acquireOutcome{sandbox: sandbox, actualError: actualError}
}

func acquireSandboxWithWaitGroup(waitGroup *sync.WaitGroup, contextObject context.Context, sandboxPool *Pool, outcomeChannel chan<- acquireOutcome) {
	defer waitGroup.Done()

	acquireSandbox(contextObject, sandboxPool, outcomeChannel)
}

func receiveAcquireOutcome(testingObject *testing.T, outcomeChannel <-chan acquireOutcome) acquireOutcome {
	select {
	case actualOutcome := <-outcomeChannel:
		return actualOutcome
	case <-time.After(2 * time.Second):
		testingObject.Fatal("timed out waiting for acquire outcome")
		return acquireOutcome{}
	}
}

func assertAcquireIsStillBlocked(testingObject *testing.T, outcomeChannel <-chan acquireOutcome) {
	select {
	case <-outcomeChannel:
		testingObject.Fatal("acquire returned before a sandbox became available")
	case <-time.After(20 * time.Millisecond):
	}
}

func collectAcquiredIdentifiers(testingObject *testing.T, outcomeChannel <-chan acquireOutcome) map[string]struct{} {
	collectedIdentifiers := make(map[string]struct{})
	for actualOutcome := range outcomeChannel {
		assertNoError(testingObject, actualOutcome.actualError)
		collectedIdentifiers[actualOutcome.sandbox.ID] = struct{}{}
	}
	return collectedIdentifiers
}

func assertAcquireOutcomesAreTerminal(testingObject *testing.T, outcomeChannel <-chan acquireOutcome) {
	for actualOutcome := range outcomeChannel {
		if actualOutcome.actualError != nil {
			assertErrorIs(testingObject, ErrPoolClosed, actualOutcome.actualError)
			continue
		}
		assertBooleanEquals(testingObject, true, actualOutcome.sandbox != nil)
	}
}

func waitForCondition(testingObject *testing.T, condition func() bool) {
	testingObject.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	testingObject.Fatal("condition was not satisfied before timeout")
}
