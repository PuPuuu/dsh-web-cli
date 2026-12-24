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
assert_rc 0 'help works' "$ROOT/bin/dsh-web-cli" help
[ ! -e "$DSH_WEB_HOME" ] && pass 'help writes no files' || fail 'help writes no files'
assert_rc 1 'uninstalled status is stopped' "$ROOT/bin/dsh-web-cli" status
assert_rc 1 'uninstalled stop does nothing' "$ROOT/bin/dsh-web-cli" stop
assert_rc 1 'uninstalled start refuses' "$ROOT/bin/dsh-web-cli" start
[ ! -e "$DSH_WEB_HOME" ] && pass 'failed start creates no service files' || fail 'failed start creates no service files'
[ "$(DSH_WEB_HOME="$HOME/new" "$ROOT/bin/dsh-web-cli" version 2>/dev/null | head -1)" = 'Installed DSH: none' ] && pass 'clean version report' || fail 'clean version report'
[ ! -e "$HOME/new" ] && pass 'version creates no files' || fail 'version creates no files'
assert_mock_equal() {
  local installed="$1" target="$2" label="$3" got
  # These fixtures feed the reporting code only; no target operation or process is called.
  got="$(dsh_installed_version() { printf '%s\n' "$installed"; }
    dsh_version_target() { printf '%s\n' "$DSH_WEB_VERSION"; }
    DSH_WEB_VERSION="$target" dsh_update_check)" || { fail "$label (command failed)"; return; }
  case "$label" in
    same) if [ "$(printf '%s\n' "$got" | tail -1)" = 'Up to date.' ]; then pass 'check same version exits cleanly'; else fail 'check same version exits cleanly'; fi;;
    available) if [ "$(printf '%s\n' "$got" | tail -1)" = 'Update available.' ]; then pass 'check newer target reports update'; else fail 'check newer target reports update'; fi;;
    older) if [ "$(printf '%s\n' "$got" | tail -1)" = 'No downgrade: installed is newer than target.' ]; then pass 'check older target does not downgrade'; else fail 'check older target does not downgrade'; fi;;
  esac
}
assert_mock_equal 0.3.0-rc.5 0.3.0-rc.5 same
assert_mock_equal 0.3.0-rc.5 0.4.0-alpha.1 available
assert_mock_equal 0.3.0-rc.5 0.3.0-rc.4 older
exit "$fails"
