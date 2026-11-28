package sandbox

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

const maxStderrBytes = 64 * 1024

type Sandbox struct {
	ID            string
	client        *client.Client
	workingDir    string
	entryFileName string
	sdkFiles      map[string][]byte
	runCommand    []string
}

type BotProcess struct {
	stdin        io.WriteCloser
	stdoutReader *bufio.Reader
	stderrBuffer *boundedBuffer
	closeOnce    sync.Once
	cleanup      func()
}

type boundedBuffer struct {
	lock     sync.Mutex
	storage  bytes.Buffer
	maxBytes int
}

func (sandbox *Sandbox) StartProcess(ctx context.Context, playerCode string) (*BotProcess, error) {
	if err := sandbox.injectFiles(ctx, playerCode); err != nil {
		return nil, fmt.Errorf("inject files into sandbox %s: %w", sandbox.ID, err)
	}

	execConnection, err := sandbox.createAndAttachExec(ctx)
	if err != nil {
		return nil, err
	}

	stdoutReader, stderrBuffer, closeStdout := sandbox.demultiplexOutputStreams(execConnection.Reader)

	return &BotProcess{
		stdin:        execConnection.Conn,
		stdoutReader: stdoutReader,
		stderrBuffer: stderrBuffer,
		cleanup: func() {
			_ = execConnection.Conn.Close()
			_ = closeStdout()
		},
	}, nil
}

func (process *BotProcess) SendLine(payload string) error {
	if _, err := fmt.Fprintln(process.stdin, payload); err != nil {
		return fmt.Errorf("write to process stdin: %w", err)
	}
	return nil
}
func (sandbox *Sandbox) ReadLine() (string, error) {
}

func (process *BotProcess) Stderr() string {
}

func (process *BotProcess) Close() {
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

func (sandbox *Sandbox) createAndAttachExec(ctx context.Context) (types.HijackedResponse, error) {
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
		return types.HijackedResponse{}, fmt.Errorf("create exec: %w", err)
	}

	execConnection, err := sandbox.client.ContainerExecAttach(ctx, createdExec.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return types.HijackedResponse{}, fmt.Errorf("attach exec: %w", err)
	}

	return execConnection, nil
}

func (sandbox *Sandbox) demultiplexOutputStreams(multiplexedStream io.Reader) (*bufio.Reader, *boundedBuffer, func() error) {
	stdoutReader, stdoutWriter := io.Pipe()
	stderrBuffer := newBoundedBuffer(maxStderrBytes)

	go func() {
		defer stdoutWriter.Close()
		_, _ = stdcopy.StdCopy(stdoutWriter, stderrBuffer, multiplexedStream)
	}()

	return bufio.NewReader(stdoutReader), stderrBuffer, stdoutReader.Close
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
