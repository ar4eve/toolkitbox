package baseline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func TestBaselineTrustApprovalAndDiff(t *testing.T) {
	b := baseline.New()
	key := "claude\x00global\x00/a\x00gh"
	fps1 := map[string]string{"search": "aaa", "create": "bbb"}
	b.ObserveKey(key, scanner.ProbeResult{Status: "ok", Tools: 2, ToolNames: []string{"create", "search"}, ToolSchemaBytes: 400, ToolFingerprints: fps1, LatencyMS: 12}, time.Now())
	if diff := b.ApprovedToolDiff(key, fps1); len(diff) != 0 {
		t.Fatalf("first observation should be approved: %v", diff)
	}
	fps2 := map[string]string{"search": "aaa", "create": "CHANGED", "newtool": "ccc"}
	diff := b.ApprovedToolDiff(key, fps2)
	if len(diff) != 2 || !strings.Contains(strings.Join(diff, ","), "changed create") || !strings.Contains(strings.Join(diff, ","), "added newtool") {
		t.Fatalf("tool diff = %v", diff)
	}
	b.ObserveKey(key, scanner.ProbeResult{Status: "ok", Tools: 3, ToolNames: []string{"create", "newtool", "search"}, ToolSchemaBytes: 400, ToolFingerprints: fps2, LatencyMS: 12}, time.Now())
	if got := b.ApprovedToolDiff(key, fps2); len(got) != 2 {
		t.Errorf("change must persist until approval, got %v", got)
	}
	if !b.ApproveTools(key) {
		t.Fatal("approve failed")
	}
	if got := b.ApprovedToolDiff(key, fps2); len(got) != 0 {
		t.Errorf("approval did not clear diff: %v", got)
	}
	if st := b.Servers[key]; st.SchemaBytes != 400 || st.LatencyMS != 12 {
		t.Errorf("schema/latency not stored: %+v", st)
	}
}
