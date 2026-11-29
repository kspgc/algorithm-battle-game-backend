package sandbox

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/client"
)

func TestNewPoolRejectsInvalidConfiguration(testingObject *testing.T) {
	testCases := []struct {
		name              string
		size              int
		useNilClient      bool
		environmentConfig SandboxEnvironmentConfig
		expectedError     error
		expectedFragment  string
	}{
		{name: "rejects zero capacity", size: 0, environmentConfig: validTestEnvironmentConfig(), expectedError: ErrInvalidPoolSize},
		{name: "rejects negative capacity", size: -1, environmentConfig: validTestEnvironmentConfig(), expectedError: ErrInvalidPoolSize},
		{name: "rejects nil docker client", size: 1, useNilClient: true, environmentConfig: validTestEnvironmentConfig(), expectedFragment: "docker client cannot be nil"},
		{name: "rejects invalid environment", size: 1, environmentConfig: SandboxEnvironmentConfig{}, expectedError: ErrEmptyImageName, expectedFragment: "invalid environment"},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			dockerClient := newOfflineDockerClient(testingObject)
			if testCase.useNilClient {
				dockerClient = nil
			}

			actualPool, actualError := NewPool(context.Background(), dockerClient, testCase.environmentConfig, testCase.size)
			closePoolIfPresent(actualPool)

			assertBooleanEquals(testingObject, true, actualPool == nil)
			if testCase.expectedError != nil {
				assertErrorIs(testingObject, testCase.expectedError, actualError)
			}
			if testCase.expectedFragment != "" {
				assertErrorContains(testingObject, actualError, testCase.expectedFragment)
			}
		})
	}
}

func TestNewPoolWarmsUpRequestedCapacity(testingObject *testing.T) {
	environmentConfig := SandboxEnvironmentConfig{
		Name:            "test",
		ImageName:       "test-image",
		WorkingDir:      "/workspace",
		Cmd:             []string{"python3", "main.py"},
		MemoryLimitMB:   64,
		CPUQuotaCores:   0.5,
		MaxProcessCount: 32,
		NetworkDisabled: true,
	}
	lifecycle := &fakeDockerLifecycle{}
	dockerClient := newFakeDockerLifecycleClient(testingObject, lifecycle)

	actualPool, actualError := NewPool(context.Background(), dockerClient, environmentConfig, 2)

	assertNoError(testingObject, actualError)
	assertPoolState(testingObject, actualPool, false, 2, 2)
	assertIntegerEquals(testingObject, 2, lifecycle.createCountSnapshot())
	actualCreateRequests := lifecycle.createRequestSnapshot()
	assertIntegerEquals(testingObject, 2, len(actualCreateRequests))
	for _, actualCreateRequest := range actualCreateRequests {
		assertStringEquals(testingObject, "test-image", actualCreateRequest.Image)
		assertStringEquals(testingObject, "/workspace", actualCreateRequest.WorkingDir)
		assertStringSliceEquals(testingObject, []string{"python3", "main.py"}, actualCreateRequest.Cmd)
		assertIntegerEquals(testingObject, 64*bytesPerMB, int(actualCreateRequest.HostConfig.Memory))
		assertIntegerEquals(testingObject, 64*bytesPerMB, int(actualCreateRequest.HostConfig.MemorySwap))
		assertIntegerEquals(testingObject, 500_000_000, int(actualCreateRequest.HostConfig.NanoCPUs))
		assertBooleanEquals(testingObject, true, actualCreateRequest.HostConfig.PidsLimit != nil)
		assertIntegerEquals(testingObject, 32, int(*actualCreateRequest.HostConfig.PidsLimit))
		assertStringEquals(testingObject, "none", actualCreateRequest.HostConfig.NetworkMode)
	}
	assertIntegerEquals(testingObject, 2, len(lifecycle.startedIdentifierSnapshot()))
	assertBooleanEquals(testingObject, true, slices.Contains(lifecycle.startedIdentifierSnapshot(), "container-1"))
	assertBooleanEquals(testingObject, true, slices.Contains(lifecycle.startedIdentifierSnapshot(), "container-2"))

	closeError := actualPool.Close(context.Background())

	assertNoError(testingObject, closeError)
	assertIntegerEquals(testingObject, 2, len(lifecycle.removedIdentifierSnapshot()))
}

func TestNewPoolWarmupFailures(testingObject *testing.T) {
	testCases := []struct {
		name                       string
		createStatusCode           int
		startStatusCode            int
		cancelContext              bool
		expectedError              error
		expectedFragments          []string
		expectedStartedIdentifiers []string
		expectedRemovedIdentifiers []string
	}{
		{
			name:              "wraps backend create failure",
			createStatusCode:  http.StatusInternalServerError,
			expectedFragments: []string{"warmup test pool", "create test container"},
		},
		{
			name:                       "removes created container when start fails",
			startStatusCode:            http.StatusInternalServerError,
			expectedFragments:          []string{"start test container"},
			expectedStartedIdentifiers: []string{"container-1"},
			expectedRemovedIdentifiers: []string{"container-1"},
		},
		{
			name:          "propagates canceled context",
			cancelContext: true,
			expectedError: context.Canceled,
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			lifecycle := &fakeDockerLifecycle{createStatusCode: testCase.createStatusCode, startStatusCode: testCase.startStatusCode}
			dockerClient := newFakeDockerLifecycleClient(testingObject, lifecycle)
			contextObject := context.Background()
			if testCase.cancelContext {
				cancelContext, cancelFunction := context.WithCancel(contextObject)
				cancelFunction()
				contextObject = cancelContext
			}

			actualPool, actualError := NewPool(contextObject, dockerClient, validTestEnvironmentConfig(), 1)

			assertBooleanEquals(testingObject, true, actualPool == nil)
			if testCase.expectedError != nil {
				assertErrorIs(testingObject, testCase.expectedError, actualError)
			}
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

func TestPoolAcquireReturnsIdleSandbox(testingObject *testing.T) {
	sandboxPool := newStateTestPool(2)
	expectedSandbox := &Sandbox{ID: "container-1"}
	sandboxPool.idle <- expectedSandbox

	actualSandbox, actualError := sandboxPool.Acquire(context.Background())

	assertNoError(testingObject, actualError)
	assertBooleanEquals(testingObject, true, actualSandbox == expectedSandbox)
	assertIntegerEquals(testingObject, 0, len(sandboxPool.idle))
}

func TestPoolAcquireContextErrors(testingObject *testing.T) {
	testCases := []struct {
		name          string
		useTimeout    bool
		expectedError error
	}{
		{name: "returns canceled context error", useTimeout: false, expectedError: context.Canceled},
		{name: "returns deadline exceeded error when resources are exhausted", useTimeout: true, expectedError: context.DeadlineExceeded},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			sandboxPool := newStateTestPool(1)
			startedChannel := make(chan struct{}, 1)
			startSignal := make(chan struct{})
			outcomeChannel := make(chan acquireOutcome, 1)
			contextObject := context.Background()
			if testCase.useTimeout {
				timeoutContext, cancelFunction := context.WithTimeout(contextObject, 50*time.Millisecond)
				defer cancelFunction()
				contextObject = timeoutContext
			} else {
				cancelContext, cancelFunction := context.WithCancel(contextObject)
				cancelFunction()
				contextObject = cancelContext
			}

			go acquireSandboxAfterStart(startedChannel, startSignal, contextObject, sandboxPool, outcomeChannel)
			<-startedChannel
			close(startSignal)
			actualOutcome := receiveAcquireOutcome(testingObject, outcomeChannel)

			assertBooleanEquals(testingObject, true, actualOutcome.sandbox == nil)
			assertErrorIs(testingObject, testCase.expectedError, actualOutcome.actualError)
			assertErrorContains(testingObject, actualOutcome.actualError, "acquire sandbox")
		})
	}
}

func TestPoolAcquireUnblocksWhenSandboxBecomesAvailable(testingObject *testing.T) {
	sandboxPool := newStateTestPool(1)
	expectedSandbox := &Sandbox{ID: "container-1"}
	startedChannel := make(chan struct{}, 1)
	startSignal := make(chan struct{})
	outcomeChannel := make(chan acquireOutcome, 1)

	go acquireSandboxAfterStart(startedChannel, startSignal, context.Background(), sandboxPool, outcomeChannel)
	<-startedChannel
	close(startSignal)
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
	startSignal := make(chan struct{})
	outcomeChannel := make(chan acquireOutcome, sandboxCount)
	for sandboxIndex := 0; sandboxIndex < sandboxCount; sandboxIndex++ {
		sandboxPool.idle <- &Sandbox{ID: fmt.Sprintf("container-%d", sandboxIndex)}
	}
	for acquireIndex := 0; acquireIndex < sandboxCount; acquireIndex++ {
		waitGroup.Add(1)
		go acquireSandboxWithWaitGroup(waitGroup, startSignal, context.Background(), sandboxPool, outcomeChannel)
	}

	close(startSignal)
	waitGroup.Wait()
	close(outcomeChannel)

	assertIntegerEquals(testingObject, sandboxCount, len(collectAcquiredSandboxes(testingObject, outcomeChannel)))
}

func TestPoolConcurrentAcquireAndCloseTargetsAreDisjoint(testingObject *testing.T) {
	const (
		acquireCount = 32
		roundCount   = 50
	)

	for roundIndex := 0; roundIndex < roundCount; roundIndex++ {
		acquiredSandboxes, closeTargets := runAcquireAndCloseRound(testingObject, acquireCount)
		assertNoAcquiredSandboxWasClosed(testingObject, acquiredSandboxes, closeTargets)
	}
}

func TestPoolReleaseIgnoredSandboxes(testingObject *testing.T) {
	testCases := []struct {
		name    string
		sandbox *Sandbox
	}{
		{name: "ignores nil sandbox", sandbox: nil},
		{name: "ignores unregistered sandbox", sandbox: &Sandbox{ID: "container-1"}},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			sandboxPool := newStateTestPool(2)

			sandboxPool.Release(testCase.sandbox)

			assertPoolState(testingObject, sandboxPool, false, 0, 0)
		})
	}
}

func TestPoolReleaseRegisteredSandboxReplacesIt(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	dockerClient := newFakeDockerLifecycleClient(testingObject, lifecycle)
	sandboxPool := newReplacementTestPool(dockerClient)
	oldSandbox := &Sandbox{ID: "container-old"}
	sandboxPool.register(oldSandbox)

	sandboxPool.Release(oldSandbox)
	replacementSandbox := receiveSandboxFromIdle(testingObject, sandboxPool)

	assertStringEquals(testingObject, "container-1", replacementSandbox.ID)
	assertPoolState(testingObject, sandboxPool, false, 1, 0)
	assertStringSliceEquals(testingObject, []string{"container-old"}, lifecycle.removedIdentifierSnapshot())
	assertIntegerEquals(testingObject, 1, lifecycle.createCountSnapshot())
	assertStringSliceEquals(testingObject, []string{"container-1"}, lifecycle.startedIdentifierSnapshot())

	closeError := sandboxPool.Close(context.Background())

	assertNoError(testingObject, closeError)
	assertIntegerEquals(testingObject, 2, len(lifecycle.removedIdentifierSnapshot()))
}

func TestPoolDoubleReleaseDoesNotReplaceTwice(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{requestCompletionChannel: make(chan struct{}, 16)}
	dockerClient := newFakeDockerLifecycleClient(testingObject, lifecycle)
	sandboxPool := newReplacementTestPool(dockerClient)
	oldSandbox := &Sandbox{ID: "container-old"}
	sandboxPool.register(oldSandbox)

	sandboxPool.Release(oldSandbox)
	replacementSandbox := receiveSandboxFromIdle(testingObject, sandboxPool)
	drainCompletionSignals(lifecycle.requestCompletionChannel)
	createCountAfterFirstRelease := lifecycle.createCountSnapshot()
	removedCountAfterFirstRelease := len(lifecycle.removedIdentifierSnapshot())

	sandboxPool.Release(oldSandbox)
	assertNoReplacementWasTriggered(testingObject, lifecycle.requestCompletionChannel)

	assertStringEquals(testingObject, "container-1", replacementSandbox.ID)
	assertIntegerEquals(testingObject, createCountAfterFirstRelease, lifecycle.createCountSnapshot())
	assertIntegerEquals(testingObject, removedCountAfterFirstRelease, len(lifecycle.removedIdentifierSnapshot()))
	assertPoolState(testingObject, sandboxPool, false, 1, 0)

	closeError := sandboxPool.Close(context.Background())

	assertNoError(testingObject, closeError)
}

func TestWorkerReplaceSandboxStopsWhenPoolIsClosed(testingObject *testing.T) {
	lifecycle := &fakeDockerLifecycle{}
	dockerClient := newFakeDockerLifecycleClient(testingObject, lifecycle)
	sandboxPool := newReplacementTestPool(dockerClient)
	sandboxPool.closeAndDrain()

	sandboxPool.replaceSandbox(&Sandbox{ID: "container-old"})

	assertStringSliceEquals(testingObject, []string{"container-old"}, lifecycle.removedIdentifierSnapshot())
	assertIntegerEquals(testingObject, 0, lifecycle.createCountSnapshot())
	assertIntegerEquals(testingObject, 0, len(lifecycle.startedIdentifierSnapshot()))
	assertBooleanEquals(testingObject, true, sandboxPool.isClosed())
}

// === === === === === === === === === === === === === === === === ===
// Fake Docker daemon
// === === === === === === === === === === === === === === === === ===

type fakeDockerLifecycle struct {
	lock                     sync.Mutex
	createCount              int
	createRequests           []capturedContainerCreateRequest
	createdIdentifiers       []string
	startedIdentifiers       []string
	removedIdentifiers       []string
	createStatusCode         int
	startStatusCode          int
	removeStatusCode         int
	requestCompletionChannel chan struct{}
}

func (lifecycle *fakeDockerLifecycle) handle(responseWriter http.ResponseWriter, request *http.Request) {
	switch {
	case isContainerCreateRequest(request):
		lifecycle.handleCreate(responseWriter, request)
	case request.Method == http.MethodPost:
		containerIdentifier, isStartRequest := extractDockerContainerIdentifier(request.URL.Path, "/start")
		if isStartRequest {
			lifecycle.handleStart(responseWriter, containerIdentifier)
			return
		}
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
	case request.Method == http.MethodDelete:
		containerIdentifier, isRemoveRequest := extractDockerContainerIdentifier(request.URL.Path, "")
		if isRemoveRequest {
			lifecycle.handleRemove(responseWriter, request, containerIdentifier)
			return
		}
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
	default:
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unexpected request")
	}
}

func (lifecycle *fakeDockerLifecycle) handleCreate(responseWriter http.ResponseWriter, request *http.Request) {
	capturedRequest, decodeError := decodeContainerCreateRequest(request)
	if decodeError != nil || !isUsableContainerCreateRequest(capturedRequest) {
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "invalid container create request")
		return
	}

	lifecycle.lock.Lock()
	lifecycle.createCount++
	createdIdentifier := fmt.Sprintf("container-%d", lifecycle.createCount)
	statusCode := lifecycle.createStatusCode
	lifecycle.createRequests = append(lifecycle.createRequests, capturedRequest)
	lifecycle.createdIdentifiers = append(lifecycle.createdIdentifiers, createdIdentifier)
	lifecycle.lock.Unlock()

	if statusCode >= http.StatusBadRequest {
		lifecycle.signalRequestCompletion()
		respondWithDockerHTTPError(responseWriter, statusCode, "create failure")
		return
	}
	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusCreated)
	_, _ = fmt.Fprintf(responseWriter, `{"Id":%q,"Warnings":[]}`, createdIdentifier)
	lifecycle.signalRequestCompletion()
}

func (lifecycle *fakeDockerLifecycle) handleStart(responseWriter http.ResponseWriter, containerIdentifier string) {
	lifecycle.lock.Lock()
	isKnownContainer := slices.Contains(lifecycle.createdIdentifiers, containerIdentifier)
	statusCode := lifecycle.startStatusCode
	if isKnownContainer {
		lifecycle.startedIdentifiers = append(lifecycle.startedIdentifiers, containerIdentifier)
	}
	lifecycle.lock.Unlock()

	if !isKnownContainer {
		lifecycle.signalRequestCompletion()
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "unknown container")
		return
	}
	if statusCode >= http.StatusBadRequest {
		lifecycle.signalRequestCompletion()
		respondWithDockerHTTPError(responseWriter, statusCode, "start failure")
		return
	}
	responseWriter.WriteHeader(http.StatusNoContent)
	lifecycle.signalRequestCompletion()
}

func (lifecycle *fakeDockerLifecycle) handleRemove(responseWriter http.ResponseWriter, request *http.Request, containerIdentifier string) {
	if request.URL.Query().Get("force") != "1" {
		respondWithDockerHTTPError(responseWriter, http.StatusNotFound, "remove requires force")
		return
	}

	lifecycle.lock.Lock()
	lifecycle.removedIdentifiers = append(lifecycle.removedIdentifiers, containerIdentifier)
	statusCode := lifecycle.removeStatusCode
	lifecycle.lock.Unlock()
	if statusCode >= http.StatusBadRequest {
		lifecycle.signalRequestCompletion()
		respondWithDockerHTTPError(responseWriter, statusCode, "remove failure")
		return
	}
	responseWriter.WriteHeader(http.StatusNoContent)
	lifecycle.signalRequestCompletion()
}

func (lifecycle *fakeDockerLifecycle) signalRequestCompletion() {
	lifecycle.lock.Lock()
	requestCompletionChannel := lifecycle.requestCompletionChannel
	lifecycle.lock.Unlock()
	if requestCompletionChannel == nil {
		return
	}

	select {
	case requestCompletionChannel <- struct{}{}:
	default:
	}
}

func (lifecycle *fakeDockerLifecycle) createCountSnapshot() int {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	return lifecycle.createCount
}

func (lifecycle *fakeDockerLifecycle) createRequestSnapshot() []capturedContainerCreateRequest {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	snapshot := make([]capturedContainerCreateRequest, len(lifecycle.createRequests))
	copy(snapshot, lifecycle.createRequests)
	return snapshot
}

func (lifecycle *fakeDockerLifecycle) startedIdentifierSnapshot() []string {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	snapshot := make([]string, len(lifecycle.startedIdentifiers))
	copy(snapshot, lifecycle.startedIdentifiers)
	return snapshot
}

func (lifecycle *fakeDockerLifecycle) removedIdentifierSnapshot() []string {
	lifecycle.lock.Lock()
	defer lifecycle.lock.Unlock()

	snapshot := make([]string, len(lifecycle.removedIdentifiers))
	copy(snapshot, lifecycle.removedIdentifiers)
	return snapshot
}

func isUsableContainerCreateRequest(captured capturedContainerCreateRequest) bool {
	return captured.Image != "" &&
		captured.WorkingDir != "" &&
		len(captured.Cmd) > 0 &&
		captured.HostConfig.Memory >= 0 &&
		captured.HostConfig.MemorySwap >= 0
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

func newFakeDockerLifecycleClient(testingObject *testing.T, lifecycle *fakeDockerLifecycle) *client.Client {
	server := newFakeDockerHTTPServer(testingObject, lifecycle.handle)
	return newDockerClientForServer(testingObject, server)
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

func acquireSandboxAfterStart(startedChannel chan<- struct{}, startSignal <-chan struct{}, contextObject context.Context, sandboxPool *Pool, outcomeChannel chan<- acquireOutcome) {
	startedChannel <- struct{}{}
	<-startSignal

	acquireSandbox(contextObject, sandboxPool, outcomeChannel)
}

func acquireSandboxWithWaitGroup(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, contextObject context.Context, sandboxPool *Pool, outcomeChannel chan<- acquireOutcome) {
	defer waitGroup.Done()
	<-startSignal

	acquireSandbox(contextObject, sandboxPool, outcomeChannel)
}

func closeAndDrainWithWaitGroup(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, sandboxPool *Pool, targetChannel chan<- []*Sandbox) {
	defer waitGroup.Done()
	<-startSignal

	targets, _ := sandboxPool.closeAndDrain()
	targetChannel <- targets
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

func receiveSandboxFromIdle(testingObject *testing.T, sandboxPool *Pool) *Sandbox {
	select {
	case sandbox := <-sandboxPool.idle:
		return sandbox
	case <-time.After(2 * time.Second):
		testingObject.Fatal("timed out waiting for replacement sandbox")
		return nil
	}
}

func collectAcquiredSandboxes(testingObject *testing.T, outcomeChannel <-chan acquireOutcome) map[*Sandbox]struct{} {
	acquiredSandboxes := make(map[*Sandbox]struct{})
	for actualOutcome := range outcomeChannel {
		if actualOutcome.actualError != nil {
			assertErrorIs(testingObject, ErrPoolClosed, actualOutcome.actualError)
			continue
		}
		acquiredSandboxes[actualOutcome.sandbox] = struct{}{}
	}
	return acquiredSandboxes
}

func runAcquireAndCloseRound(testingObject *testing.T, acquireCount int) (map[*Sandbox]struct{}, []*Sandbox) {
	sandboxPool := newStateTestPool(acquireCount)
	waitGroup := &sync.WaitGroup{}
	startSignal := make(chan struct{})
	outcomeChannel := make(chan acquireOutcome, acquireCount)
	targetChannel := make(chan []*Sandbox, 1)
	for sandboxIndex := 0; sandboxIndex < acquireCount; sandboxIndex++ {
		sandbox := &Sandbox{ID: fmt.Sprintf("container-%d", sandboxIndex)}
		sandboxPool.register(sandbox)
		sandboxPool.idle <- sandbox
	}

	for acquireIndex := 0; acquireIndex < acquireCount; acquireIndex++ {
		waitGroup.Add(1)
		go acquireSandboxWithWaitGroup(waitGroup, startSignal, context.Background(), sandboxPool, outcomeChannel)
	}
	waitGroup.Add(1)
	go closeAndDrainWithWaitGroup(waitGroup, startSignal, sandboxPool, targetChannel)

	close(startSignal)
	waitGroup.Wait()
	close(outcomeChannel)
	acquiredSandboxes := collectAcquiredSandboxes(testingObject, outcomeChannel)
	return acquiredSandboxes, <-targetChannel
}

func assertNoAcquiredSandboxWasClosed(testingObject *testing.T, acquiredSandboxes map[*Sandbox]struct{}, closeTargets []*Sandbox) {
	for acquiredSandbox := range acquiredSandboxes {
		if slices.Contains(closeTargets, acquiredSandbox) {
			testingObject.Fatalf("BUG_REPORT: Acquire returned sandbox %s that closeAndDrain selected for destruction", acquiredSandbox.ID)
		}
	}
}

func drainCompletionSignals(completionChannel <-chan struct{}) {
	for {
		select {
		case <-completionChannel:
		default:
			return
		}
	}
}

func assertNoReplacementWasTriggered(testingObject *testing.T, completionChannel <-chan struct{}) {
	select {
	case <-completionChannel:
		testingObject.Fatal("BUG_REPORT: a second Release triggered another replacement request")
	case <-time.After(100 * time.Millisecond):
	}
}
