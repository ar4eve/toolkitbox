package scanner

import (
	"path/filepath"
	"sync"
)

// Backup retention normally keeps the newest N backups per config. The undo
// and redo stacks can be deeper than N in one session, so backups referenced
// by those stacks are held until the stacks move on. This keeps every
// in-session undo/redo exact without changing the on-disk retention setting.
var (
	backupHoldMu sync.Mutex
	backupHolds  = map[string]int{}
)

func cleanBackupPath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func isBackupHeld(path string) bool {
	clean := cleanBackupPath(path)
	backupHoldMu.Lock()
	defer backupHoldMu.Unlock()
	return backupHolds[clean] > 0
}

func (s *Scanner) backupPaths() map[string]bool {
	out := map[string]bool{}
	var add func(undoOp)
	add = func(op undoOp) {
		if p := cleanBackupPath(op.backup); p != "" {
			out[p] = true
		}
		if p := cleanBackupPath(op.redoBackup); p != "" {
			out[p] = true
		}
		for _, sub := range op.batch {
			add(sub)
		}
	}
	for _, op := range s.history {
		add(op)
	}
	for _, op := range s.redo {
		add(op)
	}
	return out
}

func (s *Scanner) refreshBackupHolds() {
	next := s.backupPaths()
	backupHoldMu.Lock()
	defer backupHoldMu.Unlock()
	for p := range s.heldBackups {
		if next[p] {
			continue
		}
		if backupHolds[p] > 0 {
			backupHolds[p]--
			if backupHolds[p] == 0 {
				delete(backupHolds, p)
			}
		}
	}
	for p := range next {
		if !s.heldBackups[p] {
			backupHolds[p]++
		}
	}
	s.heldBackups = next
}
