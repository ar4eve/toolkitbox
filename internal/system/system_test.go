package system

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFakeSystemSeams(t *testing.T) {
	fs := NewMemoryFS()
	fs.SetFile("/a", "hello")
	if got, err := fs.ReadFile("/a"); err != nil || string(got) != "hello" {
		t.Fatalf("ReadFile = %q, %v", got, err)
	}
	if _, err := fs.ReadFile("/missing"); err == nil {
		t.Fatal("expected missing file error")
	}
	now := time.Unix(123, 0)
	if !(FakeClock{NowTime: now}.Now().Equal(now)) {
		t.Fatal("fake clock mismatch")
	}
	env := FakeEnv{Values: map[string]string{"B": "2", "A": "1"}}
	if got := strings.Join(env.Environ(), ","); got != "A=1,B=2" {
		t.Fatalf("Environ = %q", got)
	}
	h := FakeHTTP{DoFn: func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
	}}
	resp, err := h.Do(&http.Request{})
	if err != nil || resp.StatusCode != 204 {
		t.Fatalf("HTTP do = %v, %v", resp, err)
	}
	cmd := FakeCommander{CommandFn: func(_ context.Context, name string, args, env []string) Process {
		p := &FakeProcess{}
		if name != "demo" || len(args) != 1 || args[0] != "x" || len(env) != 1 {
			t.Errorf("unexpected command args: %s %v %v", name, args, env)
		}
		return p
	}}
	p := cmd.Command(context.Background(), "demo", []string{"x"}, []string{"K=V"})
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err != nil {
		t.Fatal(err)
	}
}
