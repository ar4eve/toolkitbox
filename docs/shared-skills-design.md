# Shared canonical skills source (design)

Skills are currently discovered per client directory, and marketplace
installs / removes / updates are snapshotted through the skills CLI. A future
shared canonical skills source should avoid ad hoc copying.

## Proposed layout

- Canonical source: `~/.toolkitbox/skills/<name>/` with a valid `SKILL.md`
  frontmatter block and any supporting files.
- Project source: `<repo>/.toolkitbox/skills/<name>/` for team-shared repo
  skills.
- Discovery: `toolkitbox` scans canonical sources first, then client dirs.

## Link strategy

- Sync creates symlinks from each installed client's first supported global
  skills directory to the canonical skill directory. Shared directories such
  as `~/.agents/skills/` are linked once.
- Existing real directories with the same skill name are treated as conflicts:
  report them and never overwrite without an explicit `--force`.
- Project scope uses the same rule under each client's project skills dir,
  respecting the repo boundary.
- Symlink targets must remain inside the canonical/project source root.

## Safety

- Reuse the skill snapshot mechanism (`BeginSkillSnapshot` /
  `CommitSkillSnapshot`) so a link pass is one undoable operation, with dry-run
  preview and conflict list.
- Removing a canonical skill prompts when linked copies exist and reports which
  clients depend on it.
- Validation checks frontmatter, missing `SKILL.md`, duplicate names, and
  broken symlinks before sync.

This remains a design only; no `--sync-skills` command is shipped yet because
client skill-directory conventions still vary and a wrong link can shadow a
hand-written skill.
