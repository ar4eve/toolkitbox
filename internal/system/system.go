// Package system collects the small host seams toolkitbox needs: filesystem
// reads, clock, HTTP, process execution, environment, and home resolution.
// Production uses Real(); tests can inject fakes without touching the host.
package system

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"
)

type FileSystem interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (os.FileInfo, error)
	WriteFile(name string, data []byte, perm os.FileMode) error
}

type Clock interface {
	Now() time.Time
}

type Environment interface {
	Getenv(key string) string
	LookupEnv(key string) (string, bool)
	Environ() []string
}

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// Process is a running or startable child process. Start is intentionally
// separate from pipe access so implementations can preserve exec.Cmd's
// StdinPipe/StdoutPipe-before-Start behavior.
type Process interface {
	StdinPipe() (io.WriteCloser, error)
	StdoutPipe() (io.ReadCloser, error)
	SetStderr(io.Writer)
	Start() error
	Wait() error
}

type Commander interface {
	Command(ctx context.Context, name string, args []string, env []string) Process
}

// System is the host service bundle injected into the scanner and probes.
type System struct {
	FS       FileSystem
	Clock    Clock
	HTTP     HTTPClient
	Commands Commander
	Env      Environment
	Home     func() (string, error)
}

// Real returns the operating-system implementation of System.
func Real() System {
	return System{
		FS:       osFS{},
		Clock:    realClock{},
		HTTP:     http.DefaultClient,
		Commands: realCommander{},
		Env:      realEnv{},
		Home:     os.UserHomeDir,
	}
}

type osFS struct{}

func (osFS) ReadFile(name string) ([]byte, error)                 { return os.ReadFile(name) }
func (osFS) Stat(name string) (os.FileInfo, error)                { return os.Stat(name) }
func (osFS) WriteFile(name string, d []byte, p os.FileMode) error { return os.WriteFile(name, d, p) }

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

type realEnv struct{}

func (realEnv) Getenv(key string) string            { return os.Getenv(key) }
func (realEnv) LookupEnv(key string) (string, bool) { return os.LookupEnv(key) }
func (realEnv) Environ() []string                   { return os.Environ() }

type realCommander struct{}

func (realCommander) Command(ctx context.Context, name string, args []string, env []string) Process {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = append([]string(nil), env...)
	}
	return &realProcess{cmd: cmd}
}

type realProcess struct {
	cmd *exec.Cmd
}

func (p *realProcess) StdinPipe() (io.WriteCloser, error) { return p.cmd.StdinPipe() }
func (p *realProcess) StdoutPipe() (io.ReadCloser, error) { return p.cmd.StdoutPipe() }
func (p *realProcess) SetStderr(w io.Writer)              { p.cmd.Stderr = w }
func (p *realProcess) Start() error                       { return p.cmd.Start() }
func (p *realProcess) Wait() error                        { return p.cmd.Wait() }

// MergeEnv appends KEY=VALUE overrides to a base environment slice.
func MergeEnv(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return nil
	}
	out := append([]string(nil), base...)
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
