# shellcheck shell=bash
# Optional user-level startup units. Returns without touching any OS files in tests unless explicitly enabled.
dsh_platform_install() {
  local enable="$1" auto="$2"
  [ "$enable" = 1 ] || return 0
  local root="$DSH_WEB_DIR" py="$DSH_WEB_PYTHON" d="$DSH_WEB_HOME" home="$DSH_HOME" data="$DSH_WEB_DSH_HOME" profile="$DSH_WEB_PROFILE" port="$DSH_WEB_PORT" version="${DSH_WEB_VERSION:-}"
  if [ "$(uname -s)" = Darwin ]; then
    local agents="$HOME/Library/LaunchAgents" p="$HOME/Library/LaunchAgents/$DSH_WEB_LABEL.plist" up="$HOME/Library/LaunchAgents/$DSH_WEB_UPDATE_LABEL.plist" dest
    mkdir -p "$agents"
    for dest in "$p" "$up"; do
      if [ -f "$dest" ] && ! grep -qF "$root/bin/dsh-web-cli" "$dest"; then dsh_fail "Refusing to replace foreign launchd file $dest"; return 1; fi
    done
    plist_write() {
      local output="$1" label="$2" command="$3"
      "$py" - "$output" "$label" "$root" "$d" "$home" "$py" "$command" "$data" "$profile" "$port" "$version" <<'PY' || return 1
import sys,plistlib,pathlib
out,label,root,home,dsh,py,cmd,data,profile,port,version=sys.argv[1:]
mode='auto-upgrade' if cmd=='upgrade' else 'run'
args=[py,root+'/bin/dsh-web-cli',mode]
env={'DSH_WEB_HOME':home,'DSH_WEB_DSH_HOME':data,'DSH_HOME':dsh,'DSH_WEB_PROFILE':profile,'DSH_WEB_PORT':port,'DSH_WEB_AUTOUPDATE':'1' if cmd=='upgrade' else '0'}
if version: env['DSH_WEB_VERSION']=version
p={'Label':label,'ProgramArguments':args,'EnvironmentVariables':env,'StandardOutPath':home+'/logs/launchd-'+cmd+'.log','StandardErrorPath':home+'/logs/launchd-'+cmd+'.log'}
if cmd=='upgrade': p['StartCalendarInterval']={'Hour':4,'Minute':17}
if cmd=='start': p.update(RunAtLoad=True,KeepAlive={'SuccessfulExit':False},AbandonProcessGroup=True,LimitLoadToSessionType='Aqua')
pathlib.Path(out).write_bytes(plistlib.dumps(p))
PY
    }
    if [ -f "$p" ]; then launchctl unload "$p" >/dev/null 2>&1 || true; fi
      plist_write "$p" "$DSH_WEB_LABEL" start && plutil -lint "$p" >/dev/null && launchctl load "$p" || return 1
    if [ "$auto" = 1 ]; then
      if [ -f "$up" ]; then launchctl unload "$up" >/dev/null 2>&1 || true; fi
      plist_write "$up" "$DSH_WEB_UPDATE_LABEL" upgrade && plutil -lint "$up" >/dev/null && launchctl load "$up" || return 1
    fi
    dsh_say 'Registered macOS LaunchAgents (starts each login).'
  elif command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
    local units="$HOME/.config/systemd/user" s="$HOME/.config/systemd/user/$DSH_WEB_LABEL.service"
    local u="$HOME/.config/systemd/user/$DSH_WEB_UPDATE_LABEL.service" t="$HOME/.config/systemd/user/$DSH_WEB_UPDATE_LABEL.timer"
    mkdir -p "$units"
    if [ -f "$s" ] && ! grep -qF "$root/bin/dsh-web-cli" "$s"; then dsh_fail "Refusing to replace foreign unit $s"; return 1; fi
    local version_env=''
    [ -z "$version" ] || version_env="Environment=DSH_WEB_VERSION=$version"$'\n'
    cat > "$s" <<EOF
[Unit]
Description=dsh-web-cli official DSH loopback Web UI supervisor
[Service]
Type=simple
ExecStart=$py $root/bin/dsh-web-cli run
Restart=on-failure
RestartSec=5
Environment=DSH_WEB_HOME=$d
Environment=DSH_WEB_DSH_HOME=$data
Environment=DSH_HOME=$home
Environment=DSH_WEB_PROFILE=$profile
Environment=DSH_WEB_PORT=$port
${version_env}StandardOutput=append:$d/logs/supervisor.log
StandardError=append:$d/logs/supervisor.log
[Install]
WantedBy=default.target
EOF
    systemctl --user daemon-reload && systemctl --user enable --now "$DSH_WEB_LABEL.service" || return 1
    if [ "$auto" = 1 ]; then
      cat > "$u" <<EOF
[Unit]
Description=dsh-web-cli stable DSH update check
[Service]
Type=oneshot
ExecStart=$py $root/bin/dsh-web-cli auto-upgrade
Environment=DSH_WEB_HOME=$d
Environment=DSH_WEB_DSH_HOME=$data
Environment=DSH_HOME=$home
Environment=DSH_WEB_PROFILE=$profile
Environment=DSH_WEB_PORT=$port
${version_env}Environment=DSH_WEB_AUTOUPDATE=1
EOF
      cat > "$t" <<'EOF'
[Unit]
Description=Daily stable DSH update check
[Timer]
OnCalendar=*-*-* 04:17:00
Persistent=true
RandomizedDelaySec=15m
[Install]
WantedBy=timers.target
EOF
      systemctl --user daemon-reload && systemctl --user enable --now "$DSH_WEB_UPDATE_LABEL.timer" || return 1
    fi
    dsh_say 'Registered systemd --user units.'
  else dsh_fail '未找到可用的用户级 systemd。请用 --no-autostart 手动启动；Linux 使用 WSL2 或启用 systemd。'; return 1; fi
}
dsh_platform_remove() {
  local p
  if [ "$(uname -s)" = Darwin ]; then
    for p in "$HOME/Library/LaunchAgents/$DSH_WEB_LABEL.plist" "$HOME/Library/LaunchAgents/$DSH_WEB_UPDATE_LABEL.plist"; do
      if [ -f "$p" ] && grep -qF "$DSH_WEB_DIR/bin/dsh-web-cli" "$p"; then launchctl unload "$p" >/dev/null 2>&1 || true; rm -f "$p" || return 1; fi
    done
  elif command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
    for p in "$HOME/.config/systemd/user/$DSH_WEB_LABEL.service" "$HOME/.config/systemd/user/$DSH_WEB_UPDATE_LABEL.service" "$HOME/.config/systemd/user/$DSH_WEB_UPDATE_LABEL.timer"; do
      if [ -f "$p" ] && grep -qF "$DSH_WEB_DIR/bin/dsh-web-cli" "$p"; then systemctl --user disable --now "$(basename "$p")" >/dev/null 2>&1 || true; rm -f "$p" || return 1; fi
    done
    systemctl --user daemon-reload >/dev/null 2>&1 || true
  fi
}
