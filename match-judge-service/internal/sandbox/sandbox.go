package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

const (
	maxStderrBytes    = 64 * 1024
	startStageTimeout = 2 * time.Second
)

type Sandbox struct {
	ID            string
	client        *client.Client
	workingDir    string
	entryFileName string
	sdkFiles      map[string][]byte
	buildCommand  []string
	buildTimeout  time.Duration
	runCommand    []string

	owner *Pool
}

// BuildError 代表玩家程式編譯失敗或編譯逾時，屬於玩家判負而非系統錯誤。
type BuildError struct {
	Output string
	Reason string
	Err    error
}

func (buildError *BuildError) Error() string {
	reason := buildError.Reason
	if reason == "" {
		reason = "build failed"
	}

	trimmedOutput := strings.TrimSpace(buildError.Output)
	if trimmedOutput != "" {
		return fmt.Sprintf("%s: %s", reason, trimmedOutput)
	}
	if buildError.Err != nil {
		return fmt.Sprintf("%s: %v", reason, buildError.Err)
	}
	return reason
}

func (buildError *BuildError) Unwrap() error {
	return buildError.Err
}

func (sandbox *Sandbox) StartProcess(ctx context.Context, playerCode string) (*BotProcess, error) {
	injectContext, cancelInject := context.WithTimeout(ctx, startStageTimeout)
	err := sandbox.injectFiles(injectContext, playerCode)
	cancelInject()
	if err != nil {
		return nil, fmt.Errorf("inject files into sandbox %s: %w", sandbox.ID, err)
	}

	if len(sandbox.buildCommand) > 0 {
		buildContext, cancelBuild := context.WithTimeout(ctx, sandbox.resolvedBuildTimeout())
		buildError := sandbox.runBuildCommand(buildContext)
		cancelBuild()
		if buildError != nil {
			return nil, buildError
		}
	}

	startContext, cancelStart := context.WithTimeout(ctx, startStageTimeout)
	defer cancelStart()
	execID, execConnection, err := sandbox.createAndAttachExec(startContext)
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

func (sandbox *Sandbox) resolvedBuildTimeout() time.Duration {
	if sandbox.buildTimeout <= 0 {
		return defaultBuildTimeout
	}
	return sandbox.buildTimeout
}

func (sandbox *Sandbox) runBuildCommand(ctx context.Context) error {
	execOptions := container.ExecOptions{
		WorkingDir:   sandbox.workingDir,
		Cmd:          sandbox.buildCommand,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
	}

	createdExec, err := sandbox.client.ContainerExecCreate(ctx, sandbox.ID, execOptions)
	if err != nil {
		return fmt.Errorf("create build exec: %w", err)
	}

	execConnection, err := sandbox.client.ContainerExecAttach(ctx, createdExec.ID, container.ExecAttachOptions{Tty: false})
	if err != nil {
		return fmt.Errorf("attach build exec: %w", err)
	}

	outputBuffer := newBoundedBuffer(maxStderrBytes)
	copyResult := make(chan error, 1)
	go func() {
		_, copyError := stdcopy.StdCopy(outputBuffer, outputBuffer, execConnection.Reader)
		copyResult <- copyError
	}()

	var copyError error
	select {
	case copyError = <-copyResult:
		execConnection.Close()
	case <-ctx.Done():
		execConnection.Close()
		<-copyResult
		return &BuildError{
			Output: outputBuffer.String(),
			Reason: "build timed out",
			Err:    ctx.Err(),
		}
	}

	if copyError != nil {
		return fmt.Errorf("read build output: %w", copyError)
	}

	inspectResult, err := sandbox.client.ContainerExecInspect(ctx, createdExec.ID)
	if err != nil {
		return fmt.Errorf("inspect build exec: %w", err)
	}
	if inspectResult.ExitCode != 0 {
		return &BuildError{
			Output: outputBuffer.String(),
			Reason: fmt.Sprintf("build failed with exit code %d", inspectResult.ExitCode),
		}
	}

	return nil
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
