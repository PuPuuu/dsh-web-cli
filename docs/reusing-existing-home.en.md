# Reuse an existing DSH home (for example `~/.dsh`)

By default the wrapper is isolated: its manager root is `~/.local/share/dsh-web-cli` and DSH data lives under `$DSH_WEB_HOME/dsh-home`. The default does **not** read or write `~/.dsh`. If you already have a DSH home, you can opt into it **without pointing the manager root at `~/.dsh`**. The manager's private runtime, logs, state and rollback copies remain under `DSH_WEB_HOME`.

## Three concepts

| Variable / directory | Purpose | Example reusing `~/.dsh` |
|---|---|---|
| `DSH_WEB_HOME` | Manager root: private official runtime, `logs/`, `run/`, generated command; must stay separate from DSH data | `~/.local/share/dsh-web-cli` |
| `DSH_WEB_DSH_HOME` | DSH data home: sessions, storages, profiles, memory, credentials | `~/.dsh` |
| `DSH_WEB_PROFILE` | Profile to use under `<data-home>/profiles/`; defaults to `web` and is **not** auto-detected from an existing `dsh-cli`/`desktop` | your existing profile (never `desktop`) |

`DSH_HOME` is exported internally for the official CLI. Exporting plain `DSH_HOME` in your shell does **not** change this wrapper's data home; use `DSH_WEB_DSH_HOME`.

## Before switching

1. Stop the old `dsh-cli`, desktop client, or any other `dsh-web-cli` instance that writes the same home. Never run two writers against one `~/.dsh`.
2. Back up important data (sessions/storages/credentials and plugin data) while stopped. Inspect `<home>/profiles/` for the right non-`desktop` profile; a normal selected profile has `profiles/<name>/package.json`. `dsh-web-cli doctor` shows the selected home, profile and whether its manifest exists.
3. Do not delete the old home or bulk-edit historical chat logs, memory indexes or third-party plugin data just because they contain old path strings. If an active plugin setting stores an absolute path, update only that setting to a resource that exists under the new home, then restart. First make sure no other writer is recreating the old directory.

## Fresh installation against an existing home

```bash
export DSH_WEB_DSH_HOME="$HOME/.dsh"
export DSH_WEB_PROFILE="dsh-cli"      # your existing profile name
export DSH_WEB_PORT=7788
export DSH_WEB_VERSION=0.4.0-rc.1     # optional explicit version
./bin/dsh-web-cli install --no-autostart
```

`install` starts this new instance but does not register autostart. For a persistent user unit:

```bash
./bin/dsh-web-cli stop                 # stop the instance started by install
DSH_WEB_DSH_HOME="$HOME/.dsh" DSH_WEB_PROFILE="dsh-cli" DSH_WEB_PORT=7788 DSH_WEB_VERSION=0.4.0-rc.1 \
  ./bin/dsh-web-cli install --autostart
```

`install --autostart --auto-update` additionally registers a daily update check. Generated commands remember the manager root plus the install-time data home, profile, port and explicit version; `--autostart` stores the same defaults in launchd/systemd units. Override them per command with the same environment variables. Re-run `install` with the desired variables after `stop` to change defaults or refresh units. `remove` unregisters only owned units and keeps data.

## Moving an isolated active copy back to `~/.dsh`

1. Stop all writers. Back up both `~/.dsh` and the active `$DSH_WEB_HOME/dsh-home`, plus the generated launcher and any unit files.
2. Choose one active home. To preserve the recent isolated copy, move the whole active `$DSH_WEB_HOME/dsh-home` to `~/.dsh` (keeping the old `~/.dsh` separately backed up); do not overwrite newer sessions with the older copy.
3. Repoint only active plugin/integration absolute-path settings (memory user dir, semantic model dir, workbench, IM workspaces, etc.) to the new location and verify the targets exist; do not rewrite history logs or indexes in bulk.
4. Set `DSH_WEB_DSH_HOME`, `DSH_WEB_PROFILE` and `DSH_WEB_PORT` (and optionally regenerate/reinstall the launcher/unit). Run `dsh-web-cli doctor`.
5. Start and verify `status --json` is running, unauthenticated `http://127.0.0.1:7788/` returns `401`, login works with the new token, and new sessions/memory writes land under the new home rather than the old isolated path.
6. Keep backups until stable. Rollback: stop the new service, restore old launcher/unit and data locations, then start once. Never run both writers at once.

Plugin compatibility (`engines.dsh`, skipped incompatible plugins) is separate from where data is stored; moving a home does not make incompatible plugins compatible.

## Common issues

- **Selected profile manifest missing / `doctor` lists available profiles**: set `DSH_WEB_PROFILE` to the actual existing non-`desktop` profile; setting only `DSH_WEB_DSH_HOME` leaves the default `web`.
- **Setting `DSH_HOME` has no effect**: the wrapper owns it; set `DSH_WEB_DSH_HOME`.
- **Manager root rejected**: `DSH_WEB_HOME` may not be `~/.dsh` or overlap the DSH data root/runtime; keep manager root separate and point only `DSH_WEB_DSH_HOME` at `~/.dsh`.
- **Old directory keeps being recreated**: another DSH writer is still running, or a plugin caches/hardcodes that path. Stop other writers, restart the correct instance and fix active plugin settings only; do not delete the data home.
- **Login link/token changed**: each restart generates a new token; run `dsh-web-cli url` and never paste it into an issue.

See the [Chinese guide](reusing-existing-home.md) for the complete walkthrough, [security](security.md) for data boundaries, and the [Chinese README](../README.md) for commands.
