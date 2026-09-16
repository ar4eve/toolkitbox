package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func writePreviewFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "SKILL.md")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStripFrontmatter(t *testing.T) {
	in := "---\nname: x\ndescription: y\n---\n\n# Body\ntext\n"
	if got := stripFrontmatter(in); !strings.HasPrefix(got, "\n# Body") {
		t.Errorf("frontmatter not stripped: %q", got)
	}
	if got := stripFrontmatter("# No fence\ntext\n"); got != "# No fence\ntext\n" {
		t.Errorf("fenceless doc changed: %q", got)
	}
}

func TestRenderMarkdownPreview(t *testing.T) {
	p := writePreviewFile(t, "---\nname: demo\ndescription: d\n---\n\n# Demo\n\nDoes things well.\n")
	out := RenderMarkdownPreview(p, 60, 30, true)
	if out == "" {
		t.Fatal("expected rendered preview")
	}
	if strings.Contains(out, "name: demo") {
		t.Errorf("frontmatter leaked into preview:\n%s", out)
	}
	// Glamour pads and reflows with ANSI between words: strip ANSI,
	// then compare whitespace-insensitively.
	flat := strings.Join(strings.Fields(stripANSI(out)), "")
	if !strings.Contains(flat, "Demo") || !strings.Contains(flat, "Doesthingswell.") {
		t.Errorf("body missing from preview:\n%s", out)
	}
	// Cached second call returns identical output.
	if out2 := RenderMarkdownPreview(p, 60, 30, true); out2 != out {
		t.Error("cached preview differs")
	}
	if got := RenderMarkdownPreview(filepath.Join(t.TempDir(), "missing.md"), 60, 30, true); got != "" {
		t.Errorf("missing file should yield empty preview, got %q", got)
	}
}
