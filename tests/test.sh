#!/usr/bin/env bash
# Offline unit tests: isolated temporary HOME + manager root, no launchd/systemd changes.
set -uo pipefail
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
_home=$(mktemp -d "${TMPDIR:-/tmp}/dsh-web-cli-test.XXXXXX")
[ -n "$_home" ] && [ -d "$_home" ] || exit 1
export HOME="$_home"
trap 'rm -rf -- "$HOME"' EXIT
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli"
_python=$(command -v python3)
export DSH_WEB_PYTHON="$_python"
_platform=$(uname -s)
source "$ROOT/lib/common.sh"
source "$ROOT/lib/config.sh"
source "$ROOT/lib/endpoints.sh"
source "$ROOT/lib/lifecycle.sh"
# shellcheck source=../lib/platform.sh
source "$ROOT/lib/platform.sh"
# shellcheck source=../lib/launcher.sh
source "$ROOT/lib/launcher.sh"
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
# Unsafe shared data roots must fail before any files are created or processes touched.
assert_rc 1 'HOME cannot be DSH_WEB_DSH_HOME' env DSH_WEB_HOME="$HOME/manager-bad-home" DSH_WEB_DSH_HOME="$HOME" "$ROOT/bin/dsh-web-cli" status
assert_rc 1 'manager root cannot equal DSH_HOME' env DSH_WEB_HOME="$HOME/manager-same" DSH_WEB_DSH_HOME="$HOME/manager-same" "$ROOT/bin/dsh-web-cli" status
assert_rc 1 'DSH_HOME cannot be inside managed runtime' env DSH_WEB_HOME="$HOME/manager-bad-runtime" DSH_WEB_DSH_HOME="$HOME/manager-bad-runtime/runtime/dsh-home" "$ROOT/bin/dsh-web-cli" status
assert_rc 1 'manager root cannot be inside DSH_HOME' env DSH_WEB_HOME="$HOME/.dsh/manager" DSH_WEB_DSH_HOME="$HOME/.dsh" "$ROOT/bin/dsh-web-cli" status
[ ! -e "$HOME/.dsh" ] && pass 'unsafe-home checks create nothing' || fail 'unsafe-home checks create nothing'
# The generated launcher remembers install-time data home, profile, port and explicit version.
env HOME="$HOME" DSH_WEB_PYTHON="$_python" DSH_WEB_HOME="$HOME/manager-launcher" \
  DSH_WEB_DSH_HOME="$HOME/.dsh" DSH_WEB_PROFILE=existing DSH_WEB_PORT=17793 DSH_WEB_VERSION=0.4.0-rc.1 \
  bash -c 'source "$1/lib/common.sh"; source "$1/lib/config.sh"; source "$1/lib/platform.sh"; source "$1/lib/launcher.sh"; dsh_write_launcher "$DSH_WEB_VERSION"' _ "$ROOT"
launcher="$HOME/manager-launcher/bin/dsh-web-cli"
case "$("$launcher" profile 2>/dev/null)" in *'existing'*"$HOME/.dsh/profiles/existing"*) pass 'generated launcher remembers data home and profile';; *) fail 'generated launcher remembers data home and profile';; esac
case "$("$launcher" status --json 2>/dev/null)" in *'"port": 17793'*) pass 'generated launcher remembers port';; *) fail 'generated launcher remembers port';; esac
case "$(DSH_WEB_PROFILE=override DSH_WEB_PORT=17794 DSH_WEB_DSH_HOME="$HOME/other-home" "$launcher" profile 2>/dev/null)" in *"$HOME/other-home/profiles/override"*) pass 'generated launcher allows explicit overrides';; *) fail 'generated launcher allows explicit overrides';; esac
case "$(DSH_WEB_PORT=17794 "$launcher" status --json 2>/dev/null)" in *'"port": 17794'*) pass 'generated launcher overrides port without rewriting it';; *) fail 'generated launcher overrides port without rewriting it';; esac
# doctor must make a mismatched/absent profile visible before start.
mkdir -p "$HOME/.dsh/profiles/existing" "$HOME/.dsh/profiles/another"
dsh_diag="$(env HOME="$HOME" DSH_WEB_HOME="$HOME/manager-launcher" "$launcher" doctor 2>&1 || true)"
case "$dsh_diag" in *'profile 状态：未找到'*) case "$dsh_diag" in *'已有 profile：'*'existing'*'DSH_WEB_PROFILE'*) pass 'doctor lists available profiles when the selected one is missing';; *) fail 'doctor lists available profiles when the selected one is missing';; esac;; *) fail 'doctor lists available profiles when the selected one is missing';; esac
printf '{"name":"@deepseek-ai/dsh"}\n' > "$HOME/.dsh/profiles/existing/package.json"
dsh_diag="$(env HOME="$HOME" DSH_WEB_HOME="$HOME/manager-launcher" "$launcher" doctor 2>&1 || true)"
case "$dsh_diag" in *'DSH_HOME：'*"$HOME/.dsh"*'profile 状态：已找到'*) pass 'doctor shows the explicit home and found profile';; *) fail 'doctor shows the explicit home and found profile';; esac
if env HOME="$HOME" DSH_WEB_HOME="$HOME/manager-launcher" DSH_WEB_DSH_HOME="$HOME/.dsh" DSH_WEB_PROFILE=missing bash -c 'source "$1/lib/common.sh"; source "$1/lib/config.sh"; source "$1/lib/runtime.sh"; dsh_profile_guard' _ "$ROOT" >/dev/null 2>&1; then fail 'explicit home rejects a missing profile'; else pass 'explicit home rejects a missing profile'; fi
# Fake platform commands exercise both unit generators without touching real services.
mkdir -p "$HOME/fakebin"
printf '#!/bin/sh\nprintf "%%s\\n" "$@" >> "$TEST_MOCK_LOG"\nexit 0\n' > "$HOME/fakebin/launchctl"
cp "$HOME/fakebin/launchctl" "$HOME/fakebin/plutil"
cp "$HOME/fakebin/launchctl" "$HOME/fakebin/systemctl"
printf '#!/bin/sh\nprintf "%%s\\n" "$1"\n' > "$HOME/fakebin/uname"
chmod +x "$HOME/fakebin/"*
export TEST_MOCK_LOG="$HOME/mock-platform.log"
test_mock_log="$HOME/mock-platform.log"
if [ "$_platform" = Darwin ]; then
  printf '#!/bin/sh\nprintf "%%s\\n" Darwin\n' > "$HOME/fakebin/uname"
  chmod +x "$HOME/fakebin/uname"
  env HOME="$HOME" DSH_WEB_PYTHON="$_python" DSH_WEB_HOME="$HOME/manager-darwin" DSH_WEB_DSH_HOME="$HOME/.dsh" \
    DSH_WEB_PROFILE=existing DSH_WEB_PORT=17795 DSH_WEB_VERSION=0.4.0-rc.1 PATH="$HOME/fakebin:$PATH" TEST_MOCK_LOG="$test_mock_log" \
    bash -c 'source "$1/lib/common.sh"; source "$1/lib/config.sh"; source "$1/lib/platform.sh"; dsh_platform_install 1 0' _ "$ROOT"
  darwin_rc=$?
  [ "$darwin_rc" -eq 0 ] && python3 - "$HOME/Library/LaunchAgents/io.shkey.dsh-web-cli.plist" "$HOME" <<'PY'
import plistlib,sys
p=plistlib.load(open(sys.argv[1],'rb')); e=p['EnvironmentVariables']; h=sys.argv[2]
assert e['DSH_WEB_HOME']==h+'/manager-darwin'
assert e['DSH_WEB_DSH_HOME']==h+'/.dsh' and e['DSH_HOME']==h+'/.dsh'
assert e['DSH_WEB_PROFILE']=='existing' and e['DSH_WEB_PORT']=='17795' and e['DSH_WEB_VERSION']=='0.4.0-rc.1'
assert e['DSH_WEB_AUTOUPDATE']=='0'
PY
  [ "$darwin_rc" -eq 0 ] && pass 'macOS LaunchAgent stores explicit home, profile, port and version' || fail 'macOS LaunchAgent stores explicit home, profile, port and version'
else
  echo 'skip macOS LaunchAgent template (host platform is not Darwin)'
fi
printf '#!/bin/sh\nprintf "%%s\\n" Linux\n' > "$HOME/fakebin/uname"
chmod +x "$HOME/fakebin/uname"
env HOME="$HOME" DSH_WEB_PYTHON="$_python" DSH_WEB_HOME="$HOME/manager-systemd" DSH_WEB_DSH_HOME="$HOME/.dsh" \
  DSH_WEB_PROFILE=existing DSH_WEB_PORT=17796 DSH_WEB_VERSION=0.4.0-rc.1 PATH="$HOME/fakebin:$PATH" TEST_MOCK_LOG="$test_mock_log" \
  bash -c 'source "$1/lib/common.sh"; source "$1/lib/config.sh"; source "$1/lib/platform.sh"; dsh_platform_install 1 1' _ "$ROOT"
systemd_rc=$?
unit="$HOME/.config/systemd/user/io.shkey.dsh-web-cli.service"
update_unit="$HOME/.config/systemd/user/io.shkey.dsh-web-cli-update.service"
if [ "$systemd_rc" -eq 0 ] && [ -f "$unit" ] && [ -f "$update_unit" ] && grep -qF "Environment=DSH_WEB_DSH_HOME=$HOME/.dsh" "$unit" && grep -qF 'Environment=DSH_WEB_PROFILE=existing' "$unit" && grep -qF 'Environment=DSH_WEB_PORT=17796' "$unit" && grep -qF 'Environment=DSH_WEB_VERSION=0.4.0-rc.1' "$unit" && grep -qF 'Environment=DSH_WEB_PROFILE=existing' "$update_unit" && grep -qF 'Environment=DSH_WEB_PORT=17796' "$update_unit" && grep -qF 'Environment=DSH_WEB_VERSION=0.4.0-rc.1' "$update_unit" && grep -qF 'Environment=DSH_WEB_AUTOUPDATE=1' "$update_unit" && ! grep -q '^DSH_WEB_DSH_HOME=' "$unit"; then pass 'systemd units store explicit home, profile, port and version'; else fail 'systemd units store explicit home, profile, port and version'; fi
env HOME="$HOME" DSH_WEB_HOME="$HOME/manager-systemd" DSH_WEB_DSH_HOME="$HOME/.dsh" DSH_WEB_PROFILE=existing PATH="$HOME/fakebin:$PATH" TEST_MOCK_LOG="$test_mock_log" \
  bash -c 'source "$1/lib/common.sh"; source "$1/lib/config.sh"; source "$1/lib/platform.sh"; dsh_platform_remove' _ "$ROOT"
[ ! -e "$unit" ] && [ ! -e "$update_unit" ] && pass 'remove deletes owned systemd units using the actual repo path' || fail 'remove deletes owned systemd units using the actual repo path'
[ -d "$HOME/.dsh/profiles/existing" ] && pass 'offline profile tests use only temporary data home' || fail 'offline profile tests use only temporary data home'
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
case "$help_out" in *'DSH_WEB_DSH_HOME'*) pass 'help lists explicit DSH home variable';; *) fail 'help lists explicit DSH home variable';; esac
case "$("$ROOT/bin/dsh-web-cli" help install 2>/dev/null)" in *'DSH_WEB_DSH_HOME'*'DSH_WEB_PROFILE'*'reusing-existing-home'*) pass 'install help explains existing home and profiles';; *) fail 'install help explains existing home and profiles';; esac
start_out="$(dsh_web_address_hint 'http://127.0.0.1:7788/?token=test')"
case "$start_out" in *'每个进程随机'*'url --raw'*) pass 'login link warns about lifecycle and scripting';; *) fail 'login link warns about lifecycle and scripting';; esac
case "$("$ROOT/bin/dsh-web-cli" help url 2>/dev/null)" in *'用法：dsh-web-cli url'*) pass 'per-command help available';; *) fail 'per-command help available';; esac
mkdir -p "$HOME/go-data" "$HOME/go-root"
: > "$HOME/go-data/.dsh-web-cli-owner.json"
: > "$HOME/go-root/instance.json"
assert_rc 1 'reject Go data even when stopped' env DSH_WEB_DSH_HOME="$HOME/go-data" "$ROOT/bin/dsh-web-cli" profile
assert_rc 1 'reject Go manager root' env DSH_WEB_HOME="$HOME/go-root" "$ROOT/bin/dsh-web-cli" profile
exit "$fails"
