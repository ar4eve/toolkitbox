package scanner

import (
	"os"
	"strings"
	"sync"
	"time"

	"charm.land/glamour/v2"
)

// previewCache memoizes rendered markdown by path+mtime+width: detail
// panes re-render on every keypress, and glamour costs milliseconds
// per render. mtime keeps edits and toggles (rename) fresh.
var previewCache = struct {
	sync.Mutex
	entries map[previewKey]string
}{entries: map[previewKey]string{}}

type previewKey struct {
	path     string
	mtime    time.Time
	width    int
	maxLines int
	dark     bool
}

// RenderMarkdownPreview renders the body of the markdown file at path
// (YAML frontmatter stripped, capped to maxLines when > 0) with glamour
// at the given wrap width. A non-positive maxLines renders the full body
// so the inspect overlay never hides the rest of a long SKILL.md.
// Failures return "" and callers keep their About line.
func RenderMarkdownPreview(path string, width, maxLines int, dark bool) string {
	if width < 20 {
		width = 20
	}
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := previewKey{path: path, mtime: fi.ModTime(), width: width, maxLines: maxLines, dark: dark}
	previewCache.Lock()
	if out, ok := previewCache.entries[key]; ok {
		previewCache.Unlock()
		return out
	}
	previewCache.Unlock()

	out := renderMarkdownPreview(path, width, maxLines, dark)

	previewCache.Lock()
	previewCache.entries[key] = out
	previewCache.Unlock()
	return out
}

func renderMarkdownPreview(path string, width, maxLines int, dark bool) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	body := stripFrontmatter(string(raw))
	lines := strings.Split(body, "\n")
	// Drop leading blank lines left by the frontmatter fence.
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	body = strings.Join(lines, "\n")
	if strings.TrimSpace(body) == "" {
		return ""
	}
	style := "dark"
	if !dark {
		style = "light"
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(style),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return ""
	}
	out, err := r.Render(body)
	if err != nil {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// stripFrontmatter drops a leading YAML frontmatter fence (--- … ---)
// so previews start at the document body, not the metadata.
func stripFrontmatter(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return s
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return s
}
