# shellcheck shell=bash
# Display and read-only diagnostics.
dsh_version_report() {
  local iv rv pid target c=0 latest_remote=''
  iv="$(dsh_installed_version 2>/dev/null || true)"
  pid="$(dsh_service_ready 2>/dev/null || true)"
  rv=''
  if [ -n "$pid" ] && [ -n "$iv" ]; then rv="$iv"; fi
  target="$(dsh_version_target 2>/dev/null || true)"
  if [ -n "$target" ] && [ "$DSH_WEB_CHANNEL" != stable ]; then latest_remote="$(dsh_registry_json "$DSH_WEB_CHANNEL" 2>/dev/null || true)"; fi
  dsh_say 'dsh 版本信息'
  dsh_say "  已安装版本 : ${iv:-未知}"
  dsh_say "  运行中版本 : ${rv:-未运行}"
  dsh_say "  安装路径   : ${DSH_WEB_RUNTIME}"
  dsh_say "  命令路径   : ${DSH_WEB_INSTALL}"
  dsh_say "  profile    : ${DSH_WEB_PROFILE}"
  dsh_say "  升级通道   : ${DSH_WEB_CHANNEL}"
  if [ -n "$pid" ] && [ -n "$rv" ] && [ -n "$iv" ] && [ "$rv" != "$iv" ]; then
    dsh_say '  注意       : 运行版本与已装版本不一致，执行 restart 生效'
  fi
  if [ -n "$target" ]; then dsh_say "  通道目标   : ${target}（${DSH_WEB_CHANNEL}）"; fi
  if [ -n "$latest_remote" ]; then dsh_say "  远端最新   : ${latest_remote}（仅查询，不自动升级）"; fi
  if [ -n "$iv" ] && [ -n "$target" ]; then
    c=0; dsh_version_cmp "$target" "$iv" || c=$?
    if [ "$c" -eq 0 ]; then dsh_say '  更新状态   : 有可用更新，可用 dsh-web-cli upgrade --dry-run 预览。'
    elif [ "$c" -eq 2 ]; then dsh_say '  更新状态   : 已是最新。'
    elif [ "$c" -eq 1 ]; then dsh_say '  更新状态   : 已安装的是更新版本，不自动降级。'; fi
  fi
}
dsh_update_check() {
  local iv target c=0
  iv="$(dsh_installed_version 2>/dev/null || true)"; target="$(dsh_version_target)" || return 1
  dsh_say "已安装：${iv:-未安装}"
  dsh_say "通道 ${DSH_WEB_CHANNEL} 目标：${target}"
  [ -n "$iv" ] || { dsh_say '当前尚未安装；此命令只检查，不安装。'; return 0; }
  dsh_version_cmp "$target" "$iv" || c=$?
  if [ "$c" -eq 0 ]; then dsh_say "有可用更新：${iv} → ${target}（仅检查；用 dsh-web-cli upgrade --dry-run 查看，再手动 upgrade）。"
  elif [ "$c" -eq 2 ]; then dsh_say '已是最新。'
  elif [ "$c" -eq 1 ]; then dsh_say '已安装版本高于目标版本，不自动降级。'
  else dsh_fail '无法比较版本，未作任何更改。'; return 1; fi
}
dsh_service_logs() {
  local n="${1:-40}"
  dsh_is_int "$n" && [ "$n" -gt 0 ] || { dsh_fail '行数必须是正整数，例如：dsh-web-cli logs 60。'; return 2; }
  [ -r "$DSH_WEB_LOG" ] || { dsh_fail "暂无日志文件：${DSH_WEB_LOG}。确认服务是否启动及 DSH_WEB_HOME 是否正确。"; return 1; }
  dsh_say "日志：${DSH_WEB_LOG}（最近 ${n} 行）"
  tail -n "$n" "$DSH_WEB_LOG"
  dsh_warn '日志可能含当前登录 token，请勿分享或提交。'
}
dsh_doctor() {
  local failures=0 profile_dir available='' d name
  dsh_config_check || return 2
  dsh_require python3 curl lsof || failures=$((failures+1))
  if command -v node >/dev/null 2>&1 && dsh_node_valid "$(node -v | tr -d 'v\r')"; then :; else dsh_say 'Node：当前版本不在 DSH 的支持范围（需要 Node 24 ≥24.22.3 或 26 ≥26.13.1，按 0.4.0-rc.1 要求检查）。'; failures=$((failures+1)); fi
  dsh_say "管理器目录：${DSH_WEB_HOME}"
  dsh_say "DSH_HOME：${DSH_HOME}"
  dsh_say "本机地址：http://127.0.0.1:${DSH_WEB_PORT}（仅本机）"
  profile_dir="$DSH_HOME/profiles/$DSH_WEB_PROFILE"
  dsh_say "profile：${profile_dir}"
  dsh_say "安装版本：$(dsh_installed_version 2>/dev/null || printf '未安装或不完整')"
  dsh_installed_version >/dev/null 2>&1 || { dsh_say "未检测到完整 DSH 安装：${DSH_WEB_INSTALL}"; failures=$((failures+1)); }
  if [ -f "$profile_dir/package.json" ]; then
    dsh_say 'profile 状态：已找到'
  else
    dsh_say "profile 状态：未找到 ${profile_dir}/package.json"
    if [ -d "$DSH_HOME/profiles" ]; then
      for d in "$DSH_HOME/profiles"/*; do
        [ -d "$d" ] || continue
        name="${d##*/}"
        available="${available}${available:+ }$name"
      done
    fi
    if [ -n "$available" ]; then
      dsh_say "已有 profile：${available}（用 DSH_WEB_PROFILE 指定；不支持 desktop）"
    fi
    dsh_say '若复用已有 DSH 家目录，请用 DSH_WEB_PROFILE 指定其中已有 profile；只设 DSH_WEB_DSH_HOME 不会自动选中它。'
    failures=$((failures+1))
  fi
  if [ "$DSH_WEB_DSH_HOME" != "$DSH_WEB_HOME/dsh-home" ]; then
    dsh_say '数据模式：显式指定了非默认数据目录；确认没有其他 DSH 实例同时写入该目录。'
  fi
  dsh_say "发现问题：${failures}"
  if [ "$failures" -ne 0 ]; then dsh_say '建议：先根据上面的项目修复环境；不影响现有服务。'; fi
  [ "$failures" -eq 0 ]
}
