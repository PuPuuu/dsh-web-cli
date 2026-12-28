# shellcheck shell=bash
# A private copy of the official CLI. No global npm or Desktop installation is edited.
dsh_runtime_version() {
  local p="$DSH_WEB_RUNTIME/node_modules/@deepseek-ai/dsh/package.json"
  [ -x "$DSH_WEB_INSTALL" ] && [ -f "$DSH_WEB_ENTRY" ] && [ -f "$p" ] || return 1
  [ "$(dsh_py_json "$p" name 2>/dev/null || true)" = "$DSH_WEB_PACKAGE" ] || return 1
  dsh_py_json "$p" version
}
dsh_profile_available() {
  [ -f "$DSH_HOME/profiles/$DSH_WEB_PROFILE/package.json" ]
}
dsh_profiles_list() {
  local d name available=''
  if [ -d "$DSH_HOME/profiles" ]; then
    for d in "$DSH_HOME/profiles"/*; do
      [ -d "$d" ] || continue
      name="${d##*/}"
      available="${available}${available:+ }$name"
    done
  fi
  printf '%s\n' "$available"
}
dsh_profile_guard() {
  # An explicit existing home is easy to point at the wrong profile: the
  # default is web, while an older CLI profile is often called dsh-cli.
  [ "$DSH_WEB_DSH_HOME" != "$DSH_WEB_HOME/dsh-home" ] || return 0
  [ -d "$DSH_HOME/profiles" ] || return 0
  [ -n "$(dsh_profiles_list)" ] || return 0
  dsh_profile_available && return 0
  local available
  available="$(dsh_profiles_list)"
  { dsh_fail "已指定已有 DSH 数据目录，但没有找到所选 profile：$DSH_HOME/profiles/$DSH_WEB_PROFILE/package.json。只设置 DSH_WEB_DSH_HOME 不会自动选中旧 profile；请用 DSH_WEB_PROFILE 指定已有 profile（不能用 desktop）。已发现：${available:-无}";
    return 1; }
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
