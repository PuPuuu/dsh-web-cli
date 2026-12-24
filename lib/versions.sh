# shellcheck shell=bash
# Registry metadata is untrusted. Versions are validated before display or use.
dsh_registry_json() {
  local selector="$1" file
  [[ "$selector" =~ ^(latest|next|alpha)$ ]] || { dsh_fail 'Channel must be next, alpha, or latest.'; return 2; }
  case "$DSH_WEB_REGISTRY" in
    https://registry.npmjs.org|https://registry.npmjs.org/|https://registry.npmmirror.com|https://registry.npmmirror.com/) ;;
    *) dsh_fail 'Supported registries: npmjs, npmmirror.'; return 2;;
  esac
  dsh_require curl python3 || return 1
  file="$(mktemp "${TMPDIR:-/tmp}/dsh-web-cli-release.XXXXXX")" || return 1
  if ! curl --proto '=https' --tlsv1.2 -fsSL --retry 2 --retry-all-errors --connect-timeout 10 --max-time 30 "${DSH_WEB_REGISTRY%/}/@deepseek-ai%2Fdsh/$selector" -o "$file"; then
    rm -f "$file"; dsh_fail 'Release lookup failed.'; return 1
  fi
  local version
  version="$(dsh_py_json "$file" version)" || { rm -f "$file"; dsh_fail 'Malformed version metadata.'; return 1; }
  rm -f "$file"
  dsh_version_cmp "$version" "$version" >/dev/null || { dsh_fail 'Invalid upstream version.'; return 1; }
  printf '%s\n' "$version"
}
# Pinned default. On an explicitly installed prerelease, stable does not point backwards.
dsh_version_target() {
  if [ -n "${DSH_WEB_VERSION:-}" ]; then printf '%s\n' "$DSH_WEB_VERSION"
  elif [ "$DSH_WEB_CHANNEL" = stable ]; then printf '%s\n' "${DSH_WEB_PIN:-$DSH_WEB_PINNED_VERSION}"
  else dsh_registry_json "$DSH_WEB_CHANNEL"
  fi
}
