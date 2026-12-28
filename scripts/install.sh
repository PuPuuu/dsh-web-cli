#!/usr/bin/env bash
# Install one isolated official DSH npm runtime. By default, no system registration.
set -euo pipefail
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
explicit_dsh_home="${DSH_WEB_DSH_HOME:-}"
# shellcheck source=../lib/common.sh
source "$ROOT/lib/common.sh"
# shellcheck source=../lib/config.sh
source "$ROOT/lib/config.sh"
# shellcheck source=../lib/runtime.sh
source "$ROOT/lib/runtime.sh"
# shellcheck source=../lib/lifecycle.sh
source "$ROOT/lib/lifecycle.sh"
# shellcheck source=../lib/versions.sh
source "$ROOT/lib/versions.sh"
# shellcheck source=../lib/platform.sh
source "$ROOT/lib/platform.sh"
auto="$DSH_WEB_AUTOUPDATE" enable=0 remove=0
while [ $# -gt 0 ]; do case "$1" in
  --remove) remove=1 ;;
  --port) shift; [ $# -gt 0 ] || { dsh_fail 'Missing value for --port.'; exit 2; }; DSH_WEB_PORT="$1"; export DSH_WEB_PORT ;;
  --autostart) enable=1 ;;
  --auto-update) auto=1 ;;
  --no-auto-update) auto=0 ;;
  --no-autostart) enable=0 ;;
  -h|--help) dsh_say 'install [--no-autostart] [--auto-update] [--port PORT]'; exit 0 ;;
  *) dsh_fail "Unknown option: $1"; exit 2 ;;
esac; shift; done
dsh_config_check
if [ "$remove" = 1 ]; then
  if [ -n "$(dsh_service_ready 2>/dev/null || true)" ]; then dsh_fail 'Stop first; no process was signaled.'; exit 1; fi
  dsh_platform_remove || exit 1
  dsh_say 'Service registrations removed. Your data and credentials are retained.'
  exit 0
fi
dsh_require python3 curl lsof npm node
target="${DSH_WEB_VERSION:-$DSH_WEB_PIN}"
if [ -n "$(dsh_service_ready 2>/dev/null || true)" ]; then
  [ "$enable" = 0 ] && dsh_is_version "$target" && [ "$(dsh_installed_version 2>/dev/null || true)" = "$target" ] || {
    dsh_fail 'Service is running; stop before changing the installation.'; exit 1
  }
  # Same version, explicit port/home, zero service changes: verify endpoint and print the existing URL.
  dsh_service_url || exit 1
  dsh_say "Already running and installed at $DSH_WEB_HOME; no changes."
  exit 0
fi
[ -z "$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)" ] || { dsh_fail 'Port belongs to another process; no process stopped.'; exit 1; }
dsh_node_valid "$(node -v | tr -d 'v\r')" || { dsh_fail 'DSH currently needs Node ^24.22.3 || >=26.13.1; install supported Node then retry.'; exit 1; }
[ "$DSH_WEB_CHANNEL" != next ] && [ "$DSH_WEB_CHANNEL" != alpha ] || [ -n "${DSH_WEB_VERSION:-}" ] || { dsh_fail 'Choose an explicit version in DSH_WEB_VERSION for pre-release channels.'; exit 2; }
dsh_is_version "$target" || { dsh_fail 'Invalid DSH version.'; exit 1; }
mkdir -p "$DSH_WEB_RUNTIME" "$DSH_WEB_HOME/run" "$DSH_WEB_HOME/logs" "$DSH_HOME" "$DSH_WEB_HOME/bin" || exit 1
npm_config_registry="$DSH_WEB_REGISTRY" npm install --prefix "$DSH_WEB_RUNTIME" --registry="$DSH_WEB_REGISTRY" --save-exact --no-audit --no-fund --ignore-scripts "$DSH_WEB_PACKAGE@$target" || { dsh_fail 'Official npm install failed; existing package tree untouched.'; exit 1; }
got="$(dsh_installed_version)" || { dsh_fail 'DSH version check failed; verify Node, native prerequisites and next guidance.'; exit 1; }
[ "$got" = "$target" ] || { dsh_fail 'Installed version differs from requested version.'; exit 1; }
python3 - "$DSH_WEB_META" "$got" <<'PY'
import json,os,sys
with open(sys.argv[1],'w') as f: json.dump({'version':sys.argv[2],'source':'https://registry.npmjs.org/@deepseek-ai/dsh'},f)
os.chmod(sys.argv[1],0o600)
PY
# The launcher carries only the selected instance home, no global PATH changes or symlinks.
python3 - "$ROOT/bin/dsh-web-cli" "$DSH_WEB_HOME/bin/dsh-web-cli" "$DSH_WEB_HOME" "$explicit_dsh_home" <<'PY'
import pathlib,sys,shlex,os
src,dst,home,data=sys.argv[1:]; p=pathlib.Path(dst)
if p.is_file() and 'dsh-web-cli' not in p.read_text(errors='ignore'): raise SystemExit('Refusing to replace unrelated launcher')
lines=['#!/bin/sh','export DSH_WEB_HOME='+shlex.quote(home)]
if data: lines.append('export DSH_WEB_DSH_HOME='+shlex.quote(data))
lines.append('exec '+shlex.quote(src)+' "$@"')
p.write_text('\n'.join(lines)+'\n'); p.chmod(0o700)
PY
if [ "$enable" = 1 ]; then
  export DSH_WEB_AUTOUPDATE="$auto"
  dsh_platform_install 1 "$auto" || { dsh_fail 'Registration failed; inspect install logs.'; exit 1; }
fi
if [ "$enable" = 0 ]; then
  dsh_service_start || { dsh_fail 'Installed, but startup failed; inspect logs/status.'; exit 1; }
fi
dsh_say "Installed official DSH $got at $DSH_WEB_HOME"
dsh_say "Command: $DSH_WEB_HOME/bin/dsh-web-cli"
[ "$enable" = 1 ] && dsh_say 'Start: background registration active. Stop by remove (not start again).' || dsh_say "Start: $DSH_WEB_HOME/bin/dsh-web-cli start"
dsh_say "Login: $DSH_WEB_HOME/bin/dsh-web-cli url ; configure Models in the browser."
