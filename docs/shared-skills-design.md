# Shared canonical skills source

Implemented as `toolkitbox --sync-skills` (alias `toolkitbox skills sync`).

Skills are discovered per client directory, and marketplace installs / removes
/ updates are snapshotted through the skills CLI. The canonical source below
links one writable copy into each client instead of ad hoc copying.

## Proposed layout

- Canonical source: `~/.toolkitbox/skills/<name>/` with a valid `SKILL.md`
  frontmatter block and any supporting files.
- Project source: `<repo>/.toolkitbox/skills/<name>/` for team-shared repo
  skills.
- Discovery: canonical sources are not scanned standalone; sync links them into
  client skill directories, so the normal Skills scan and Audit see the linked
  copies (duplicates resolving to the same source are collapsed by Audit).

## Link strategy

- Sync creates symlinks from each installed client's first supported global
  skills directory to the canonical skill directory. Shared directories such
  as `~/.agents/skills/` are linked once. `--tools a,b` overrides the target
  clients; `--project` uses each client's first project skills dir instead.
- Existing symlinks pointing elsewhere are conflicts; `--force` relinks them.
  Existing real directories are conflicts; `--force` moves them into
  `~/.toolkitbox/skill-backups/<timestamp>/<tool>/` before linking. Stale
  symlinks pointing into the canonical source are removed; symlinks outside
  it are left alone.
- Canonical directories without `SKILL.md` are reported as `invalid` and make
  the command exit non-zero.
- Symlink targets must remain inside the canonical/project source root.

## Safety

- Every mutating pass snapshots skill roots first (`BeginSkillSnapshot` /
  `CommitSkillSnapshot`) under `~/.toolkitbox/skill-snapshots/` (last 20 kept);
  in-process callers such as the TUI scanner record it as one undoable history
  entry. `--dry-run` previews link, relink, backup-link, unlink, conflict, and
  invalid rows without touching disk; `--json` emits the same rows.
- Audit ignores duplicate skill names whose paths resolve to the same
  canonical source through symlinks.
- Validation checks missing `SKILL.md` before sync; frontmatter and duplicate
  content checks stay in `toolkitbox audit`.

## Usage

```bash
mkdir -p ~/.toolkitbox/skills/my-skill
$EDITOR ~/.toolkitbox/skills/my-skill/SKILL.md
toolkitbox --sync-skills --dry-run          # preview installed clients
toolkitbox --sync-skills                    # link + snapshot skill roots
toolkitbox --sync-skills --project --dry-run # repo-scope skills from .toolkitbox/skills
toolkitbox --sync-skills --json             # structured changes/counts
```
