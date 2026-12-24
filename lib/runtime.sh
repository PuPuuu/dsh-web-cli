# shellcheck shell=bash
# A private copy of the official CLI. No global npm or Desktop installation is edited.
dsh_runtime_version() {
  local p="$DSH_WEB_RUNTIME/node_modules/@deepseek-ai/dsh/package.json"
  [ -x "$DSH_WEB_INSTALL" ] && [ -f "$DSH_WEB_ENTRY" ] && [ -f "$p" ] || return 1
  [ "$(dsh_py_json "$p" name 2>/dev/null || true)" = "$DSH_WEB_PACKAGE" ] || return 1
  dsh_py_json "$p" version
}
dsh_installed_version() {
  local v actual
  v="$(dsh_runtime_version)" || return 1
  dsh_is_version "$v" || return 1
  actual="$(DSH_HOME="$DSH_WEB_DSH_HOME" "$DSH_WEB_INSTALL" --version 2>/dev/null | tail -1 | tr -d '\r')" || return 1
  [ "$actual" = "$v" ] || return 1
  printf '%s\n' "$v"
}
dsh_safe_generation() {
  # A profile created by this wrapper has only the official base and web bundles.
  # Plugins installed by a user are supported explicitly, but not auto-upgraded unattended.
  local m="$DSH_HOME/profiles/$DSH_WEB_PROFILE/package.json" p="$DSH_HOME/profiles/$DSH_WEB_PROFILE/cordis.patch.yml"
  if [ -f "$m" ]; then
    dsh_py_json "$m" dsh.profile.bundles >/dev/null 2>&1 || return 1
    "$DSH_WEB_PYTHON" - "$m" <<'PY' || return 1
import json,sys
try:
 d=json.load(open(sys.argv[1])); b=d['dsh']['profile']['bundles']
 if b!=['@deepseek-ai/dsh-base','@deepseek-ai/dsh-web-app'] or d.get('dependencies'): raise SystemExit(1)
except Exception: raise SystemExit(1)
PY
  fi
  [ ! -f "$p" ] || ! grep -qE '^[[:space:]]*- ' "$p" || return 1
}
