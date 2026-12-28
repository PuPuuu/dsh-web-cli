#!/usr/bin/env bash
# Offline unit tests: isolated temporary HOME + manager root, no launchd/systemd changes.
set -uo pipefail
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
_home=$(mktemp -d "${TMPDIR:-/tmp}/dsh-web-cli-test.XXXXXX}")
export HOME="$_home"
trap 'rm -rf -- "$HOME"' EXIT
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli"
_python=$(command -v python3)
export DSH_WEB_PYTHON="$_python"
source "$ROOT/lib/common.sh"
source "$ROOT/lib/config.sh"
source "$ROOT/lib/endpoints.sh"
source "$ROOT/lib/lifecycle.sh"
fails=0; count=0
pass() { count=$((count+1)); printf 'ok %s %s\n' "$count" "$1"; }
fail() { fails=$((fails+1)); printf 'FAIL %s\n' "$1" >&2; }
assert_rc() { local want="$1" label="$2"; shift 2; local got=0; "$@" >/dev/null 2>&1 || got=$?; [ "$got" -eq "$want" ] && pass "$label" || fail "$label (got $got, need $want)"; }
for row in '0.3.0-rc.10 0.3.0-rc.5 0' '0.3.0-rc.5 0.3.0-rc.10 1' '0.3.0 0.3.0-rc.5 0' '0.4.0-alpha.1 0.3.0-rc.5 0' '0.3.0+one 0.3.0+two 2' '0.3.00.1 bad 3'; do
  set -- $row; got=0; dsh_version_cmp "$1" "$2" || got=$?; [ "$got" = "$3" ] && pass "semver $1 $2" || fail "semver $1 $2"
done
assert_rc 0 'node 24.22.3' dsh_node_valid 24.22.3
assert_rc 0 'node 26.13.1' dsh_node_valid 26.13.1
assert_rc 1 'node 24.22.2 rejected' dsh_node_valid 24.22.2
assert_rc 1 'node 25.99.0 rejected' dsh_node_valid 25.99.0
assert_rc 0 'valid semver' dsh_is_version 0.3.0-rc.5
assert_rc 1 'invalid semver rejected' dsh_is_version 0.3.x
assert_rc 0 'port 7788' dsh_port 7788
assert_rc 1 'port 0 rejected' dsh_port 0
assert_rc 2 'equal semver compares equal' dsh_version_cmp 0.3.0-rc.5 0.3.0-rc.5
assert_rc 1 'inside ~/.dsh rejected' env DSH_WEB_HOME="$HOME/.dsh/project" "$ROOT/bin/dsh-web-cli" status
# Explicitly opting the *DSH data home* into ~/.dsh is supported; the manager root stays isolated.
override_out="$(env DSH_WEB_HOME="$HOME/manager-override" DSH_WEB_DSH_HOME="$HOME/.dsh" "$ROOT/bin/dsh-web-cli" profile 2>/dev/null)"
[ "$override_out" = "$(printf '当前实例 profile：%s\n%s' web "$HOME/.dsh/profiles/web")" ] && pass 'explicit DSH_WEB_DSH_HOME is honored' || fail 'explicit DSH_WEB_DSH_HOME is honored'
default_out="$(env DSH_WEB_HOME="$HOME/manager-default" DSH_HOME="$HOME/.dsh" "$ROOT/bin/dsh-web-cli" profile 2>/dev/null)"
[ "$default_out" = "$(printf '当前实例 profile：%s\n%s' web "$HOME/manager-default/dsh-home/profiles/web")" ] && pass 'default DSH home stays under manager root' || fail 'default DSH home stays under manager root'
assert_rc 1 'relative DSH_WEB_DSH_HOME rejected' env DSH_WEB_HOME="$HOME/manager-relative" DSH_WEB_DSH_HOME='relative/dsh' "$ROOT/bin/dsh-web-cli" status
[ ! -e "$HOME/.dsh" ] && pass 'offline profile tests create no real data home' || fail 'offline profile tests create no real data home'
assert_rc 0 'help works' "$ROOT/bin/dsh-web-cli" help
[ ! -e "$DSH_WEB_HOME" ] && pass 'help writes no files' || fail 'help writes no files'
assert_rc 1 'uninstalled status is stopped' "$ROOT/bin/dsh-web-cli" status
# Stopped-port stop must not report an error just because there is nothing to stop.
stop_out="$(env DSH_WEB_HOME="$HOME/new-uninstalled" DSH_WEB_PORT=65533 "$ROOT/bin/dsh-web-cli" stop 2>&1)"; stop_rc=$?
[ "$stop_rc" -eq 0 ] && case "$stop_out" in *'未运行：端口 65533 没有监听，无需停止。'*) pass 'stopped stop is friendly and returns success';; *) fail 'stopped stop is friendly and returns success';; esac || fail 'stopped stop is friendly and returns success'
assert_rc 1 'uninstalled start refuses' "$ROOT/bin/dsh-web-cli" start
[ ! -e "$DSH_WEB_HOME" ] && pass 'failed start creates no service files' || fail 'failed start creates no service files'
[ "$(DSH_WEB_HOME="$HOME/new" "$ROOT/bin/dsh-web-cli" version 2>/dev/null | head -1)" = 'dsh 版本信息' ] && pass 'clean version report' || fail 'clean version report'
[ ! -e "$HOME/new" ] && pass 'version creates no files' || fail 'version creates no files'
assert_mock_equal() {
  local installed="$1" target="$2" label="$3" got
  # These fixtures feed the reporting code only; no target operation or process is called.
  got="$(dsh_installed_version() { printf '%s\n' "$installed"; }
    dsh_version_target() { printf '%s\n' "$DSH_WEB_VERSION"; }
    DSH_WEB_VERSION="$target" dsh_update_check)" || { fail "$label (command failed)"; return; }
  case "$label" in
    same) if [ "$(printf '%s\n' "$got" | tail -1)" = '已是最新。' ]; then pass 'check same version exits cleanly'; else fail 'check same version exits cleanly'; fi;;
    available) if [ "$(printf '%s\n' "$got" | tail -1)" = '有可用更新：0.3.0-rc.5 → 0.4.0-alpha.1（仅检查；用 dsh-web-cli upgrade --dry-run 查看，再手动 upgrade）。' ]; then pass 'check newer target reports update'; else fail 'check newer target reports update'; fi;;
    older) if [ "$(printf '%s\n' "$got" | tail -1)" = '已安装版本高于目标版本，不自动降级。' ]; then pass 'check older target does not downgrade'; else fail 'check older target does not downgrade'; fi;;
  esac
}
assert_mock_equal 0.3.0-rc.5 0.3.0-rc.5 same
assert_mock_equal 0.3.0-rc.5 0.4.0-alpha.1 available
assert_mock_equal 0.3.0-rc.5 0.3.0-rc.4 older
help_out="$("$ROOT/bin/dsh-web-cli" help)"
case "$help_out" in *'首次使用：运行 dsh-web-cli url'*'token 每次启动都变化'*) case "$help_out" in *'help start'*) pass 'help explains first login and extra hints';; *) fail 'help explains first login and extra hints';; esac;; *) fail 'help explains first login and extra hints';; esac
case "$help_out" in *'已审查 pin'*) pass 'help describes channel semantics';; *) fail 'help describes channel semantics';; esac
start_out="$(dsh_web_address_hint 'http://127.0.0.1:7788/?token=test')"
case "$start_out" in *'每个进程随机'*'url --raw'*) pass 'login link warns about lifecycle and scripting';; *) fail 'login link warns about lifecycle and scripting';; esac
case "$("$ROOT/bin/dsh-web-cli" help url 2>/dev/null)" in *'用法：dsh-web-cli url'*) pass 'per-command help available';; *) fail 'per-command help available';; esac
exit "$fails"
