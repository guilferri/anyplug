# anyplug

A plugin manager for the **Anytype Local API**.

Anytype ships no in-app plugin system: the Local API (`http://127.0.0.1:31009`)
is its extension surface — the 0.46.6 release notes call it "an ecosystem of
plugins, automations and third-party integrations". There is no manager in
the community (the one attempt, `inferst/anytypify`, patches the desktop app
instead: "there is no plugin system. It is an attempt to implement plugin
system by patching the original application").

`anyplug` is that missing piece. It owns the Anytype credentials, keeps a
directory of plugin manifests, runs each plugin's executable on a schedule
and records every run. Every automation you adopt goes through it.

```
~/.config/anyplug/config.json            # Anytype endpoint + credential
~/.config/anyplug/plugins/<name>.json    # one manifest per plugin
~/.local/state/anyplug/state.json        # last run per plugin
~/.local/state/anyplug/log.jsonl         # every run, append-only
```

## Build

```sh
go build -o ~/.local/bin/anyplug       .
go build -o ~/.local/bin/anytype-recur ./cmd/anytype-recur
```

Go 1.27.4+. The only dependency is `spf13/cobra` (same as anytype-cli).

## Development

`make tools` installs the dev toolchain into `~/.local/bin`:

| tool | version | used for |
|---|---|---|
| golangci-lint | v2.16.0 | `make lint` (v2.12.2 cannot type-check a `go 1.27` module) |
| go-test-coverage | v2.23.1 | `make cover-check` — enforces `.testcoverage.yml` (file 80%, package 85%, total 90%) |
| govulncheck | latest | known-vulnerability scan |

```sh
make test         # go test ./...
make cover        # coverage profile + total statement coverage
make cover-html   # coverage.html with annotated source
make cover-check  # tests + thresholds; same gate CI runs
make lint         # golangci-lint run ./...
make check        # vet + lint + coverage gate (what CI runs)
```

Changes land through pull requests; see [`CONTRIBUTING.md`](CONTRIBUTING.md).

Go's profile is statement based (lines) plus per-function percentages via
`go tool cover -func`; Go has no native branch-coverage mode, so control-flow
arms are covered with table tests instead. The `os.Exit` entrypoints
(`main.go`) are excluded in `.testcoverage.yml`; the logic behind them is
covered through `cmd/root.go` and `cmd/anytype-recur/main.go`'s `run()`.

## Setup

`~/.config/anyplug/config.json`:

```json
{
  "api_url": "http://127.0.0.1:31009",
  "space_id": "<your space id>",
  "key_file": "~/.config/anyplug/anytype.key"
}
```

`anytype.key` holds the bearer key (create one in the desktop app: Settings →
API keys), mode `0600`. `api_key` is accepted too, but a key file is preferred.

Environment overrides: `ANYTYPE_API_URL`, `ANYTYPE_SPACE_ID`,
`ANYPLUG_PLUGINS_DIR`, `ANYPLUG_STATE_DIR`.

## CLI

```
anyplug list                      plugins, schedule, last run, exit code, next run (alias: status)
anyplug run <name> | --all        run now (prints the plugin's output)
anyplug daemon [--tick 30s] [--once]
anyplug add <manifest.json>       validate + install a manifest
anyplug rm <name>                 remove a manifest
anyplug space init [--space <id>] [--name AnyPlug]
anyplug <plugin> [args...]        run a plugin's own CLI (aliases work too)
anyplug --version
```

`anyplug daemon` is the scheduler: every tick it checks which enabled plugins
are due (`last_run + every <= now`) and runs them one after another.
`--once` checks once and exits, for a systemd timer if you prefer that.

Every installed plugin is also a subcommand of anyplug: `anyplug <name|alias>`
runs the plugin's executable with your arguments and streams its output. The
recurrence plugin ships an idempotent setup command:

```
anyplug recur init
```

## AnyPlug space in Anytype

`anyplug space init` creates (or completes) a dedicated Anytype space —
**AnyPlug** — that mirrors plugin state and hosts two controls, all native
Anytype objects:

- type **Plugin** (`plugin`) with one object per manifest: `Enabled`, `Every`,
  `Status` (Never / OK / Failed / Timeout), `Last run`, `Next run`, `Last exit`,
  `Duration ms`, `Message`, `Output`, `Run now`, `Version`, `Description`,
  `Author`, `Homepage`, `License`, `Requires`, `Install`, `How to use`;
- a saved query **Plugins** sorted by name, pinned first in the space sidebar
  as a `view` widget, so the live table is one click away inside Anytype;
- a landing page **AnyPlug** describing the space.

The ids live in `config.json` under `publish` (`space_id`, `type_key`,
`query_id`, `view_id`, `widget_id`, `page_id`). When configured:

- every run the daemon/`run` performs is mirrored into the plugin's object
  (status, dates, exit code, duration, first-line message, output tail);
- ticking **Run now** in Anytype runs the plugin on the daemon's next tick and
  clears the checkbox;
- toggling **Enabled** in Anytype writes `"enabled"` into the plugin's manifest
  file (the other fields are kept) and starts/stops scheduling.

Publishing is best effort: if the space is unreachable the daemon warns and
keeps running plugins locally.

To write a plugin (manifest fields, environment, exit codes, installation and
how-to conventions), see **[docs/PLUGIN_STANDARD.md](docs/PLUGIN_STANDARD.md)**.
A manifest can carry `author`, `homepage`, `license`, `requires`, `install` and
`howto`; anyplug mirrors them onto the plugin's Anytype object so each plugin
documents itself inside the AnyPlug space.

## Plugin manifest

```json
{
  "name": "recurrence",
  "version": "0.1.0",
  "description": "Rolls recurring Anytype tasks forward when they are marked done",
  "exec": "~/.local/bin/anytype-recur",
  "args": ["run"],
  "every": "1h",
  "timeout": "2m",
  "enabled": true,
  "env": {"FOO": "bar"}
}
```

| field | meaning |
|---|---|
| `name` | `[a-z0-9][a-z0-9_-]{1,31}`; unique; manifest file is `<name>.json` |
| `exec` | executable path; leading `~/` expanded |
| `args` | arguments passed to `exec` |
| `every` | Go duration (`30m`, `1h`, `24h`) or `@hourly` / `@daily` / `@weekly` |
| `timeout` | per-run limit (default `5m`) |
| `enabled` | default `true` |
| `env` | extra environment variables for the plugin |

## What a plugin is

Any executable. On each run it receives:

| variable | value |
|---|---|
| `ANYTYPE_API_URL` | from config |
| `ANYTYPE_SPACE_ID` | from config |
| `ANYTYPE_API_KEY` | from config (key file contents) |
| `ANYPLUG` | `1` |
| `ANYPLUG_PLUGIN` | plugin name |
| plus `env` from the manifest | |

Exit `0` = success, anything else = failure (recorded with its output).
stdout/stderr are captured into `log.jsonl` and the state's last message.

**Security.** The API key is handed to every plugin you install — the same
trust model Anytype states for its API keys. Only install plugins you trust.

## First plugin: `recurrence`

Anytype has no native recurring tasks (roadmap issue
[anyproto/roadmap#123](https://github.com/anyproto/roadmap/issues/123), feature
request [anytype-heart#1238](https://github.com/anyproto/anytype-heart/issues/1238)).
`anytype-recur` implements the rollover over the conventions already on your
tasks:

| property | role |
|---|---|
| `recurrent` (checkbox) | the task recurs |
| `recur_interval` (multi_select) | option name: `Day(s)` · `Week(s)` · `Month(s)` · `Year(s)` · `Hour(s)` · `Minute(s)` |
| `due_date` (date) | the current occurrence |
| `next_due_date` (date) | the one after it |
| `status` / `done` | completed when `status == Done` or `done` is ticked |

**Rule.** A *completed* recurring task rolls forward: its due date moves at
least one interval past the old due date, and further until that date is
strictly after today; `next_due_date` becomes one more interval; `status` →
`To Do`, `done` → false. An *undone* task is never moved — it just stays
overdue. The date's time of day is preserved (your dates sit at 00:00 local,
stored as 03:00Z).

```sh
anytype-recur --dry-run     # show the plan, write nothing
anytype-recur               # apply
```

Exit codes: `0` success, `1` API failure. It reads `ANYTYPE_*` from the
environment (as `anyplug` passes them), and falls back to
`~/.config/anyplug/config.json` when run by hand.

Unit tests in `internal/recur` pin the rule (overdue weekly chore, done today,
done early, not done, bad interval).

## Run it automatically

```sh
mkdir -p ~/.config/systemd/user
cp contrib/anyplug.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now anyplug.service
journalctl --user -u anyplug -f
```

The daemon needs the Anytype desktop app running (it serves the Local API).
A failed run is recorded and retried on the next interval.

## Layout

```
main.go               anyplug entry point (calls cmd.Execute)
cmd/root.go           cobra root command; persistent flags --config, --plugins-dir, --state-dir
cmd/list/ cmd/run/ cmd/daemon/ cmd/add/ cmd/rm/   one package per command (NewXxxCmd)
cmd/space/            `space init`: creates/completes the AnyPlug space
cmd/anytype-recur/    first plugin: recurrence rollover
internal/manager/     shared settings, plugin env, runner glue, run log
internal/publish/     Anytype mirror + enabled/run_now controls
internal/anclient/    Local API client (v2 search + set_properties, typed APIError)
internal/config/      config + credential loading
internal/manifest/    manifest parsing/validation
internal/schedule/    "is it due?"
internal/runner/      subprocess runner with timeout
internal/state/       last-run state
internal/text/        rune-safe truncation helpers
internal/recur/       pure recurrence rules (no I/O — liftable into anytype-heart)
docs/PLUGIN_STANDARD.md   how to write a plugin for anyplug / the AnyPlug space
contrib/              systemd unit
examples/             a manifest
```

## Ideas

- HTTP plugins (manager calls a URL) next to subprocess plugins
- per-plugin read-only vs read-write keys (scopes)
- audit trail: mirror run records into an Anytype "Agent Log" object
- optional `--align` for overdue tasks that were never completed
