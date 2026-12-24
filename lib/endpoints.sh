# shellcheck shell=bash
# Display and read-only diagnostics.
dsh_version_report() {
  local iv rv target c=0
  iv="$(dsh_installed_version 2>/dev/null || true)"
  rv="$(dsh_service_ready 2>/dev/null || true)"
  target="$(dsh_version_target 2>/dev/null || true)"
  dsh_say "Installed DSH: ${iv:-none}"
  # dsh_service_ready returns the verified PID, not a version. Only report a running version
  # after the installed package's binary and metadata agree, and only while that PID is live.
  if [ -n "$rv" ] && [ -n "$iv" ]; then dsh_say "Running DSH: $iv"; rv="$iv"
  elif [ -n "$rv" ]; then dsh_say 'Running DSH: running (version unavailable)'
  else dsh_say 'Running DSH: not running'
  fi
  dsh_say "Target DSH: ${target:-offline}"
  if [ -n "$iv" ] && [ -n "$target" ]; then
    c=0; dsh_version_cmp "$target" "$iv" || c=$?
    if [ "$c" -eq 0 ]; then dsh_say 'Update available.'; elif [ "$c" -eq 2 ]; then dsh_say 'Up to date.'; elif [ "$c" -eq 1 ]; then dsh_say 'Installed is newer than target.'; fi
  fi
}
dsh_update_check() {
  local iv target c=0
  iv="$(dsh_installed_version 2>/dev/null || true)"; target="$(dsh_version_target)" || return 1
  dsh_say "Installed DSH: ${iv:-none}"; dsh_say "Target DSH: $target"
  [ -n "$iv" ] || return 0
  dsh_version_cmp "$target" "$iv" || c=$?
  if [ "$c" -eq 0 ]; then dsh_say 'Update available.'; elif [ "$c" -eq 2 ]; then dsh_say 'Up to date.'; else dsh_say 'No downgrade: installed is newer than target.'; fi
}
dsh_service_logs() {
  local n="${1:-40}"
  dsh_is_int "$n" && [ "$n" -gt 0 ] || { dsh_fail 'LINES must be positive integer.'; return 2; }
  [ -r "$DSH_WEB_LOG" ] || { dsh_fail 'No managed log yet.'; return 1; }
  tail -n "$n" "$DSH_WEB_LOG"; dsh_warn 'Logs may include an access token; do not share or commit them.'
}
dsh_doctor() {
  local failures=0
  dsh_config_check || return 2
  dsh_require python3 curl lsof || failures=$((failures+1))
  if command -v node >/dev/null 2>&1 && dsh_node_valid "$(node -v | tr -d 'v\r')"; then :; else dsh_say 'Node: outside supported range.'; failures=$((failures+1)); fi
  dsh_say "Data: $DSH_WEB_HOME"
  dsh_say "Port: $DSH_WEB_PORT (loopback)"
  dsh_say "Profile: $DSH_HOME/profiles/$DSH_WEB_PROFILE"
  dsh_installed_version >/dev/null 2>&1 || { dsh_say 'DSH installation: absent/incomplete'; failures=$((failures+1)); }
  dsh_say "Issues: $failures"
  [ "$failures" -eq 0 ]
}
