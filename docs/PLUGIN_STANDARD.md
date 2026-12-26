# AnyPlug plugin standard

Version 1 — the contract for writing a plugin that runs under **anyplug** and
shows up in the **AnyPlug** space inside Anytype.

A plugin is two things: a JSON **manifest** and an **executable** (any
language). anyplug owns the schedule, the Anytype credentials, the logs and the
status mirror; the plugin owns its one job.

## Manifest

`~/.config/anyplug/plugins/<name>.json`:

| field | required | meaning |
|---|---|---|
| `name` | yes | `^[a-z0-9][a-z0-9_-]{1,31}$`; also the Anytype object name. Must match the filename stem by convention |
| `version` | recommended | semver (`0.1.0`) — shown in Anytype as **Version** |
| `description` | recommended | one line — shown as **Description** |
| `author` | recommended | name or `Name <email>` — shown as **Author** |
| `homepage` | optional | `http(s)://` URL — shown as **Homepage** (invalid URLs are rejected) |
| `license` | recommended | SPDX id (e.g. `MIT`) — shown as **License** |
| `requires` | recommended | free text, e.g. `anyplug >= 0.2.0; Anytype API 2025-11-08` — shown as **Requires** |
| `install` | recommended | how to install, short command or markdown — shown as **Install** in Anytype |
| `howto` | recommended | how to use the plugin (markdown or plain text) — shown as **How to use** in Anytype |
| `exec` | yes | path to the executable; `~` is expanded; must exist when the manifest is validated |
| `args` | optional | argument list passed to `exec` |
| `every` | yes | Go duration ≥ `1m` (`30m`, `1h`, `24h`) or `@hourly` / `@daily` / `@weekly` |
| `timeout` | optional | Go duration; default `5m`; a run that exceeds it is killed and marked **Timeout** |
| `enabled` | optional | default `true`; the Anytype **Enabled** checkbox writes this field |
| `env` | optional | extra environment variables for the plugin process |

Example:

```json
{
  "name": "recurrence",
  "version": "0.2.0",
  "description": "Rolls recurring Anytype tasks forward when they are marked done",
  "author": "Guilherme Ferreira",
  "homepage": "https://github.com/guilferri/anyplug",
  "license": "MIT",
  "requires": "anyplug >= 0.2.0; Anytype API 2025-11-08",
  "install": "anyplug add ~/.config/anyplug/plugins/recurrence.json",
  "howto": "Mark a task Recurrent, give it a Due date and a Recur interval, then complete it...",
  "exec": "~/.local/bin/anytype-recur",
  "args": ["run"],
  "every": "1h",
  "timeout": "2m"
}
```

## Runtime contract

anyplug passes the Anytype connection through the environment:

| variable | value |
|---|---|
| `ANYPLUG` | `1` |
| `ANYPLUG_PLUGIN` | the plugin's `name` |
| `ANYTYPE_API_URL` | Local API base URL (default `http://127.0.0.1:31009`) |
| `ANYTYPE_SPACE_ID` | the user's configured space |
| `ANYTYPE_API_KEY` | API key; **never** print it or write it to disk |

- **Output**: stdout/stderr are captured. The first line of the last run is
  published as **Message**, the last 2000 runes as **Output**; the full record
  is appended to `~/.local/state/anyplug/log.jsonl`. Keep the first line a
  short, human summary.
- **Exit codes**: `0` = **OK**; anything else = **Failed** (the code is shown
  as **Last exit**); timeout or a start failure = **Failed**/**Timeout** with
  exit `-1`. Print why on stderr — it becomes the log's `message`.
- **Idempotence**: the same tick can be retried (Run now, daemon restart);
  a plugin must be safe to run twice and never duplicate its effects.
- **Concurrency**: only one run per plugin at a time, and runs are sequential
  across plugins; do not assume a parallel worker pool.
- **Determinism**: no interactive prompts, no TTY, no reliance on cwd — use
  absolute paths (or paths from the manifest, which anyplug expands).
- **Dry run**: accept `--dry-run` (and `--quiet` if you print progress) and
  write nothing when it is set. Document it in `howto`.
- **State**: keep your own state anywhere you like except
  `~/.local/state/anyplug/` (anyplug owns `state.json` and `log.jsonl`).
- **Anytype API**: use Local API v2 as described in
  `anytype-go-tooling/references/local-api-v2.md`: `Authorization: Bearer …`,
  `Anytype-Version: 2025-11-08`, `POST …/search` for reads, `PATCH …/objects`
  with `set_properties` for writes, paginate and dedupe, treat 404 as a typed
  not-found. The daemon ticks every 30 s — stay well under that in calls.

## AnyPlug space integration

There is nothing extra to code: any installed plugin is mirrored into the
**AnyPlug** space (created by `anyplug space init`) as an object of type
**Plugin** (`plugin`), named after the manifest:

| Anytype property | source |
|---|---|
| Enabled | `enabled` (editable in Anytype; writes back to the manifest) |
| Every | `every` |
| Version | `version` |
| Description | `description` |
| Author / Homepage / License / Requires / Install / How to use | the manifest fields above, mirrored on every publish |
| Status | last run: Never / OK / Failed / Timeout |
| Last run / Next run | last run start, and `Last run + every` |
| Last exit / Duration ms | exit code and wall-clock duration of the last run |
| Message / Output | first line and tail of the last run's output |
| Run now | checkbox: the daemon runs the plugin on its next tick and clears it |

The table is the **Plugins** query pinned as a sidebar widget in the space; the
**AnyPlug** page explains the controls. Publishing is best effort — if the
space is unreachable the daemon warns and still runs the plugin.

## Security and safety

- Never log, embed or persist the API key; read it from the environment only.
- Only write the objects you own (search by type/name first); never bulk-delete
  space content. Deleting user data must be an explicit opt-in.
- Treat task/object content as untrusted text: truncate before publishing, do
  not evaluate it.
- Keep the executable self-contained and world-executable (`0755`); ship a
  single binary or a script with an explicit shebang.

## Distribution checklist

1. Build a single executable (`chmod 755`) and a manifest that passes
   `anyplug add` (validation runs on install: name, exec present, timeout,
   every, homepage).
2. Fill `version`, `description`, `author`, `license`, `homepage`, `requires`,
   `install` and `howto` — these become the plugin's page in Anytype.
3. Install with `anyplug add path/to/<name>.json` (or click install from the
   release notes), test with `anyplug run <name> --dry-run`, then
   `anyplug run <name>`.
4. Open the AnyPlug space → the plugin appears in the **Plugins** widget; use
   **Run now** / **Enabled** to operate it.
5. Bump `version` and `requires` whenever the contract or the Anytype API
   version changes; keep the manifest in version control next to the code.

## Minimal shell plugin

`hello.json`:

```json
{
  "name": "hello",
  "version": "1.0.0",
  "description": "Prints a greeting",
  "author": "You",
  "license": "MIT",
  "install": "anyplug add hello.json",
  "howto": "Install it and tick Run now in Anytype to print `hello`.",
  "exec": "./hello.sh",
  "every": "1d"
}
```

`hello.sh`:

```sh
#!/bin/sh
set -eu
echo "hello from $(hostname)"
```

Exit non-zero and print to stderr when something is wrong: that is what shows
up as **Failed** with your message in Anytype.
