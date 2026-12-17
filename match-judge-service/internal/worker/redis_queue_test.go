package worker

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func TestRedisAddressFromEnvironment(testingObject *testing.T) {
	testCases := []struct {
		name             string
		environmentValue string
		expectedAddress  string
	}{
		{name: "defaults to localhost when unset", environmentValue: "", expectedAddress: DefaultRedisAddress},
		{name: "uses configured address", environmentValue: "redis:6379", expectedAddress: "redis:6379"},
		{name: "trims configured address", environmentValue: "  redis:6379  ", expectedAddress: "redis:6379"},
		{name: "defaults to localhost for blank value", environmentValue: "   ", expectedAddress: DefaultRedisAddress},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			testingObject.Setenv(RedisAddressEnvironmentVariable, testCase.environmentValue)

			actualAddress := RedisAddressFromEnvironment()

			assertStringEquals(testingObject, testCase.expectedAddress, actualAddress)
		})
	}
}

func TestRedisQueueRoundTripOperations(testingObject *testing.T) {
	miniServer := miniredis.RunT(testingObject)
	queue, connectError := NewRedisQueue(context.Background(), miniServer.Addr())
	assertNoError(testingObject, connectError)
	defer closeTestQueue(testingObject, queue)

	pushError := queue.PushTask(context.Background(), []byte("first-task"))
	assertNoError(testingObject, pushError)
	secondPushError := queue.PushTask(context.Background(), []byte("second-task"))
	assertNoError(testingObject, secondPushError)

	taskList, taskListError := miniServer.List(MatchTaskQueueKey)
	assertNoError(testingObject, taskListError)
	assertStringSliceEquals(testingObject, []string{"second-task", "first-task"}, taskList)
	firstTask, foundFirstTask, firstPopError := queue.PopTask(context.Background(), time.Second)
	assertNoError(testingObject, firstPopError)
	assertBooleanEquals(testingObject, true, foundFirstTask)
	assertStringEquals(testingObject, "first-task", firstTask)
	secondTask, foundSecondTask, secondPopError := queue.PopTask(context.Background(), time.Second)
	assertNoError(testingObject, secondPopError)
	assertBooleanEquals(testingObject, true, foundSecondTask)
	assertStringEquals(testingObject, "second-task", secondTask)
	missingTask, foundMissingTask, thirdPopError := queue.PopTask(context.Background(), 50*time.Millisecond)
	assertNoError(testingObject, thirdPopError)
	assertBooleanEquals(testingObject, false, foundMissingTask)
	assertStringEquals(testingObject, "", missingTask)

	resultError := queue.PushResult(context.Background(), []byte(`{"status":"running"}`))
	assertNoError(testingObject, resultError)
	resultList, resultListError := miniServer.List(MatchResultQueueKey)
	assertNoError(testingObject, resultListError)
	assertStringSliceEquals(testingObject, []string{`{"status":"running"}`}, resultList)

	deadTaskError := queue.PushDeadTask(context.Background(), "broken-task")
	assertNoError(testingObject, deadTaskError)
	deadTaskList, deadTaskListError := miniServer.List(MatchTaskDeadQueueKey)
	assertNoError(testingObject, deadTaskListError)
	assertStringSliceEquals(testingObject, []string{"broken-task"}, deadTaskList)
}

func TestNewRedisQueueRejectsUnreachableServer(testingObject *testing.T) {
	miniServer := miniredis.RunT(testingObject)
	address := miniServer.Addr()
	miniServer.Close()

	queue, connectError := NewRedisQueue(context.Background(), address)

	assertBooleanEquals(testingObject, true, queue == nil)
	assertBooleanEquals(testingObject, true, connectError != nil)
}

func closeTestQueue(testingObject *testing.T, queue *RedisQueue) {
	if closeError := queue.Close(); closeError != nil {
		testingObject.Fatalf("close redis queue: %v", closeError)
	}
}

func assertNoError(testingObject *testing.T, actualError error) {
	if actualError != nil {
		testingObject.Fatalf("unexpected error: %v", actualError)
	}
}

func assertStringEquals(testingObject *testing.T, expectedValue string, actualValue string) {
	if expectedValue != actualValue {
		testingObject.Fatalf("expected %q, got %q", expectedValue, actualValue)
	}
}

func assertBooleanEquals(testingObject *testing.T, expectedValue bool, actualValue bool) {
	if expectedValue != actualValue {
		testingObject.Fatalf("expected %v, got %v", expectedValue, actualValue)
	}
}

func assertStringSliceEquals(testingObject *testing.T, expectedValues []string, actualValues []string) {
	if len(expectedValues) != len(actualValues) {
		testingObject.Fatalf("expected %v, got %v", expectedValues, actualValues)
	}
	for index, expectedValue := range expectedValues {
		if expectedValue != actualValues[index] {
			testingObject.Fatalf("expected %v, got %v", expectedValues, actualValues)
		}
	}
}
