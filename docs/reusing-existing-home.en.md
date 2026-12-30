# Existing DSH homes: keep your original installation

2026-12-30 · Legacy Bash, desktop, other CLI and early Go builds · [中文](reusing-existing-home.md)

**No in-place adoption.** A recognized, stopped legacy Bash installation with the default web profile can be copied into a new root without changing its version. For an existing external home, explicit same-version `migrate --reuse-home` with a verified offline copy can preserve a custom non-desktop profile. See [maintenance](maintenance.md#english). Keep your original launcher, version, data home, profile, checkout and service settings. Do not reinstall over them, point the new manager at `~/.dsh`, or copy files into a new instance to bypass the checks.

## Which command should I use?

- Legacy Bash: the generated launcher or `bin/dsh-web-cli` from its original checkout. Its default manager root is `~/.local/share/dsh-web-cli`. The generated launcher may remember a custom `DSH_WEB_DSH_HOME` and `DSH_WEB_PROFILE`. Use that launcher and the original environment to check `doctor` and `status --json`. Old logs may contain credentials. Do not rely on legacy autostart or runtime rollback as data recovery.
- Desktop or another CLI: continue to use that application. Never run two writers on the same data.
- Early Go snapshots: stop with the original binary. Earlier builds may lack the data ownership record and use a different control protocol. Do not synthesize the missing file or replace the running binary.
- Go v0.1.0: use the original manager root and check `data.mode` in `doctor --json`. An `isolated` instance may qualify for offline backup and side-by-side upgrade. An `adopted` instance uses external data and cannot use ordinary `backup` or `upgrade`. To try a separate copy, follow the [quick start](README.en.md) with new directories and an unused port. Your old sessions will not appear there.

## Why not just switch versions?

DSH 0.4 may migrate workspace and schedule storage from v2 to v3. Older software may still serve a login page while failing to load workspaces. Rolling back the executable does not undo data changes.

Before considering any future migration, identify all writers and restart mechanisms, stop writes, preserve a complete restorable backup and rehearse on an isolated copy. Check nonempty workspaces, schedules, sessions, plugin paths and restarts. Never overwrite newer sessions with an older backup. Migration and restore create new offline copies. Switching writers is always manual.

## FAQ and references

A nonempty directory, missing owner record or stale lease is a reason to stop and investigate, not a prompt to delete files. See [security](security.md), [the upstream releases](https://github.com/deepseek-ai/deepseek-harness/releases) and [the Chinese guide](reusing-existing-home.md).
