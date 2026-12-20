# Releasing

To release, tag the commit on `main` and push the tag:

```sh
git tag v0.2.0
git push origin v0.2.0
```

The tag runs [`release.yml`](../.github/workflows/release.yml), which runs GoReleaser with
[`.goreleaser.yaml`](../.goreleaser.yaml). It builds `brain` with the version from the tag (what
`brain version` prints) and attaches to a GitHub release:

- a `.tar.gz` for Linux and macOS, on amd64 and arm64, holding the binary, `LICENSE` and
  `README.md`
- an `.rpm` (Fedora) and a `.pkg.tar.zst` (Arch Linux) for Linux amd64 and arm64, which depend on
  `git` and `tmux` and recommend `direnv`
- `checksums.txt`, and a changelog of the `feat:` and `fix:` commits since the previous tag

Nothing is published anywhere else, so a release needs no setup beyond the workflow's own token.

## Checks before a release

Every pull request runs `goreleaser check` and a snapshot build in CI, checks that every archive
and package is there and in `checksums.txt`, and opens the amd64 `.rpm` and Arch package to check
their dependencies and files. `goreleaser release --snapshot --clean` builds the same files into
`dist/` locally and publishes nothing.
