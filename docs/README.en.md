# dsh-web-cli

[中文](../README.md) · [Manual](go-preview.md#english) · [Existing users](reusing-existing-home.en.md) · [Changes](../CHANGELOG.md) · [Contributing](../CONTRIBUTING.md)

**Go v0.1.0 · 2026-12-30.** Run the official DeepSeek Harness Web UI in your browser without starting the desktop app. This independent project does not provide model access, credits or credentials. It is not a DSH fork.

## Start a new instance

Download the matching unsigned archive and `checksums.txt` from [Releases](https://github.com/shkey/dsh-web-cli/releases), verify the checksum before extracting into a new directory, or build once from the repository root with Go 1.25+. The Go executable needs no checkout, Bash, Python, curl or lsof at runtime. Installing DSH still requires npm and Node.js `^24.22.3 || >=26.13.1`. Keep the original Node installation available.

```bash
go build -trimpath -o ./dsh-web-cli ./cmd/dsh-web-cli
./dsh-web-cli --version
```

Use a fresh terminal, an unused directory and a free port. Stop if preflight fails.

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-go"
export DSH_WEB_PORT=18788
./dsh-web-cli doctor && ./dsh-web-cli install --no-autostart
./dsh-web-cli status --json
./dsh-web-cli url
```

Installation starts a background supervisor and a Node Host on `127.0.0.1`. Open the link privately, then configure your provider in Models. Never share the URL, cookies or DSH logs. Loopback does not prevent outbound network requests. CLI messages are in Chinese.

## CLI and automation

Use `help status` or `status --help` for details. For automation, use `help --json` to discover supported outputs and side effects. `status --json` retains its top-level state fields. Errors include `error.code` and `exit_code`. Never forward credential output to agents. See the [JSON contract](automation.md).

## Daily use and FAQ

```bash
./dsh-web-cli version
./dsh-web-cli logs 20
./dsh-web-cli restart
./dsh-web-cli stop
./dsh-web-cli start
```

- In another terminal select the same manager root. Port (default 7788), data home, profile, version and absolute Node path are saved. Do not override them for an installed instance.
- `web_ready` requires a login URL and an unauthenticated 401 response. `ready: null` means workspace and session health are unknown. Only `web_ready` makes `status` exit zero. Never clear stale state or kill a process by port.
- `stable` pins `0.3.0-rc.5`. New installs may explicitly select `0.4.0-rc.1` or `0.4.0-rc.2`. Never open migrated data with an older runtime. See [maintenance](maintenance.md#english) for offline backups, side-by-side migration, upgrades and restore, private Node import and experimental login services. No in-place rollback, unattended updates or Windows release artifacts.
- `./bin/dsh-web-cli` is the legacy Bash launcher. Do not mix roots or replace a running supervisor. An existing external data home requires explicit offline handoff, never a fresh install. See [existing installations](reusing-existing-home.en.md).
- GoReleaser builds local unsigned snapshots for Darwin and Linux, arm64 and amd64. A build is not a native compatibility test. See [verification scope](design.md).

## References

[Upstream](https://github.com/deepseek-ai/deepseek-harness) · [npm package](https://www.npmjs.com/package/@deepseek-ai/dsh) · [Security](../.github/SECURITY.md) · [MIT license](../LICENSE) · [Attribution](../NOTICE)
