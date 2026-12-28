package scanner

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// PersistentFileChange is one file restored by a history entry. Backup == ""
// means the file did not exist before the recorded action and restore removes it.
type PersistentFileChange struct {
	Path     string `json:"path"`
	Backup   string `json:"backup,omitempty"`
	AfterSHA string `json:"after_sha256,omitempty"`
}

// PersistentRename records a reversible skill/agent file rename.
type PersistentRename struct {
	Dir  string `json:"dir"`
	From string `json:"from"`
	To   string `json:"to"`
}

// PersistentHistoryEntry is one durable row in ~/.toolkitbox/history.jsonl.
type PersistentHistoryEntry struct {
	ID            string                 `json:"id"`
	Action        string                 `json:"action"`
	Desc          string                 `json:"desc"`
	Time          time.Time              `json:"time"`
	Files         []PersistentFileChange `json:"files,omitempty"`
	Rename        *PersistentRename      `json:"rename,omitempty"`
	SnapshotDir   string                 `json:"snapshot_dir,omitempty"`
	SnapshotRoots []string               `json:"snapshot_roots,omitempty"`
}

func PersistentHistoryPath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "history.jsonl")
}

func fileSHA256(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func persistentEntryFromOp(op undoOp, now time.Time) PersistentHistoryEntry {
	e := PersistentHistoryEntry{ID: fmt.Sprintf("%d", now.UnixNano()), Action: "apply", Desc: op.desc, Time: now.UTC()}
	addWrite := func(w undoOp) {
		after := ""
		if fileExists(w.path) {
			after = fileSHA256(w.path)
		}
		e.Files = append(e.Files, PersistentFileChange{Path: w.path, Backup: w.backup, AfterSHA: after})
	}
	switch op.kind {
	case opConfigWrite:
		addWrite(op)
	case opSyncBatch:
		for _, sub := range op.batch {
			if sub.kind == opConfigWrite {
				addWrite(sub)
			}
		}
	case opSkillRename:
		e.Rename = &PersistentRename{Dir: op.path, From: op.prevArg, To: op.curArg}
	case opSkillSnapshot:
		e.SnapshotDir = op.snapDir
		e.SnapshotRoots = append([]string(nil), op.snapRoots...)
	}
	return e
}

func (s *Scanner) appendPersistentHistory(op undoOp) {
	if s.home == "" {
		return
	}
	dir := config.ToolkitDir(s.home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	entry := persistentEntryFromOp(op, s.clockNow())
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(PersistentHistoryPath(s.home), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(raw, '\n'))
	_ = f.Close()
}

// LoadHistory reads durable action history oldest first.
func LoadHistory(home string) ([]PersistentHistoryEntry, error) {
	f, err := os.Open(PersistentHistoryPath(home))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []PersistentHistoryEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e PersistentHistoryEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// FindHistoryEntry returns one entry by id.
func FindHistoryEntry(home, id string) (*PersistentHistoryEntry, error) {
	entries, err := LoadHistory(home)
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].ID == id {
			return &entries[i], nil
		}
	}
	return nil, fmt.Errorf("history entry %q not found", id)
}

// RestoreHistoryEntry restores one recorded action. It refuses to overwrite
// files that changed after the recorded action unless force is true; undoing
// the overwrite requires --force but backups are still created on restore.
func (s *Scanner) RestoreHistoryEntry(id string, force bool) (string, error) {
	e, err := FindHistoryEntry(s.home, id)
	if err != nil {
		return "", err
	}
	for _, f := range e.Files {
		if !force && f.AfterSHA != "" && fileSHA256(f.Path) != f.AfterSHA {
			return "", fmt.Errorf("%s changed since history entry %s; use --force to restore anyway", f.Path, id)
		}
		if f.Backup == "" {
			if err := os.Remove(f.Path); err != nil && !os.IsNotExist(err) {
				return "", err
			}
			continue
		}
		if !fileExists(f.Backup) {
			return "", fmt.Errorf("backup for %s is missing (%s)", f.Path, f.Backup)
		}
		if fileExists(f.Path) {
			if _, berr := backupFile(s.home, f.Path); berr != nil {
				return "", berr
			}
		}
		if err := RestoreBackup(f.Path, f.Backup); err != nil {
			return "", err
		}
	}
	if e.Rename != nil {
		from := filepath.Join(e.Rename.Dir, e.Rename.To)
		to := filepath.Join(e.Rename.Dir, e.Rename.From)
		if _, err := os.Stat(from); err != nil {
			return "", fmt.Errorf("cannot restore rename, %s is missing", from)
		}
		if _, err := os.Stat(to); err == nil {
			return "", fmt.Errorf("cannot restore rename, target already exists: %s", to)
		}
		if err := os.Rename(from, to); err != nil {
			return "", err
		}
	}
	if e.SnapshotDir != "" {
		if _, err := os.Stat(e.SnapshotDir); err != nil {
			return "", fmt.Errorf("skill snapshot is missing: %s", e.SnapshotDir)
		}
		if err := s.restoreSkillSnapshot(e.SnapshotDir); err != nil {
			return "", err
		}
	}
	s.appendLog("restore", e.Desc)
	s.bumpRev()
	return e.Desc, nil
}
