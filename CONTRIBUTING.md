# Contributing to anyplug

Thanks for helping improve anyplug. Bugs, docs, new plugins and core changes
are all welcome.

## Workflow: changes land through pull requests

`main` is protected: every change goes through a topic branch and a pull
request. CI (lint, tests and the coverage gate) must pass before a PR is
merged.

```sh
git switch main && git pull
git switch -c fix/short-description
# ... make the change ...
make check                      # same gates as CI
git commit -am "fix: short description"
git push -u origin fix/short-description
gh pr create --fill             # or open the PR on GitHub
```

- Branch names: `feat/…`, `fix/…`, `docs/…`, `test/…`, `chore/…`.
- Keep PRs small and focused; one concern per PR.
- Link the issue or discussion the change answers in the PR description.
- Do not commit generated binaries, `cover.out` or `coverage.html`.

## Local checks

```sh
make tools      # once: installs golangci-lint and go-test-coverage into ~/.local/bin
make check      # go vet + golangci-lint + tests with coverage thresholds
make test       # tests only
```

The coverage gate lives in `.testcoverage.yml` (file ≥ 80%, package ≥ 85%,
total ≥ 90%; `main.go` excluded). New behavior needs tests that keep those
thresholds green; prefer table tests and `httptest` servers for API code.

## Code guidelines

- Go 1.27+, formatted with `gofmt -s`; follow `go vet` and `golangci-lint`
  (`misspell` + `gofmt` are enabled).
- Wrap errors with `%w`; check them with `errors.Is`; do not discard errors
  with `_` except where a test cleanup needs it.
- Doc comments on every exported name; package comments sit on the package
  clause.
- Public API calls go through `internal/anclient` (v2 `search` for reads,
  `PATCH` + `set_properties` for writes); credentials stay in
  `config.yaml`/key file and reach plugins only through the environment.
- Keep the CLI layout aligned with `anyproto/anytype-cli`: one package per
  command under `cmd/`, Cobra, `NewXxxCmd()` constructors.

## Changing the plugin contract or the AnyPlug space

Manifest fields, runtime environment, exit codes, the AnyPlug type schema and
plugin CLI conventions are documented in
[`docs/PLUGIN_STANDARD.md`](docs/PLUGIN_STANDARD.md). Update it in the same PR
whenever you touch `internal/manifest`, `internal/manager`'s plugin
environment, `internal/publish`, or the schema created by
`anyplug space init`. Schema changes must stay idempotent so existing spaces
upgrade on the next `anyplug space init`.

## Adding or changing a plugin

- Plugins live in `cmd/<name>/` (for the bundled ones) or in their own repo
  with a manifest; follow `docs/PLUGIN_STANDARD.md`.
- Ship an idempotent `init` subcommand: anyplug exposes each plugin as
  `anyplug <name|alias> [args...]` (`aliases` in the manifest).
- Bump the plugin's `version` and `requires` in its manifest and update its
  `install` / `howto` fields — they are published into Anytype.

## Versioning and releases

Versions are automated: do not bump version numbers by hand.

- Use Conventional Commits for PR titles (`feat: …`, `fix: …`, `docs: …`,
  `chore: …`, plus an optional `(scope)`). CI checks the PR title. The release
  bump is derived from commits merged since the last `v*` tag:
  - `feat:` → minor
  - `fix:`, `perf:` → patch
  - `type!:` or a `BREAKING CHANGE:` footer → major (minor while the major
    version is 0)
  - `docs:`, `chore:`, `ci:`, `test:`, `refactor:`, `style:`, `build:`,
    `revert:` → no release on their own
- On every push to `main`, `.github/workflows/release.yml` reads the commits
  since the last tag via `scripts/next-version.sh`, creates the next annotated
  tag, cross-builds `anyplug` and `anytype-recur` for linux/darwin/windows
  (amd64/arm64), writes `checksums.txt` and publishes a GitHub Release with
  generated notes.
- Pushing a `v*` tag by hand runs the same release job (seeding or forcing a
  release); otherwise leave tags to the workflow. `make build` stamps the
  version from `git describe` with the leading `v` stripped.
- Plugin manifests (`version`, `requires`) are versioned separately from
  anyplug releases and are bumped in the PR that changes the plugin.

## Security and privacy

- Never log, embed or commit API keys, tokens, wallet keys or user data.
- Report sensitive issues privately to the maintainer rather than opening a
  public issue.

## License

By contributing you agree your contribution is licensed under the MIT license
(see [`LICENSE`](LICENSE)).
