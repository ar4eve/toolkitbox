# Contributing to Toolkitbox

Thanks for helping improve Toolkitbox. Bug reports, focused pull requests,
documentation fixes, and new agent adapters are welcome.

## Development setup

Requirements:

- Go 1.26 or newer
- A terminal with TTY support (for running the TUI)
- Optional: `golangci-lint` v2.16.0 for the same lint pass used by CI

```bash
git clone https://github.com/ar4eve/toolkitbox.git
cd toolkitbox
go mod download
go test ./...
go run .
```

Useful commands:

```bash
make build      # build ./toolkitbox
make test       # go test ./...
make lint       # golangci-lint run ./...
make fmt        # gofmt
make build-all  # cross-compile all release targets
```

## Before opening a pull request

1. Keep the change focused. Avoid drive-by refactors in unrelated files.
2. Add or update tests for behavior changes. Scanner, CLI, and app layers all
   have focused test suites under `internal/`.
3. Run the checks that CI runs:

   ```bash
   gofmt -w .
   go test ./...
   go test -race ./...
   go vet ./...
   golangci-lint run ./...
   ```

4. Update `README.md` or `CHANGELOG.md` when behavior, flags, config support,
   or user-facing output changes.
5. If an overlay or rendered layout changes, refresh goldens with:

   ```bash
   UPDATE_GOLDEN=1 go test -run TestOverlayGolden ./internal/app
   ```

## Architecture map

| Path | Responsibility |
|------|----------------|
| `main.go`, `cli_*.go` | CLI flags, audit/doctor/check, registry, skills sync, release version |
| `internal/config/` | supported tool definitions, paths, project config mapping |
| `internal/scanner/` | snapshot scan, parsing, canonical sync, health probes, skill sync, plugins, marketplace |
| `internal/audit/` | read-only findings and safety checks |
| `internal/app/` | Bubble Tea v2 model, commands, overlays, views, geometry tests |
| `internal/ui/styles/` | design tokens and themes |
| `docs/` | product/design notes and GitHub Pages site |

## Adding a tool adapter

1. Add a `ToolDefinition` in `internal/config/types.go` with display name,
   config path, format, skill/agent dirs, binary names, and disable
   convention.
2. Add project-relative config paths in `internal/config/project.go` when
   the tool supports project scope.
3. If the config layout differs from `mcpServers`, update
   `canonicalSpecFor` in `internal/scanner/canonical.go` and any parser
   special case in `internal/scanner/`.
4. Add a scan test and a canonical layout test under `internal/scanner/`.
5. Document the adapter in `README.md` and mention any format limitations.

Prefer using each client's official configuration schema and keep unknown
fields intact on write. Writes must stay backed up, atomic, and undoable.

## Pull request expectations

- Use clear, plain language in the title and description.
- Explain what changed, why, and how it was tested.
- Never include real API keys, tokens, or private config values in commits,
  tests, screenshots, or issue reports. Use placeholders such as
  `${GITHUB_TOKEN}`.
- By contributing, you agree that your contribution is licensed under the
  repository's Apache License 2.0.

## Releasing (maintainers)

Release tags matching `v*` trigger `.github/workflows/release.yml`, which runs
tests, builds cross-platform binaries and Linux packages (with nfpm checksum
verification), creates build provenance attestations, uploads release assets,
and attempts to refresh the Homebrew tap and Scoop bucket.

For automatic tap/bucket updates, configure repository secrets
`PACKAGING_HOMEBREW_DEPLOY_KEY` and `PACKAGING_SCOOP_DEPLOY_KEY` with separate
write-enabled deploy keys scoped to `ar4eve/homebrew-toolkitbox` and
`ar4eve/scoop-toolkitbox` respectively. The release workflow updates both
manifests from the generated checksums. If the secrets are absent, the step
is skipped and the manifests must be refreshed with
`python3 scripts/update_packaging.py <version> checksums.txt` and pushed.

Release notes are extracted from the matching `CHANGELOG.md` section by
`scripts/release_notes.py` and include a Full Changelog compare link plus docs,
updating, verification, and SBOM links. The release workflow installs pinned
Syft, generates and validates `toolkitbox.spdx.json`, checksums it, and includes
it in attestations and release assets. Use `Added`, `Changed`, `Fixed`, `Security`,
`Documentation`, and `Internal` sections; keep CI, release tooling, and test
fixture changes under `Internal`.

Before tagging a release:

1. Update `CHANGELOG.md` with the new version section and date.
2. Generate the site changelog and homepage latest-release card:
   `python3 scripts/generate_changelog_page.py`.
3. Run `python3 scripts/generate_changelog_page.py --check` and
   `python3 scripts/test_release_notes.py`.
4. Tag with a `vX.Y.Z` tag. The workflow sets the release title to
   `Toolkitbox vX.Y.Z`.

A post-release smoke job verifies clean installs through `install.sh`,
Homebrew, and Scoop, and checks both manifests against the release checksums
with `scripts/smoke_packaging.py`.

After a release, verify the published attestation and confirm the release
notes, generated changelog page, packaging manifests, and smoke checks.


## Registry publishing

The release workflow builds npm tarballs and updates WinGet, AUR, and Nix
metadata from `checksums.txt`.

- **npm**: add an `NPM_TOKEN` repository secret to publish six platform packages
  and the `toolkitbox` launcher package with provenance. Run
  `python3 scripts/build_npm_packages.py <version> . <out>` locally to inspect
  the tarballs first. Publish platform packages before the root package.
- **AUR**: create/maintain `toolkitbox-bin` on AUR and add an
  `AUR_SSH_PRIVATE_KEY` repository secret for automatic pushes of `PKGBUILD`
  and `.SRCINFO` from `packaging/aur/`.
- **WinGet**: generate/update manifests with `scripts/update_packaging.py`,
  then submit them from Windows or a Windows runner with
  `wingetcreate submit packaging/winget`. The generated identifier is
  `Ar4eve.Toolkitbox`.
- **Nix**: `flake.nix` is updated by `scripts/update_packaging.py` and is
  directly installable via `nix profile install github:ar4eve/toolkitbox` after
  the release commit.
- **Go**: `go install github.com/ar4eve/toolkitbox@latest` and pkg.go.dev work
  from the tagged module automatically.
