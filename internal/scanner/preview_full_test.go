package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderMarkdownPreviewFullBodyAndCacheKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "SKILL.md")
	var b strings.Builder
	b.WriteString("---\nname: long\ndescription: demo\n---\n# Long skill\n\n")
	for i := 0; i < 80; i++ {
		b.WriteString("line content for the long preview section\n\n")
	}
	b.WriteString("FINAL-MARKER\n")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	capped := RenderMarkdownPreview(p, 60, 30, true)
	full := RenderMarkdownPreview(p, 60, 0, true)
	if strings.Contains(capped, "FINAL-MARKER") {
		t.Fatal("capped preview should not include the end marker")
	}
	if !strings.Contains(full, "FINAL-MARKER") {
		t.Fatal("full preview should include the end marker")
	}
	// Cache must keep capped and full renders separate for the same file.
	if strings.Contains(RenderMarkdownPreview(p, 60, 30, true), "FINAL-MARKER") {
		t.Fatal("capped preview was polluted by the cached full render")
	}
}
