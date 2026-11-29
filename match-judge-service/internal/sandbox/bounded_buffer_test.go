package sandbox

import (
	"strings"
	"sync"
	"testing"
)

type writeOutcome struct {
	writtenLength int
	writeError    error
}

func TestBoundedBufferWriteBoundaryBehavior(testingObject *testing.T) {
	testCases := []struct {
		name                  string
		maximumBytes          int
		dataToWrite           []byte
		expectedStoredContent string
		expectedWrittenLength int
	}{
		{name: "stores nothing when capacity is zero", maximumBytes: 0, dataToWrite: []byte("data"), expectedStoredContent: "", expectedWrittenLength: 4},
		{name: "accepts empty data and keeps content unchanged", maximumBytes: 8, dataToWrite: []byte(""), expectedStoredContent: "", expectedWrittenLength: 0},
		{name: "stores all data when size exactly reaches capacity", maximumBytes: 5, dataToWrite: []byte("hello"), expectedStoredContent: "hello", expectedWrittenLength: 5},
		{name: "truncates data when size exceeds capacity and reports original length", maximumBytes: 5, dataToWrite: []byte("hello world"), expectedStoredContent: "hello", expectedWrittenLength: 11},
		{name: "stores nothing when capacity is negative", maximumBytes: -1, dataToWrite: []byte("data"), expectedStoredContent: "", expectedWrittenLength: 4},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			boundedBufferSubject := newBoundedBuffer(testCase.maximumBytes)

			actualWrittenLength, actualError := boundedBufferSubject.Write(testCase.dataToWrite)

			assertNoWriteError(testingObject, actualError)
			assertIntegerEquals(testingObject, testCase.expectedWrittenLength, actualWrittenLength)
			assertStringEquals(testingObject, testCase.expectedStoredContent, boundedBufferSubject.String())
		})
	}
}

func TestBoundedBufferSequentialWrites(testingObject *testing.T) {
	testCases := []struct {
		name                  string
		maximumBytes          int
		payloads              [][]byte
		expectedStoredContent string
	}{
		{
			name:                  "stops accepting data at capacity",
			maximumBytes:          5,
			payloads:              [][]byte{[]byte("abc"), []byte("def"), []byte("ghi")},
			expectedStoredContent: "abcde",
		},
		{
			name:                  "truncates only the overflowing chunk",
			maximumBytes:          10,
			payloads:              [][]byte{[]byte("1234567"), []byte("8901234")},
			expectedStoredContent: "1234567890",
		},
	}

	for _, testCase := range testCases {
		testingObject.Run(testCase.name, func(testingObject *testing.T) {
			boundedBufferSubject := newBoundedBuffer(testCase.maximumBytes)

			actualWrittenLengths := writePayloads(testingObject, boundedBufferSubject, testCase.payloads)

			for payloadIndex, actualWrittenLength := range actualWrittenLengths {
				assertIntegerEquals(testingObject, len(testCase.payloads[payloadIndex]), actualWrittenLength)
			}
			assertStringEquals(testingObject, testCase.expectedStoredContent, boundedBufferSubject.String())
		})
	}
}

func TestBoundedBufferConcurrentWrites(testingObject *testing.T) {
	const (
		maximumBytes          = 25
		writerCount           = 32
		writeSize             = 7
		expectedStoredContent = "abcdefgabcdefgabcdefgabcd"
	)

	boundedBufferSubject := newBoundedBuffer(maximumBytes)
	waitGroup := &sync.WaitGroup{}
	startSignal := make(chan struct{})
	writtenLengthChannel := make(chan writeOutcome, writerCount)
	for writerIndex := 0; writerIndex < writerCount; writerIndex++ {
		waitGroup.Add(1)
		go writeRepeatedly(waitGroup, startSignal, boundedBufferSubject, []byte("abcdefg"), 1, writtenLengthChannel)
	}

	close(startSignal)
	waitGroup.Wait()
	close(writtenLengthChannel)

	assertWriteOutcomes(testingObject, writtenLengthChannel, writeSize)
	assertStringEquals(testingObject, expectedStoredContent, boundedBufferSubject.String())
}

func TestBoundedBufferConcurrentReadsAndWrites(testingObject *testing.T) {
	const (
		maximumBytes    = 25
		writerCount     = 16
		readerCount     = 16
		writeIterations = 100
		readIterations  = 100
	)

	boundedBufferSubject := newBoundedBuffer(maximumBytes)
	waitGroup := &sync.WaitGroup{}
	startSignal := make(chan struct{})
	dataToWrite := []byte("abcdefg")
	expectedStoredContent := strings.Repeat("abcdefg", maximumBytes/len(dataToWrite)+1)[:maximumBytes]
	writtenLengthChannel := make(chan writeOutcome, writerCount*writeIterations)
	for writerIndex := 0; writerIndex < writerCount; writerIndex++ {
		waitGroup.Add(1)
		go writeRepeatedly(waitGroup, startSignal, boundedBufferSubject, dataToWrite, writeIterations, writtenLengthChannel)
	}
	for readerIndex := 0; readerIndex < readerCount; readerIndex++ {
		waitGroup.Add(1)
		go readRepeatedly(waitGroup, startSignal, testingObject, boundedBufferSubject, readIterations, maximumBytes, expectedStoredContent)
	}

	close(startSignal)
	waitGroup.Wait()
	close(writtenLengthChannel)

	assertWriteOutcomes(testingObject, writtenLengthChannel, len(dataToWrite))
	assertStringEquals(testingObject, expectedStoredContent, boundedBufferSubject.String())
}

func writePayloads(testingObject *testing.T, boundedBufferSubject *boundedBuffer, payloads [][]byte) []int {
	testingObject.Helper()

	writtenLengths := make([]int, 0, len(payloads))
	for _, payload := range payloads {
		writtenLength, actualError := boundedBufferSubject.Write(payload)
		assertNoWriteError(testingObject, actualError)
		writtenLengths = append(writtenLengths, writtenLength)
	}
	return writtenLengths
}

func writeRepeatedly(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, boundedBufferSubject *boundedBuffer, dataToWrite []byte, iterations int, writtenLengthChannel chan<- writeOutcome) {
	defer waitGroup.Done()
	<-startSignal

	for iteration := 0; iteration < iterations; iteration++ {
		writtenLength, writeError := boundedBufferSubject.Write(dataToWrite)
		writtenLengthChannel <- writeOutcome{writtenLength: writtenLength, writeError: writeError}
	}
}

func readRepeatedly(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, testingObject *testing.T, boundedBufferSubject *boundedBuffer, iterations int, maximumBytes int, expectedStoredContent string) {
	defer waitGroup.Done()
	<-startSignal

	for iteration := 0; iteration < iterations; iteration++ {
		actualContent := boundedBufferSubject.String()
		if len(actualContent) > maximumBytes {
			testingObject.Errorf("bounded buffer stored %d bytes which exceeds maximumBytes %d", len(actualContent), maximumBytes)
			continue
		}
		if actualContent != expectedStoredContent[:len(actualContent)] {
			testingObject.Errorf("bounded buffer content %q is not the expected prefix %q", actualContent, expectedStoredContent)
		}
	}
}

func assertWriteOutcomes(testingObject *testing.T, writtenLengthChannel <-chan writeOutcome, expectedWrittenLength int) {
	testingObject.Helper()

	for actualOutcome := range writtenLengthChannel {
		assertNoWriteError(testingObject, actualOutcome.writeError)
		assertIntegerEquals(testingObject, expectedWrittenLength, actualOutcome.writtenLength)
	}
}

func assertNoWriteError(testingObject *testing.T, actualError error) {
	testingObject.Helper()

	if actualError != nil {
		testingObject.Fatalf("expected no write error, but got: %v", actualError)
	}
}

func assertIntegerEquals(testingObject *testing.T, expected int, actual int) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected integer %d, but got %d", expected, actual)
	}
}

func assertStringEquals(testingObject *testing.T, expected string, actual string) {
	testingObject.Helper()

	if actual != expected {
		testingObject.Fatalf("expected string %q, but got %q", expected, actual)
	}
}
