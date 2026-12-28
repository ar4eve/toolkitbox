package system

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryFS is an in-memory FileSystem for service-seam tests.
type MemoryFS struct {
	mu    sync.RWMutex
	Files map[string][]byte
}

func NewMemoryFS() *MemoryFS { return &MemoryFS{Files: map[string][]byte{}} }

func (f *MemoryFS) SetFile(name, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Files[name] = []byte(content)
}

func (f *MemoryFS) ReadFile(name string) ([]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if data, ok := f.Files[name]; ok {
		return append([]byte(nil), data...), nil
	}
	return nil, os.ErrNotExist
}

func (f *MemoryFS) Stat(name string) (os.FileInfo, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if _, ok := f.Files[name]; ok {
		return memoryFileInfo{name: name, size: int64(len(f.Files[name]))}, nil
	}
	return nil, os.ErrNotExist
}

func (f *MemoryFS) WriteFile(name string, data []byte, _ os.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Files[name] = append([]byte(nil), data...)
	return nil
}

type memoryFileInfo struct {
	name string
	size int64
}

func (m memoryFileInfo) Name() string       { return m.name }
func (m memoryFileInfo) Size() int64        { return m.size }
func (m memoryFileInfo) Mode() os.FileMode  { return 0o600 }
func (m memoryFileInfo) ModTime() time.Time { return time.Time{} }
func (m memoryFileInfo) IsDir() bool        { return false }
func (m memoryFileInfo) Sys() any           { return nil }

type FakeClock struct{ NowTime time.Time }

func (c FakeClock) Now() time.Time {
	if c.NowTime.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return c.NowTime
}

type FakeEnv struct{ Values map[string]string }

func (e FakeEnv) Getenv(key string) string { return e.Values[key] }
func (e FakeEnv) LookupEnv(key string) (string, bool) {
	v, ok := e.Values[key]
	return v, ok
}
func (e FakeEnv) Environ() []string {
	keys := make([]string, 0, len(e.Values))
	for k := range e.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+e.Values[k])
	}
	return out
}

type FakeHTTP struct {
	DoFn func(*http.Request) (*http.Response, error)
}

func (f FakeHTTP) Do(req *http.Request) (*http.Response, error) {
	if f.DoFn == nil {
		return nil, errors.New("fake HTTP: no handler")
	}
	return f.DoFn(req)
}

type FakeCommander struct {
	CommandFn func(ctx context.Context, name string, args []string, env []string) Process
}

func (c FakeCommander) Command(ctx context.Context, name string, args []string, env []string) Process {
	if c.CommandFn == nil {
		return &FakeProcess{StartErr: errors.New("fake command runner: no handler")}
	}
	return c.CommandFn(ctx, name, args, env)
}

type FakeProcess struct {
	StartErr error
	WaitErr  error
	Stderr   io.Writer
	Started  bool
	Stdout   io.ReadCloser
	Stdin    io.WriteCloser
}

func (p *FakeProcess) StdinPipe() (io.WriteCloser, error) {
	if p.Stdin == nil {
		p.Stdin = nopWriteCloser{}
	}
	return p.Stdin, nil
}
func (p *FakeProcess) StdoutPipe() (io.ReadCloser, error) {
	if p.Stdout == nil {
		p.Stdout = io.NopCloser(strings.NewReader(""))
	}
	return p.Stdout, nil
}
func (p *FakeProcess) SetStderr(w io.Writer) { p.Stderr = w }
func (p *FakeProcess) Start() error {
	if p.StartErr != nil {
		return p.StartErr
	}
	p.Started = true
	return nil
}
func (p *FakeProcess) Wait() error { return p.WaitErr }

type nopWriteCloser struct{}

func (nopWriteCloser) Write(b []byte) (int, error) { return len(b), nil }
func (nopWriteCloser) Close() error                { return nil }
