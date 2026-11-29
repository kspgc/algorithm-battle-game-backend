package sandbox

import (
	"strings"
	"sync"
	"testing"
)

// === === === === === === === === === === === === === === === === ===
// Boundary and capacity tests
// === === === === === === === === === === === === === === === === ===

func TestBoundedBufferWriteBoundaryBehavior(testingObject *testing.T) {
	testCases := []struct {
		name                  string
		maximumBytes          int
		dataToWrite           []byte
		expectedStoredContent string
		expectedWrittenLength int
	}{
		{
			name:                  "stores nothing when capacity is zero",
			maximumBytes:          0,
			dataToWrite:           []byte("data"),
			expectedStoredContent: "",
			expectedWrittenLength: 4,
		},
		{
			name:                  "accepts empty data and keeps content unchanged",
			maximumBytes:          8,
			dataToWrite:           []byte(""),
			expectedStoredContent: "",
			expectedWrittenLength: 0,
		},
		{
			name:                  "stores all data when size exactly reaches capacity",
			maximumBytes:          5,
			dataToWrite:           []byte("hello"),
			expectedStoredContent: "hello",
			expectedWrittenLength: 5,
		},
		{
			name:                  "truncates data when size exceeds capacity and reports original length",
			maximumBytes:          5,
			dataToWrite:           []byte("hello world"),
			expectedStoredContent: "hello",
			expectedWrittenLength: 11,
		},
		{
			name:                  "stores nothing when capacity is negative",
			maximumBytes:          -1,
			dataToWrite:           []byte("data"),
			expectedStoredContent: "",
			expectedWrittenLength: 4,
		},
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

func TestBoundedBufferWriteStopsAcceptingDataAtCapacity(testingObject *testing.T) {
	boundedBufferSubject := newBoundedBuffer(5)

	firstWrittenLength, firstError := boundedBufferSubject.Write([]byte("abc"))
	secondWrittenLength, secondError := boundedBufferSubject.Write([]byte("def"))
	thirdWrittenLength, thirdError := boundedBufferSubject.Write([]byte("ghi"))

	assertNoWriteError(testingObject, firstError)
	assertNoWriteError(testingObject, secondError)
	assertNoWriteError(testingObject, thirdError)
	assertIntegerEquals(testingObject, 3, firstWrittenLength)
	assertIntegerEquals(testingObject, 3, secondWrittenLength)
	assertIntegerEquals(testingObject, 3, thirdWrittenLength)
	assertStringEquals(testingObject, "abcde", boundedBufferSubject.String())
}

func TestBoundedBufferWriteTruncatesOnlyOverflowingChunk(testingObject *testing.T) {
	boundedBufferSubject := newBoundedBuffer(10)

	firstWrittenLength, firstError := boundedBufferSubject.Write([]byte("1234567"))
	secondWrittenLength, secondError := boundedBufferSubject.Write([]byte("8901234"))

	assertNoWriteError(testingObject, firstError)
	assertNoWriteError(testingObject, secondError)
	assertIntegerEquals(testingObject, 7, firstWrittenLength)
	assertIntegerEquals(testingObject, 7, secondWrittenLength)
	assertStringEquals(testingObject, "1234567890", boundedBufferSubject.String())
}

func TestBoundedBufferStringReturnsEmptyContentForZeroCapacity(testingObject *testing.T) {
	boundedBufferSubject := newBoundedBuffer(0)

	actualContent := boundedBufferSubject.String()

	assertStringEquals(testingObject, "", actualContent)
}

// === === === === === === === === === === === === === === === === ===
// Concurrency tests
// === === === === === === === === === === === === === === === === ===

type writeOutcome struct {
	writtenLength int
	writeError    error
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
		go writeSingleChunk(waitGroup, startSignal, boundedBufferSubject, []byte("abcdefg"), writtenLengthChannel)
	}

	close(startSignal)
	waitGroup.Wait()
	close(writtenLengthChannel)

	for actualOutcome := range writtenLengthChannel {
		assertNoWriteError(testingObject, actualOutcome.writeError)
		assertIntegerEquals(testingObject, writeSize, actualOutcome.writtenLength)
	}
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

	for actualOutcome := range writtenLengthChannel {
		assertNoWriteError(testingObject, actualOutcome.writeError)
		assertIntegerEquals(testingObject, len(dataToWrite), actualOutcome.writtenLength)
	}
	assertStringEquals(testingObject, expectedStoredContent, boundedBufferSubject.String())
}

// === === === === === === === === === === === === === === === === ===
// Test helpers
// === === === === === === === === === === === === === === === === ===

func writeSingleChunk(waitGroup *sync.WaitGroup, startSignal <-chan struct{}, boundedBufferSubject *boundedBuffer, dataToWrite []byte, writtenLengthChannel chan<- writeOutcome) {
	defer waitGroup.Done()
	<-startSignal

	writtenLength, writeError := boundedBufferSubject.Write(dataToWrite)
	writtenLengthChannel <- writeOutcome{writtenLength: writtenLength, writeError: writeError}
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
