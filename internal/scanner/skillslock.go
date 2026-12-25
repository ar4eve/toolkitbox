package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

const SkillLockVersion = 1

type SkillLockEntry struct {
	Scope    string    `json:"scope"`
	Name     string    `json:"name"`
	Hash     string    `json:"hash"`
	SyncedAt time.Time `json:"synced_at"`
}

type SkillLockFile struct {
	Version int                       `json:"version"`
	Skills  map[string]SkillLockEntry `json:"skills"`
}

// SkillOutdated describes a canonical skill whose content differs from the
// hash recorded by the last successful sync.
type SkillOutdated struct {
	Scope string `json:"scope"`
	Name  string `json:"name"`
	State string `json:"state"` // changed | new | missing
	Old   string `json:"old_hash,omitempty"`
	New   string `json:"new_hash,omitempty"`
}

func skillLockPath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "skills-lock.json")
}

// HashSkillDir hashes every regular file under a skill directory (relative
// path + content), yielding a deterministic provenance fingerprint.
func HashSkillDir(dir string) string {
	h := sha256.New()
	var files []string
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(files)
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		_, _ = h.Write([]byte(rel))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(raw)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func LoadSkillLock(home string) (*SkillLockFile, error) {
	raw, err := os.ReadFile(skillLockPath(home))
	if err != nil {
		if os.IsNotExist(err) {
			return &SkillLockFile{Version: SkillLockVersion, Skills: map[string]SkillLockEntry{}}, nil
		}
		return nil, err
	}
	var lf SkillLockFile
	if err := json.Unmarshal(raw, &lf); err != nil {
		return nil, err
	}
	if lf.Skills == nil {
		lf.Skills = map[string]SkillLockEntry{}
	}
	if lf.Version == 0 {
		lf.Version = SkillLockVersion
	}
	return &lf, nil
}

func SaveSkillLock(home string, lf *SkillLockFile) error {
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(lf, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, ".skills-lock-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	_ = os.Chmod(name, 0o600)
	return os.Rename(name, skillLockPath(home))
}

func (s *Scanner) updateSkillLock(project bool, synced map[string]string, full bool) error {
	lf, err := LoadSkillLock(s.home)
	if err != nil {
		lf = &SkillLockFile{Version: SkillLockVersion, Skills: map[string]SkillLockEntry{}}
	}
	scope := "global"
	if project {
		scope = "project"
	}
	if full {
		for k, e := range lf.Skills {
			if e.Scope == scope {
				delete(lf.Skills, k)
			}
		}
	}
	now := time.Now().UTC()
	for name, dir := range synced {
		lf.Skills[scope+"\x00"+name] = SkillLockEntry{Scope: scope, Name: name, Hash: HashSkillDir(dir), SyncedAt: now}
	}
	return SaveSkillLock(s.home, lf)
}

// SkillsOutdated compares canonical skill directories with the hashes
// recorded by the last sync. It never mutates files.
func (s *Scanner) SkillsOutdated() ([]SkillOutdated, error) {
	lf, err := LoadSkillLock(s.home)
	if err != nil {
		return nil, err
	}
	var out []SkillOutdated
	scopes := []struct {
		project bool
		name    string
	}{{false, "global"}}
	if s.projectRoot != "" {
		scopes = append(scopes, struct {
			project bool
			name    string
		}{true, "project"})
	}
	seen := map[string]bool{}
	for _, sc := range scopes {
		root := s.CanonicalSkillsDir(sc.project)
		valid, _ := canonicalSkillEntries(root)
		for name, dir := range valid {
			key := sc.name + "\x00" + name
			seen[key] = true
			cur := HashSkillDir(dir)
			entry, ok := lf.Skills[key]
			if !ok {
				if anyScopeEntry(lf, sc.name, name) {
					continue
				}
				out = append(out, SkillOutdated{Scope: sc.name, Name: name, State: "new", New: cur})
			} else if entry.Hash != cur {
				out = append(out, SkillOutdated{Scope: sc.name, Name: name, State: "changed", Old: entry.Hash, New: cur})
			}
		}
		for key, e := range lf.Skills {
			if e.Scope != sc.name || seen[key] {
				continue
			}
			// Skill lock entries from other scopes don't apply here.
			if _, err := os.Stat(filepath.Join(root, e.Name)); os.IsNotExist(err) {
				out = append(out, SkillOutdated{Scope: e.Scope, Name: e.Name, State: "missing", Old: e.Hash})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func anyScopeEntry(lf *SkillLockFile, scope, name string) bool {
	for _, e := range lf.Skills {
		if e.Scope == scope && strings.EqualFold(e.Name, name) {
			return true
		}
	}
	return false
}
