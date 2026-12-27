# shellcheck shell=bash
# Instance lifecycle. Requirements: lib/common, config, runtime loaded by caller.
dsh_state_field() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$DSH_WEB_STATE" "$1"; }
# Stable birth identity, independent of locale, UID column padding and ps formatting.
dsh_process_start() {
  if [ -r "/proc/$1/stat" ]; then
    python3 - "$1" <<'PY'
import sys
raw=open('/proc/'+sys.argv[1]+'/stat').read().rsplit(')',1)[1].split()
print('linux:'+raw[19])
PY
  else
    local started owner
    started="$(LC_ALL=C /bin/ps -p "$1" -o lstart= | awk '{$1=$1; print}')" || return 1
    owner="$(/bin/ps -p "$1" -o uid= | awk '{print $1}')" || return 1
    [ -n "$started" ] && [ -n "$owner" ] || return 1
    printf 'darwin:%s:%s\n' "$started" "$owner"
  fi
}
dsh_service_pid() {
  local pid start actual owner command
  [ -r "$DSH_WEB_STATE" ] || return 1
  pid="$(dsh_state_field pid 2>/dev/null)" || return 1
  start="$(dsh_state_field start 2>/dev/null)" || return 1
  [ "$pid" != "$$" ] && [ "$pid" != "$PPID" ] || return 1
  dsh_is_int "$pid" && [ "$pid" -gt 1 ] || return 1
  actual="$(dsh_process_start "$pid")" || return 1
  [ "$actual" = "$start" ] || return 1
  owner="$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)"
  [ "$owner" = "$pid" ] || return 1
  command="$(ps -p "$pid" -o command= 2>/dev/null)" || return 1
  # The upstream bin.js is a Node ESM script. Keep its shebang an implementation detail: a direct launch reports `node ENTRY ...`, while an env shebang can report `ENTRY ...`. Both must be exact argv, never substring matching.
  case "$command" in
    "$DSH_WEB_INSTALL --profile $DSH_WEB_PROFILE --no-open --host 127.0.0.1 --port $DSH_WEB_PORT"|"node $DSH_WEB_INSTALL --profile $DSH_WEB_PROFILE --no-open --host 127.0.0.1 --port $DSH_WEB_PORT") ;;
    *) return 1 ;;
  esac
  printf '%s\n' "$pid"
}
dsh_service_ready() {
  local p
  p="$(dsh_service_pid)" || return 1
  [ "$(curl --noproxy '*' -s --max-time 3 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$DSH_WEB_PORT/")" = 401 ] || return 1
  printf '%s\n' "$p"
}
dsh_service_url() {
  dsh_service_ready >/dev/null || return 1
  python3 - "$DSH_WEB_LOG" "$DSH_WEB_STATE" "$DSH_WEB_PORT" <<'PY'
import json,re,sys
try: base=json.load(open(sys.argv[2]))['log_start']; lines=open(sys.argv[1],errors='replace').read().splitlines()
except (OSError,ValueError,KeyError): raise SystemExit(1)
if not isinstance(base,int) or base<0: raise SystemExit(1)
rx=re.compile(r'^dsh web: (http://127\.0\.0\.1:'+sys.argv[3]+r'/\?token=[A-Za-z0-9_-]+)$')
for l in reversed(lines[base:]):
  m=rx.fullmatch(l.strip())
  if m: print(m[1]); break
else: raise SystemExit(1)
PY
}
dsh_service_start() {
  local pid offset start p
  dsh_service_ready >/dev/null && { dsh_say 'Already running.'; dsh_service_url; return; }
  [ -z "$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null)" ] || { dsh_fail "Port $DSH_WEB_PORT occupied; nothing stopped."; return 1; }
  dsh_require lsof curl python3
  dsh_installed_version >/dev/null || { dsh_fail 'Install required.'; return 1; }
  mkdir -p "$DSH_WEB_HOME/logs" "$DSH_WEB_HOME/run" "$DSH_WEB_DSH_HOME" || return 1
  touch "$DSH_WEB_LOG"; chmod 600 "$DSH_WEB_LOG" 2>/dev/null || true
  offset=$(wc -l < "$DSH_WEB_LOG" | tr -d ' ')
  "$DSH_WEB_INSTALL" --profile "$DSH_WEB_PROFILE" --no-open --host 127.0.0.1 --port "$DSH_WEB_PORT" >> "$DSH_WEB_LOG" 2>&1 < /dev/null &
  pid=$!
  start="$(dsh_process_start "$pid")" || { kill -TERM "$pid" 2>/dev/null || true; dsh_fail 'Cannot record process birth.'; return 1; }
  python3 - "$DSH_WEB_STATE" "$pid" "$start" "$offset" "$DSH_WEB_PORT" "$DSH_WEB_HOME" "$DSH_WEB_INSTALL" <<'PY'
import json,os,sys
f,pid,start,offset,port,home,entry=sys.argv[1:]
with open(f,'w') as out: json.dump({'pid':int(pid),'start':start,'log_start':int(offset),'port':int(port),'home':home,'entry':entry},out)
os.chmod(f,0o600)
PY
  p=''
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
    if p="$(dsh_service_ready 2>/dev/null)"; then break; fi
    kill -0 "$pid" 2>/dev/null || { dsh_fail 'DSH exited during startup; see log.'; return 1; }
    sleep 1
  done
  [ -n "$p" ] || { dsh_fail 'Service not ready; see logs.'; return 1; }
  dsh_say "Started (pid $p)."
  # The port can accept DSH auth before the `dsh web: ...?token=` line is
  # flushed to the managed log. Wait for that line before returning success;
  # otherwise callers see rc=1 while a healthy process is still running.
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    if dsh_service_url; then return 0; fi
    kill -0 "$p" 2>/dev/null || { dsh_fail 'DSH exited before its login URL was available.'; return 1; }
    sleep 1
  done
  dsh_fail 'Service is running, but its login URL was not readable; retry url or inspect logs.'
  return 1
}
# Foreground mode is for an actual service manager, which tracks the exec'd Node PID.
dsh_service_run() {
  local offset start
  dsh_service_ready >/dev/null 2>&1 && { dsh_fail 'Service is already running.'; return 1; }
  [ -z "$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)" ] || { dsh_fail "Port $DSH_WEB_PORT is already in use."; return 1; }
  dsh_require lsof curl python3
  dsh_installed_version >/dev/null || { dsh_fail 'Install required.'; return 1; }
  mkdir -p "$DSH_WEB_HOME/logs" "$DSH_WEB_HOME/run" "$DSH_WEB_DSH_HOME" || return 1
  touch "$DSH_WEB_LOG"; chmod 600 "$DSH_WEB_LOG" 2>/dev/null || true
  offset=$(wc -l < "$DSH_WEB_LOG" | tr -d ' ')
  start="$(dsh_process_start "$$")" || { dsh_fail 'Cannot record supervisor process birth.'; return 1; }
  python3 - "$DSH_WEB_STATE" "$$" "$start" "$offset" "$DSH_WEB_PORT" "$DSH_WEB_HOME" "$DSH_WEB_INSTALL" <<'PY' || return 1
import json,os,sys
f,pid,start,offset,port,home,entry=sys.argv[1:]
with open(f,'w') as out: json.dump({'pid':int(pid),'start':start,'log_start':int(offset),'port':int(port),'home':home,'entry':entry},out)
os.chmod(f,0o600)
PY
  # Keep the PID/birth identity intact across exec so status, URL and stop verify this process.
  exec "$DSH_WEB_INSTALL" --profile "$DSH_WEB_PROFILE" --no-open --host 127.0.0.1 --port "$DSH_WEB_PORT" >> "$DSH_WEB_LOG" 2>&1 < /dev/null
}
dsh_service_stop() {
  local pid
  dsh_require lsof curl python3
  pid="$(dsh_service_ready)" || { dsh_fail 'No verified running service; nothing stopped.'; return 1; }
  kill -TERM "$pid" || { dsh_fail 'Cannot request exit.'; return 1; }
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
    if ! kill -0 "$pid" 2>/dev/null; then unlink "$DSH_WEB_STATE"; dsh_say 'Stopped.'; return 0; fi
    sleep 1
  done
  dsh_fail 'PID did not exit within 30s; not sending SIGKILL.'; return 1
}
dsh_service_status() {
  local p iv rv
  iv="$(dsh_installed_version 2>/dev/null || true)"; rv=''
  if p="$(dsh_service_ready 2>/dev/null)"; then rv="$iv"; else p=''; fi
  if [ "${1:-}" = --json ]; then
    python3 -c 'import sys,json; p,iv,rv,port=sys.argv[1:]; print(json.dumps(dict(running=bool(p),pid=int(p) if p else None,port=int(port),installed_version=iv or None,running_version=rv or None)))' "$p" "$iv" "$rv" "$DSH_WEB_PORT"
  else
    dsh_say "Running: $([ -n "$p" ] && printf 'yes (pid %s)' "$p" || printf no)"; dsh_say "Installed: ${iv:-none}"; dsh_say "Running version: ${rv:-none}"; dsh_say "Port: $DSH_WEB_PORT"
  fi
  [ -n "$p" ]
}
