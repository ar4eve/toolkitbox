package scanner

import (
	"fmt"
	"strings"
)

// UnifiedDiff returns a readable line diff between two skill documents with
// three lines of context. It is intentionally dependency-free and bounded so
// huge files cannot exhaust memory.
func UnifiedDiff(oldText, newText, oldName, newName string) string {
	a := splitDiffLines(oldText)
	b := splitDiffLines(newText)
	if equalLines(a, b) {
		return ""
	}
	var ops []diffOp
	if len(a) > 700 || len(b) > 700 {
		for _, line := range a {
			ops = append(ops, diffOp{kind: '-', text: line})
		}
		for _, line := range b {
			ops = append(ops, diffOp{kind: '+', text: line})
		}
	} else {
		ops = diffOps(a, b)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldName, newName)
	for _, h := range diffHunks(ops, 3) {
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", h.oldStart, h.oldCount, h.newStart, h.newCount)
		for _, op := range h.ops {
			switch op.kind {
			case ' ':
				out.WriteString(" " + op.text + "\n")
			case '-':
				out.WriteString("-" + op.text + "\n")
			case '+':
				out.WriteString("+" + op.text + "\n")
			}
		}
	}
	return out.String()
}

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
}

func splitDiffLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func diffOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{kind: '-', text: a[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: '-', text: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: '+', text: b[j]})
	}
	return ops
}

type diffHunk struct {
	oldStart, oldCount int
	newStart, newCount int
	ops                []diffOp
}

func diffHunks(ops []diffOp, contextLines int) []diffHunk {
	if len(ops) == 0 {
		return nil
	}
	oldPos, newPos := 0, 0
	positions := make([]struct{ oldPos, newPos int }, len(ops)+1)
	for i, op := range ops {
		positions[i] = struct{ oldPos, newPos int }{oldPos, newPos}
		if op.kind != '+' {
			oldPos++
		}
		if op.kind != '-' {
			newPos++
		}
	}
	positions[len(ops)] = struct{ oldPos, newPos int }{oldPos, newPos}

	changed := make([]bool, len(ops))
	for i, op := range ops {
		if op.kind != ' ' {
			changed[i] = true
		}
	}
	// include context
	grouped := make([]bool, len(ops))
	for i := range ops {
		if !changed[i] {
			continue
		}
		lo := i - contextLines
		if lo < 0 {
			lo = 0
		}
		hi := i + contextLines
		if hi >= len(ops) {
			hi = len(ops) - 1
		}
		for k := lo; k <= hi; k++ {
			grouped[k] = true
		}
	}
	var hunks []diffHunk
	for i := 0; i < len(ops); {
		if !grouped[i] {
			i++
			continue
		}
		start := i
		var chunk []diffOp
		for i < len(ops) && grouped[i] {
			chunk = append(chunk, ops[i])
			i++
		}
		oldCount, newCount := 0, 0
		for _, op := range chunk {
			if op.kind != '+' {
				oldCount++
			}
			if op.kind != '-' {
				newCount++
			}
		}
		hunks = append(hunks, diffHunk{
			oldStart: positions[start].oldPos + 1, oldCount: oldCount,
			newStart: positions[start].newPos + 1, newCount: newCount, ops: chunk,
		})
	}
	return hunks
}
