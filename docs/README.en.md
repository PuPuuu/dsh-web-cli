# dsh-web-cli

**Run DeepSeek Harness (DSH) in your browser without starting the desktop app.** This unofficial CLI installs and manages a local copy of the official DSH package. Bring your own account or API key. CLI messages are in Chinese.

[中文](../README.md) · [Download v0.1.0](https://github.com/shkey/dsh-web-cli/releases/tag/v0.1.0) · [Existing users](reusing-existing-home.en.md) · [Agent guide](automation.md) · [Upgrades](#can-i-upgrade-dsh) · [Memory](#idle-memory)

If you already work in a browser, open a tab when you need DSH. Close the tab to leave it running in the background, or stop it from your terminal. Scripts can check its status without driving a desktop window.

## First installation

For one user on macOS or Linux. You need npm and Node.js 24.x starting at 24.22.3, or 26.13.1 or later. Node 25.x is not supported. No Go toolchain or checkout is needed for the release binary.

> **Need your existing sessions or plugins?** [Keep your original installation](reusing-existing-home.en.md). A fresh instance starts with separate data. Do not point it at `~/.dsh` or mix it with the legacy `bin/dsh-web-cli` launcher.

### 1. Download and verify the CLI

From [v0.1.0](https://github.com/shkey/dsh-web-cli/releases/tag/v0.1.0), save `checksums.txt` and **one** archive in a new directory. Use `darwin` for macOS or `linux` for Linux, and `arm64` for Apple Silicon or aarch64, `amd64` for Intel Macs or x86-64 Linux. There is no Windows release.

In that directory, compute the digest. On Linux without `shasum`, use `sha256sum` without `-a 256`.

```bash
shasum -a 256 dsh-web-cli_0.1.0_*.tar.gz
```

Verify the source and match the digest against the **exact filename** in the manifest before extracting. The binaries are unsigned and not notarized. Do not disable OS protections. Alternatively, [build from source](go-preview.md#源码构建) with Go 1.25+.

```bash
mkdir -m 700 "$HOME/dsh-web-cli-0.1.0" &&
  tar -xzf dsh-web-cli_0.1.0_*.tar.gz -C "$HOME/dsh-web-cli-0.1.0"
```

### 2. Install and start DSH

Use a clean terminal without `DSH_WEB_*` overrides. The default `~/.local/share/dsh-web-cli-go` must be unused. This example uses port 18788 instead of the default 7788. Stop if preflight fails.

```bash
cd "$HOME/dsh-web-cli-0.1.0" &&
  export DSH_WEB_PORT=18788 &&
  ./dsh-web-cli doctor &&
  ./dsh-web-cli install --no-autostart
```

npm installs DSH `0.3.0-rc.5` by default. The CLI starts a background supervisor and Node Host immediately, without registering a login service. Keep the original Node path available.

### 3. Sign in privately

After `Web 已就绪`, run this yourself. **Never share the output with an agent, log or issue tracker.**

```bash
./dsh-web-cli url
```

Open the entire link in your local browser. A bare request to the root can return 401. Configure your provider in **Models**. Listening on `127.0.0.1` does not prevent outbound requests.

## Daily use

Return to `~/dsh-web-cli-0.1.0` in a new terminal. The port is saved. Choose one command at a time.

| Task | Command |
| --- | --- |
| Check the Web login endpoint | `./dsh-web-cli status` |
| Get a new login link after restarting | `./dsh-web-cli url` |
| Stop without deleting data | `./dsh-web-cli stop` |
| Start a stopped instance | `./dsh-web-cli start` |
| Diagnose a problem | `./dsh-web-cli doctor` |

## Can I upgrade DSH?

Yes, manually. These commands show installed and running versions, then query npm without changing anything:

```bash
./dsh-web-cli version
DSH_WEB_CHANNEL=latest ./dsh-web-cli check
```

The default `stable` channel is the project pin, not npm's `latest`. CLI v0.1.0 supports DSH `0.3.0-rc.5`, `0.4.0-rc.1` and `0.4.0-rc.2`. An unknown version may be discoverable but not installable. For a compatible isolated instance, [stop, back up and upgrade into a new directory](maintenance.md#english). This does not apply to adopted external data. Replacing the CLI does not upgrade DSH.

## AI agents and scripts

Share this request with an agent that has local terminal access. Sign in yourself.

```text
Follow https://github.com/shkey/dsh-web-cli/blob/main/docs/automation.md for v0.1.0.
Check the platform, Node, npm, paths and port read-only. Explain the source, writes and startup; wait for my approval.
Stop on existing installations or failed checks. Do not migrate, overwrite, register services or fetch login links.
Report versions, port and the 15-second Web readiness result. Tell me how to sign in myself.
```

Use [JSON output](automation.md), not translated messages. `web_ready` verifies the Web login endpoint only. `ready: null` leaves session and workspace health unknown.

## Idle memory

![Idle process-tree RSS: Desktop App 507.3 MiB, CLI with a dedicated Chrome tab 662.4 MiB, CLI without a browser 156.5 MiB](diagrams/02-idle-memory.svg)

On one Apple M1 Mac with DSH `0.3.0-rc.5`, the desktop app used **507.3 MiB**. The CLI with its own Chrome instance used **662.4 MiB**; the background service alone used **156.5 MiB**. These are medians of three idle runs, not unique physical memory. We did not measure the cost of adding a tab to an existing browser. [Method and per-run results](memory.md)

## More documentation

[Manual](go-preview.md#english) · [Maintenance](maintenance.md#english) · [Security](security.md) · [Platform coverage](design.md) · [Changes](../CHANGELOG.md) · [Contributing](../CONTRIBUTING.md)

[Upstream](https://github.com/deepseek-ai/deepseek-harness) · [npm package](https://www.npmjs.com/package/@deepseek-ai/dsh) · [Report a vulnerability](../.github/SECURITY.md) · [MIT license](../LICENSE) · [Attribution](../NOTICE)
