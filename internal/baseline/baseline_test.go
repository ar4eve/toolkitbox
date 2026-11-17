package baseline

import (
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/scanner"
)

var now = time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

func TestObserveFirstRunSeedsBaseline(t *testing.T) {
	b := New()
	msg := b.Observe("claude", "github", scanner.ProbeResult{Status: "ok", Tools: 25}, now)

	if msg != "" {
		t.Errorf("first run should not produce a regression: %q", msg)
	}
	got := b.Servers["claude|github"]
	if got.Tools != 25 || !got.LastGood.Equal(now) {
		t.Errorf("baseline not seeded: %+v", got)
	}
}

func TestObserveToolCountDrop(t *testing.T) {
	b := New()
	b.Servers["claude|github"] = ServerState{Tools: 25, LastGood: now.Add(-24 * time.Hour)}

	msg := b.Observe("claude", "github", scanner.ProbeResult{Status: "ok", Tools: 3}, now)

	if msg == "" {
		t.Fatal("expected a regression message")
	}
	if !strings.Contains(msg, "25") || !strings.Contains(msg, "3") {
		t.Errorf("message should name both counts: %q", msg)
	}
	if got := b.Servers["claude|github"]; got.Tools != 3 || !got.LastGood.Equal(now) {
		t.Errorf("baseline should be updated: %+v", got)
	}
}

func TestObserveConsecutiveFailures(t *testing.T) {
	b := New()
	b.Servers["claude|github"] = ServerState{Tools: 10, LastGood: now.Add(-24 * time.Hour)}

	first := b.Observe("claude", "github", scanner.ProbeResult{Status: "fail", Message: "boom"}, now)
	if first != "" {
		t.Errorf("single failure should be quiet: %q", first)
	}
	second := b.Observe("claude", "github", scanner.ProbeResult{Status: "fail", Message: "boom"}, now.Add(time.Hour))
	if second == "" {
		t.Error("second consecutive failure should warn")
	}
	if got := b.Servers["claude|github"]; got.ConsecutiveFail != 2 {
		t.Errorf("failure counter wrong: %+v", got)
	}
}

func TestObserveNeverGoodFailureIsQuiet(t *testing.T) {
	b := New()
	msg := b.Observe("claude", "github", scanner.ProbeResult{Status: "fail"}, now)
	if msg != "" {
		t.Errorf("no known-good state means no regression: %q", msg)
	}
}

func TestObserveAuthIsIgnored(t *testing.T) {
	b := New()
	b.Servers["claude|github"] = ServerState{Tools: 10, LastGood: now.Add(-24 * time.Hour)}

	msg := b.Observe("claude", "github", scanner.ProbeResult{Status: "auth"}, now)

	if msg != "" {
		t.Errorf("auth is not a regression: %q", msg)
	}
	if got := b.Servers["claude|github"]; got.Tools != 10 || got.ConsecutiveFail != 0 {
		t.Errorf("auth must not change state: %+v", got)
	}
}

func TestObserveRecoveryResetsFailures(t *testing.T) {
	b := New()
	b.Servers["claude|github"] = ServerState{Tools: 10, LastGood: now.Add(-48 * time.Hour), ConsecutiveFail: 2}

	_ = b.Observe("claude", "github", scanner.ProbeResult{Status: "ok", Tools: 10}, now)

	if got := b.Servers["claude|github"]; got.ConsecutiveFail != 0 {
		t.Errorf("recovery should reset failure counter: %+v", got)
	}
}

func TestLoadSaveRoundTrip(t *testing.T) {
	home := t.TempDir()
	b := New()
	_ = b.Observe("claude", "github", scanner.ProbeResult{Status: "ok", Tools: 12}, now)
	if err := Save(home, b); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != Version || got.Servers["claude|github"].Tools != 12 {
		t.Errorf("round trip failed: %+v", got)
	}
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != Version || len(got.Servers) != 0 {
		t.Errorf("missing file should yield an empty baseline: %+v", got)
	}
}
