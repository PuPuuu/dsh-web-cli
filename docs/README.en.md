# dsh-web-cli

**Use the official DeepSeek Harness npm CLI from a browser without running the desktop app.** This is a small supervisor for installation, a background localhost Web UI, safe process checks, updates, and optional login autostart. It is not an official DeepSeek repository and does not fork DSH.

## Install (macOS, Linux, WSL2)

Requirements: Bash, Python >=3.9, Node `^24.22.3 || >=26.13.1`, npm, curl and lsof. Clone and run:

```bash
git clone https://github.com/shkey/dsh-web-cli.git
cd dsh-web-cli
./bin/dsh-web-cli install --no-autostart
./bin/dsh-web-cli url
```

Open the token-bearing URL printed by `url`. Log in to a provider or add your own API key in the upstream **Models** page. There is no bundled API key, hosted model service, or shared account. Default listening address: `http://127.0.0.1:7788/`; override the local port with `DSH_WEB_PORT`.

The private manager root defaults to `~/.local/share/dsh-web-cli`, with DSH data under `$DSH_WEB_HOME/dsh-home`. By default it is separate from `~/.dsh`, system/global DSH packages, and other instances. Set `DSH_WEB_HOME` to choose a different isolated manager root.

To opt into an existing DSH home such as `~/.dsh`, stop every other process that writes that home, then set `DSH_WEB_DSH_HOME="$HOME/.dsh"` **and** select its existing profile with `DSH_WEB_PROFILE` (the default `web` is not auto-detected, and `desktop` is unsupported). The runtime, logs and rollback copies remain in the manager root. `DSH_WEB_DSH_HOME` is the opt-in variable; setting plain `DSH_HOME` is ignored by design because the wrapper owns it. A generated instance launcher remembers the data home, profile, port and explicit version; `install --autostart` stores the same defaults in the launchd/systemd unit. See [Reusing an existing DSH home](reusing-existing-home.en.md) for the full procedure, migration, rollback and troubleshooting.

## Usage

Add `~/.local/share/dsh-web-cli/bin` to PATH if you want the short command, or invoke the repository's `./bin/dsh-web-cli`.

```bash
dsh-web-cli start | stop | restart
dsh-web-cli status [--json] | url | logs [LINES]
dsh-web-cli version | check | profile | doctor
dsh-web-cli upgrade [--dry-run] | auto-upgrade [--dry-run]
dsh-web-cli remove
```

The interactive `start`, `stop`, `status`, `version`, `check`, `url`, `logs`, and `doctor` output is now Chinese, with next-step hints and per-command help (`dsh-web-cli help url`, `help start`, etc.). JSON output remains stable for automation: `dsh-web-cli status --json` retains the existing fields. Use `dsh-web-cli url --raw` to get only the login URL (e.g. `URL="$(dsh-web-cli url --raw)"`); plain `url` adds login and token-rotation guidance. Scripts that previously parsed human output should switch to `--raw` or `--json`.

The token changes on each launch. Treat both the URL and logs as credentials; never paste either into a public issue. A browser cookie may survive restarts, but that is upstream authentication behavior and not a guarantee in another browser or after clearing cookies.

**Install starts the new service by default but does not register autostart.** `install --no-autostart` installs into the private manager root and starts that instance; stop it before changing installation targets. `install --autostart` registers the per-user launchd/systemd unit instead (and starts it through that unit); `install --autostart --auto-update` adds the daily roll-forward check for an enabled stable installation. `remove` unregisters only this project's services; it keeps sessions and credentials. The default channel `stable` pins a verified official release (`0.3.0-rc.5`), not npm's moving `latest` tag (currently an older release). Use `DSH_WEB_VERSION` to inspect/install a newer compatible version; inspect the target with `--dry-run`. Automatic checks never silently chase an unreviewed tag.

See [design](design.md) and [security](security.md) for the process guard, installation boundaries, rollback behavior, API-key handling, unsupported platforms, and desktop-only features that a browser cannot provide. Full Chinese instructions are in the [Chinese README](../README.md).

## Development and credit

```bash
bash tests/test.sh
```

CI uses isolated temporary paths and does not start or alter real services. Wrapper code is MIT-licensed, copyright shkey. DSH belongs to its upstream authors; [NOTICE](../NOTICE) records attribution. Third-party plugins, provider accounts and keys are separate.
