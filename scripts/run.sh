#!/usr/bin/env bash
# Instance lifecycle commands, invoked by bin/dsh-web-cli.
set -euo pipefail
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
# shellcheck source=../lib/common.sh
source "$ROOT/lib/common.sh"
# shellcheck source=../lib/config.sh
source "$ROOT/lib/config.sh"
# shellcheck source=../lib/service.sh
source "$ROOT/lib/service.sh"
# shellcheck source=../lib/registry.sh
source "$ROOT/lib/registry.sh"
dsh_config_check || exit 1
case "${1:-status}" in
  start)
    pid="$(dsh_live_pid 2>/dev/null || true)"; if [ -n "$pid" ]; then dsh_say "Already running (PID $pid)."; dsh_url; exit 0; fi
    if [ -n "$(dsh_listeners)" ]; then dsh_fail "Port $DSH_WEB_PORT is already in use; no process was stopped."; exit 1; fi
    dsh_installed_version_strict >/dev/null || { dsh_fail 'Run install first; no valid installed DSH was found.'; exit 1; }
    dsh_started
    ;;
  stop) dsh_stop;;
  restart) dsh_stop && dsh_started;;
  url) dsh_url;;
  logs)
    count="${2:-40}"; dsh_is_int "$count" || { dsh_fail 'Line count must be numeric.'; exit 2; }
    [ -r "$DSH_WEB_LOG" ] || { dsh_fail 'No service log yet.'; exit 1; }
    tail -n "$count" "$DSH_WEB_LOG"; dsh_warn 'Service logs may contain an access token; do not share them.'
    ;;
  status)
    iv="$(dsh_installed_version 2>/dev/null || true)"; pid="$(dsh_live_pid 2>/dev/null || true)"; rv=''; [ -z "$pid" ] || rv="$iv"
    if [ "${2:-}" = --json ]; then
      "$DSH_WEB_PYTHON" - "$pid" "$DSH_WEB_PORT" "$iv" "$rv" <<'PY'
import json,sys
p,port,iv,rv=sys.argv[1:]
print(json.dumps(dict(running=bool(p),pid=int(p) if p else None,port=int(port),installed_version=iv or None,running_version=rv or None))); sys.exit(0 if p else 1)
PY
    else
      dsh_say "State: $([ -n "$pid" ] && echo running || echo stopped)"; dsh_say "DSH installed: ${iv:-none}"; dsh_say "DSH running: ${rv:-not running}"; dsh_say "Port: $DSH_WEB_PORT"; [ -z "$pid" ] || dsh_say "PID: $pid"; [ -n "$pid" ] || exit 1
    fi
    ;;
  version) dsh_say "Installed: $(dsh_installed_version 2>/dev/null || printf none)"; dsh_say "Channel: $DSH_WEB_CHANNEL"; dsh_say "Pin: $DSH_WEB_PIN"; dsh_say "Profile: $DSH_WEB_PROFILE"; pid="$(dsh_live_pid 2>/dev/null || true)"; dsh_say "Running: $([ -n "$pid" ] && printf '%s (PID %s)' "$(dsh_installed_version)" "$pid" || printf 'not running')";;
  check) dsh_check;;
  *) dsh_fail "Unknown service command: $1"; exit 2;;
esac
