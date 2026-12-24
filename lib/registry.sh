# shellcheck shell=bash
# Read-only registry queries. A tag is mutable metadata; it is never blindly installed over the pin.
dsh_registry_url() {
  case "$DSH_WEB_REGISTRY" in
    https://registry.npmjs.org|https://registry.npmjs.org/|https://registry.npmmirror.com|https://registry.npmmirror.com/) ;;
    *) dsh_fail 'DSH_WEB_REGISTRY must be npmjs or npmmirror.'; return 2;;
  esac
  [[ "$1" =~ ^(latest|next|alpha)$ ]] || return 2
  printf '%s\n' "${DSH_WEB_REGISTRY%/}/@deepseek-ai%2Fdsh/$1"
}
dsh_release_target() {
  local file tag target
  if [ "$DSH_WEB_CHANNEL" = stable ] && [ -z "$DSH_WEB_VERSION" ]; then printf '%s\n' "$DSH_WEB_PIN"; return; fi
  tag="${DSH_WEB_VERSION:+$DSH_WEB_VERSION}"
  if [ -z "$tag" ]; then
    file="$(mktemp "${TMPDIR:-/tmp}/dsh-web-cli-release.XXXXXX.json")" || return 1
    if ! curl --proto '=https' --tlsv1.2 -fsSL --retry 2 --retry-all-errors --max-time 30 "$(dsh_registry_url "$DSH_WEB_CHANNEL")" -o "$file"; then rm -f "$file"; dsh_fail 'Could not query release metadata.'; return 1; fi
    target="$(dsh_py_json "$file" version)" || { rm -f "$file"; dsh_fail 'Malformed upstream version metadata.'; return 1; }
    rm -f "$file"
  else target="$tag"; fi
  dsh_version_cmp "$target" "$target" >/dev/null || { dsh_fail 'Invalid release version.'; return 1; }
  printf '%s\n' "$target"
}
dsh_check() {
  local iv target c=0; iv="$(dsh_installed_version 2>/dev/null || true)"; target="$(dsh_release_target)" || return 1
  dsh_say "Installed: ${iv:-none}"; dsh_say "Target (${DSH_WEB_CHANNEL}): $target"
  [ -n "$iv" ] || { dsh_say 'Not installed.'; return; }
  dsh_version_cmp "$target" "$iv" || c=$?
  if [ "$c" = 0 ]; then dsh_say 'Update available.'; elif [ "$c" = 2 ]; then dsh_say 'Up to date.'; elif [ "$c" = 1 ]; then dsh_say 'No downgrade: installed release is newer than target.'; else dsh_fail 'Could not compare installed and target versions.'; return 1; fi
}
