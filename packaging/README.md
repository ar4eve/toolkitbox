# Packaging and distribution

Release artifacts are produced by `.github/workflows/release.yml` on every
`v*` tag:

- Standalone binaries for macOS, Linux, and Windows on amd64 and arm64
- Linux `.deb` and `.rpm` packages for amd64 and arm64 via
  `scripts/package-linux.sh` and `packaging/nfpm.yaml`
- `checksums.txt` and the checksum-verifying `scripts/install.sh`

## Repositories

- Homebrew tap: `ar4eve/homebrew-toolkitbox`
  (`brew install ar4eve/toolkitbox/toolkitbox`)
- Scoop bucket: `ar4eve/scoop-toolkitbox`
  (`scoop bucket add toolkitbox https://github.com/ar4eve/scoop-toolkitbox`)
- Formula and manifest templates live in `packaging/homebrew/` and
  `packaging/scoop/`.

## Release checklist

1. Update `CHANGELOG.md` and example version references.
2. Push a `vX.Y.Z` tag. Wait for the Release workflow to finish.
3. Update `packaging/homebrew/toolkitbox.rb` URLs and SHA256 values from
   `checksums.txt`, copy it to the tap repository, and push.
4. Update `packaging/scoop/toolkitbox.json` URLs and hashes, copy it to the
   bucket repository, and push.
5. Run `brew audit --strict ar4eve/toolkitbox/toolkitbox` and a smoke install.
6. Verify `scripts/install.sh` against the new latest release.
