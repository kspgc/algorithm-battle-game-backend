package sandbox

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
)

const maxStdoutLineBytes = 1024 * 1024

type BotProcess struct {
	execID       string
	stdin        io.WriteCloser
	stdoutLines  <-chan lineReadResult
	stderrBuffer *boundedBuffer
	closeOnce    sync.Once
	cleanup      func()
}

type lineReadResult struct {
	content string
	err     error
}

func (process *BotProcess) SendLine(payload string) error {
	if _, err := fmt.Fprintln(process.stdin, payload); err != nil {
		return fmt.Errorf("write to process stdin: %w", err)
	}
	return nil
}

func (process *BotProcess) ReadLine(ctx context.Context) (string, error) {
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("read from process stdout: %w", ctx.Err())

	case result, isOpen := <-process.stdoutLines:
		if !isOpen {
			return "", fmt.Errorf("read from process stdout: %w", io.EOF)
		}
		if result.err != nil {
			return "", fmt.Errorf("read from process stdout: %w", result.err)
		}
		return result.content, nil
	}
}

func (process *BotProcess) Stderr() string {
	return process.stderrBuffer.String()
}

func (process *BotProcess) Close() {
	process.closeOnce.Do(func() {
		if process.cleanup != nil {
			process.cleanup()
		}
	})
}

// === === === === === === === === === === === === === === === === ===

func startStdoutLineReader(stdoutStream io.Reader, stopSignal <-chan struct{}) <-chan lineReadResult {
	lineChannel := make(chan lineReadResult)
	go streamStdoutLines(stdoutStream, lineChannel, stopSignal)
	return lineChannel
}

func streamStdoutLines(stdoutStream io.Reader, lineChannel chan<- lineReadResult, stopSignal <-chan struct{}) {
	defer close(lineChannel)

	scanner := bufio.NewScanner(stdoutStream)
	scanner.Buffer(make([]byte, 0, 64*1024), maxStdoutLineBytes)

	for scanner.Scan() {
		trimmedLine := strings.TrimSpace(scanner.Text())
		if !publishLineResult(lineChannel, stopSignal, lineReadResult{content: trimmedLine}) {
			return
		}
	}

	if scanErr := scanner.Err(); scanErr != nil {
		publishLineResult(lineChannel, stopSignal, lineReadResult{err: scanErr})
	}
}

func publishLineResult(lineChannel chan<- lineReadResult, stopSignal <-chan struct{}, result lineReadResult) bool {
	select {
	case lineChannel <- result:
		return true
	case <-stopSignal:
		return false
	}
}
