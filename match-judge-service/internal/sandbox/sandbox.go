package sandbox

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

const (
	maxStderrBytes     = 64 * 1024
	maxStdoutLineBytes = 1024 * 1024
)

type Sandbox struct {
	ID            string
	client        *client.Client
	workingDir    string
	entryFileName string
	sdkFiles      map[string][]byte
	runCommand    []string
}

type BotProcess struct {
	execID       string
	stdin        io.WriteCloser
	stdoutLines  <-chan lineReadResult
	stderrBuffer *boundedBuffer
	closeOnce    sync.Once
	cleanup      func()
}

type boundedBuffer struct {
	lock     sync.Mutex
	storage  bytes.Buffer
	maxBytes int
}

type lineReadResult struct {
	content string
	err     error
}

func (sandbox *Sandbox) StartProcess(ctx context.Context, playerCode string) (*BotProcess, error) {
	if err := sandbox.injectFiles(ctx, playerCode); err != nil {
		return nil, fmt.Errorf("inject files into sandbox %s: %w", sandbox.ID, err)
	}

	execID, execConnection, err := sandbox.createAndAttachExec(ctx)
	if err != nil {
		return nil, err
	}

	stdoutStream, stderrBuffer := sandbox.demultiplexOutputStreams(execConnection.Reader)
	stopReading := make(chan struct{})
	stdoutLines := startStdoutLineReader(stdoutStream, stopReading)

	return &BotProcess{
		execID:       execID,
		stdin:        execConnection.Conn,
		stdoutLines:  stdoutLines,
		stderrBuffer: stderrBuffer,
		cleanup: func() {
			close(stopReading)
			_ = execConnection.Conn.Close()
			_ = stdoutStream.Close()
		},
	}, nil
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

func (sandbox *Sandbox) createAndAttachExec(ctx context.Context) (string, types.HijackedResponse, error) {
	execOptions := container.ExecOptions{
		WorkingDir:   sandbox.workingDir,
		Cmd:          sandbox.runCommand,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
	}

	createdExec, err := sandbox.client.ContainerExecCreate(ctx, sandbox.ID, execOptions)
	if err != nil {
		return "", types.HijackedResponse{}, fmt.Errorf("create exec: %w", err)
	}

	execConnection, err := sandbox.client.ContainerExecAttach(ctx, createdExec.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return "", types.HijackedResponse{}, fmt.Errorf("attach exec: %w", err)
	}

	return createdExec.ID, execConnection, nil
}

func (sandbox *Sandbox) demultiplexOutputStreams(multiplexedStream io.Reader) (io.ReadCloser, *boundedBuffer) {
	stdoutReader, stdoutWriter := io.Pipe()
	stderrBuffer := newBoundedBuffer(maxStderrBytes)

	go func() {
		defer stdoutWriter.Close()
		_, _ = stdcopy.StdCopy(stdoutWriter, stderrBuffer, multiplexedStream)
	}()

	return stdoutReader, stderrBuffer
}

func (sandbox *Sandbox) injectFiles(ctx context.Context, playerCode string) error {
	files := make(map[string][]byte, len(sandbox.sdkFiles)+1)
	files[sandbox.entryFileName] = []byte(playerCode)

	for fileName, content := range sandbox.sdkFiles {
		files[fileName] = content
	}

	tarStream, err := buildTarArchive(files)
	if err != nil {
		return err
	}

	return sandbox.client.CopyToContainer(
		ctx,
		sandbox.ID,
		sandbox.workingDir,
		tarStream,
		container.CopyToContainerOptions{},
	)
}

func buildTarArchive(files map[string][]byte) (io.Reader, error) {
	var buffer bytes.Buffer
	tarWriter := tar.NewWriter(&buffer)

	for fileName, content := range files {
		header := &tar.Header{
			Name: fileName,
			Mode: 0644,
			Size: int64(len(content)),
		}

		if err := tarWriter.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("write tar header for %s: %w", fileName, err)
		}
		if _, err := tarWriter.Write(content); err != nil {
			return nil, fmt.Errorf("write tar content for %s: %w", fileName, err)
		}
	}

	if err := tarWriter.Close(); err != nil {
		return nil, fmt.Errorf("close tar writer: %w", err)
	}

	return &buffer, nil
}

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

func newBoundedBuffer(maxBytes int) *boundedBuffer {
	return &boundedBuffer{
		maxBytes: maxBytes,
	}
}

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
