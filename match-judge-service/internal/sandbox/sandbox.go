package sandbox

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"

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
