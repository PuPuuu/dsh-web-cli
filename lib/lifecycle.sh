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
dsh_web_address_hint() {
  local url="$1"
  printf '访问地址（token 每个进程随机，重启后变化）：\n  %s\n\n' "$url"
  printf '首次用该地址登录后，浏览器会保存登录 cookie；清理 cookie 或更换浏览器后，请重新运行 dsh-web-cli url。\n'
  printf '脚本中只需要链接本身时，请使用：dsh-web-cli url --raw\n'
}
dsh_service_url_human() {
  local url
  if ! url="$(dsh_service_url)"; then
    dsh_fail "未找到可用的登录地址。请先检查 dsh-web-cli status，或查看日志：$DSH_WEB_LOG"
    return 1
  fi
  dsh_web_address_hint "$url"
}
dsh_service_start() {
  local pid offset start p url
  if p="$(dsh_service_ready 2>/dev/null)"; then
    dsh_say "已在运行：pid ${p}，端口 ${DSH_WEB_PORT}。"
    dsh_service_url_human
    return 0
  fi
  if [ -n "$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)" ]; then
    dsh_fail "端口 ${DSH_WEB_PORT} 已被其他进程占用，未启动新实例，也未停止任何进程。请关闭占用者，或通过 DSH_WEB_PORT 指定其他空闲端口。"
    return 1
  fi
  dsh_require lsof curl python3 || return 1
  if ! dsh_installed_version >/dev/null; then
    dsh_fail '尚未安装 DSH runtime。请先完成安装（dsh-web-cli install 或迁移接管说明）。'
    return 1
  fi
  dsh_profile_guard || return 1
  mkdir -p "$DSH_WEB_HOME/logs" "$DSH_WEB_HOME/run" "$DSH_WEB_DSH_HOME" || return 1
  touch "$DSH_WEB_LOG"; chmod 600 "$DSH_WEB_LOG" 2>/dev/null || true
  offset=$(wc -l < "$DSH_WEB_LOG" | tr -d ' ')
  dsh_say "正在启动 dsh-web-cli（profile ${DSH_WEB_PROFILE}，端口 ${DSH_WEB_PORT}）..."
  "$DSH_WEB_INSTALL" --profile "$DSH_WEB_PROFILE" --no-open --host 127.0.0.1 --port "$DSH_WEB_PORT" >> "$DSH_WEB_LOG" 2>&1 < /dev/null &
  pid=$!
  start="$(dsh_process_start "$pid")" || { kill -TERM "$pid" 2>/dev/null || true; dsh_fail '启动后无法记录进程身份，已取消本次启动。'; return 1; }
  python3 - "$DSH_WEB_STATE" "$pid" "$start" "$offset" "$DSH_WEB_PORT" "$DSH_WEB_HOME" "$DSH_WEB_INSTALL" <<'PY'
import json,os,sys
f,pid,start,offset,port,home,entry=sys.argv[1:]
with open(f,'w') as out: json.dump({'pid':int(pid),'start':start,'log_start':int(offset),'port':int(port),'home':home,'entry':entry},out)
os.chmod(f,0o600)
PY
  p=''
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
    if p="$(dsh_service_ready 2>/dev/null)"; then break; fi
    kill -0 "$pid" 2>/dev/null || { dsh_fail "DSH 进程提前退出。请运行 dsh-web-cli logs 60 查看日志：$DSH_WEB_LOG"; return 1; }
    sleep 1
  done
  [ -n "$p" ] || { dsh_fail "服务在等待就绪时超时。请运行 dsh-web-cli status 和 dsh-web-cli logs 60 检查：$DSH_WEB_LOG"; return 1; }
  dsh_say "已就绪：pid ${p}。"
  # The port can accept DSH auth before the `dsh web: ...?token=` line is
  # flushed to the managed log. Wait for that line before returning success;
  # otherwise callers see rc=1 while a healthy process is still running.
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    if url="$(dsh_service_url)"; then dsh_web_address_hint "$url"; return 0; fi
    kill -0 "$p" 2>/dev/null || { dsh_fail "DSH 进程在写出登录地址前退出。请运行 dsh-web-cli logs 60 查看：$DSH_WEB_LOG"; return 1; }
    sleep 1
  done
  dsh_fail "服务已启动（pid ${p}），但登录地址尚未写入日志。请稍后运行 dsh-web-cli url；仍失败时查看 dsh-web-cli logs 60。"
  return 1
}
# Foreground mode is for an actual service manager, which tracks the exec'd Node PID.
dsh_service_run() {
  local offset start
  dsh_service_ready >/dev/null 2>&1 && { dsh_fail '本实例已在运行，不能重复启动。'; return 1; }
  [ -z "$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)" ] || { dsh_fail "端口 ${DSH_WEB_PORT} 已被占用。请更换 DSH_WEB_PORT 或停止占用进程。"; return 1; }
  dsh_require lsof curl python3 || return 1
  dsh_installed_version >/dev/null || { dsh_fail '尚未安装 DSH runtime。'; return 1; }
  dsh_profile_guard || return 1
  mkdir -p "$DSH_WEB_HOME/logs" "$DSH_WEB_HOME/run" "$DSH_WEB_DSH_HOME" || return 1
  touch "$DSH_WEB_LOG"; chmod 600 "$DSH_WEB_LOG" 2>/dev/null || true
  offset=$(wc -l < "$DSH_WEB_LOG" | tr -d ' ')
  start="$(dsh_process_start "$$")" || { dsh_fail '无法记录后台进程身份，未启动。'; return 1; }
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
  local pid owner
  dsh_require lsof curl python3 || return 1
  if ! pid="$(dsh_service_ready 2>/dev/null)"; then
    owner="$(lsof -nP -iTCP:"$DSH_WEB_PORT" -sTCP:LISTEN -t 2>/dev/null || true)"
    if [ -z "$owner" ]; then
      dsh_say "未运行：端口 ${DSH_WEB_PORT} 没有监听，无需停止。"
      return 0
    fi
    dsh_fail "端口 ${DSH_WEB_PORT} 被其他进程占用（pid $(printf '%s' "$owner" | tr '\n' ' ')），该进程未通过本服务身份核验，已拒绝停止。"
    return 1
  fi
  dsh_say "正在停止：pid ${pid}（最多等待 30 秒）..."
  kill -TERM "$pid" || { dsh_fail "无法向 pid ${pid} 发送退出信号。"; return 1; }
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
    if ! kill -0 "$pid" 2>/dev/null; then unlink "$DSH_WEB_STATE"; dsh_say '已停止。'; return 0; fi
    sleep 1
  done
  dsh_fail "pid ${pid} 在 30 秒内未退出，未发送强制终止。请查看日志并确认该进程状态。"
  return 1
}
dsh_service_status() {
  local p iv rv etime rss fp kids
  iv="$(dsh_installed_version 2>/dev/null || true)"; rv=''
  if p="$(dsh_service_ready 2>/dev/null)"; then rv="$iv"; else p=''; fi
  if [ "${1:-}" = --json ]; then
    python3 -c 'import sys,json; p,iv,rv,port=sys.argv[1:]; print(json.dumps(dict(running=bool(p),pid=int(p) if p else None,port=int(port),installed_version=iv or None,running_version=rv or None)))' "$p" "$iv" "$rv" "$DSH_WEB_PORT"
    [ -n "$p" ]
    return
  fi
  if [ -z "$p" ]; then
    dsh_say '状态：未运行'
    dsh_say "  端口     : ${DSH_WEB_PORT}"
    dsh_say "  profile  : ${DSH_WEB_PROFILE}"
    dsh_say "  已安装   : ${iv:-未安装}"
    dsh_say '提示：运行 dsh-web-cli start 启动；如曾运行后退出，请查看 dsh-web-cli logs 60。'
    return 1
  fi
  etime="$(ps -o etime= -p "$p" 2>/dev/null | tr -d ' ')"
  rss="$(ps -o rss= -p "$p" 2>/dev/null | awk '{printf "%.0f MB", $1/1024}')"
  fp="$(footprint -p "$p" 2>/dev/null | awk '/phys_footprint:/ {print $2" "$3; exit}')" || true
  kids="$(pgrep -P "$p" 2>/dev/null | tr '\n' ' ')" || true
  dsh_say '状态：运行中'
  dsh_say "  pid      : ${p}"
  dsh_say "  端口     : ${DSH_WEB_PORT}"
  dsh_say "  profile  : ${DSH_WEB_PROFILE}"
  dsh_say "  已运行   : ${etime:-未知}"
  dsh_say "  物理足迹 : ${fp:-N/A}"
  dsh_say "  RSS      : ${rss:-N/A}"
  [ -z "$kids" ] || dsh_say "  子进程   : ${kids}"
  dsh_say "  运行版本 : ${rv:-未知}"
  return 0
}
