package sandbox

import (
	"bufio"
	"bytes"
	"io"
	"sync"

	"github.com/docker/docker/client"
)

const maxStderrBytes = 64 * 1024

type Sandbox struct {
	ID            string
	client        *client.Client
	workingDir    string
	entryFileName string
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
	lock  sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (sandbox *Sandbox) StartProcess() (*BotProcess, error) {
}

func (sandbox *Sandbox) SendLine() error {
}

func (sandbox *Sandbox) ReadLine() (string, error) {
}

func (process *BotProcess) Stderr() string {
}

func (process *BotProcess) Close() {
}

func (buffer *boundedBuffer) Write() {
}

func (buffer *boundedBuffer) String() string {
}
