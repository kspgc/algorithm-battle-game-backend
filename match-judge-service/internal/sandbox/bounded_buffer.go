package sandbox

import (
	"bytes"
	"sync"
)

type boundedBuffer struct {
	lock     sync.Mutex
	storage  bytes.Buffer
	maxBytes int
}

func newBoundedBuffer(maxBytes int) *boundedBuffer {
	return &boundedBuffer{
		maxBytes: maxBytes,
	}
}

func (buffer *boundedBuffer) Write(data []byte) (int, error) {
	buffer.lock.Lock()
	defer buffer.lock.Unlock()

	if buffer.isFull() {
		return len(data), nil
	}

	acceptedData := buffer.truncateToAvailableSpace(data)
	buffer.storage.Write(acceptedData)

	return len(data), nil
}

func (buffer *boundedBuffer) String() string {
	buffer.lock.Lock()
	defer buffer.lock.Unlock()

	return buffer.storage.String()
}

// === === === === === === === === === === === === === === === === ===

func (buffer *boundedBuffer) isFull() bool {
	return buffer.storage.Len() >= buffer.maxBytes
}

func (buffer *boundedBuffer) truncateToAvailableSpace(data []byte) []byte {
	availableBytes := buffer.maxBytes - buffer.storage.Len()
	if len(data) <= availableBytes {
		return data
	}
	return data[:availableBytes]
}
