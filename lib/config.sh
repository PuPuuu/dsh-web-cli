# shellcheck shell=bash
# shellcheck disable=SC2034
# Configuration for one service. The manager root is separate from the DSH data home.
DSH_WEB_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
DSH_WEB_HOME="${DSH_WEB_HOME:-$HOME/.local/share/dsh-web-cli}"
DSH_WEB_RUNTIME="$DSH_WEB_HOME/runtime"
# One manager can own an isolated runtime while opting into an existing DSH home.
# The default remains isolated; do not infer a shared home from DSH_HOME.
DSH_WEB_DSH_HOME="${DSH_WEB_DSH_HOME:-$DSH_WEB_HOME/dsh-home}"
DSH_WEB_INSTALL="$DSH_WEB_RUNTIME/node_modules/.bin/dsh"
DSH_WEB_ENTRY="$DSH_WEB_RUNTIME/node_modules/@deepseek-ai/dsh/lib/bin.js"
DSH_WEB_META="$DSH_WEB_HOME/install.json"
DSH_WEB_STATE="$DSH_WEB_HOME/run/process.json"
DSH_WEB_LOG="$DSH_WEB_HOME/logs/dsh.log"
DSH_WEB_PORT="${DSH_WEB_PORT:-7788}"
DSH_WEB_PROFILE="${DSH_WEB_PROFILE:-web}"
DSH_WEB_CHANNEL="${DSH_WEB_CHANNEL:-stable}"
DSH_WEB_VERSION="${DSH_WEB_VERSION:-}"
DSH_WEB_AUTOUPDATE="${DSH_WEB_AUTOUPDATE:-0}"
DSH_WEB_PYTHON="${DSH_WEB_PYTHON:-$(command -v python3 2>/dev/null || printf python3)}"
DSH_WEB_LABEL="${DSH_WEB_LABEL:-io.shkey.dsh-web-cli}"
DSH_WEB_UPDATE_LABEL="${DSH_WEB_UPDATE_LABEL:-io.shkey.dsh-web-cli-update}"
DSH_WEB_PACKAGE="@deepseek-ai/dsh"
DSH_WEB_PIN="${DSH_WEB_PIN:-0.3.0-rc.5}"
DSH_WEB_REGISTRY="${DSH_WEB_REGISTRY:-https://registry.npmjs.org}"
# These path variables are consumed by scripts which source this configuration.
export DSH_HOME="$DSH_WEB_DSH_HOME" NO_COLOR=1
dsh_config_check() {
  local p
  dsh_abs "$DSH_WEB_HOME" && dsh_abs "$DSH_WEB_PYTHON" || { dsh_fail 'DSH_WEB_HOME and DSH_WEB_PYTHON must be absolute.'; return 2; }
  [ "$DSH_WEB_HOME" != "$HOME" ] && [ "$DSH_WEB_HOME" != "$HOME/.dsh" ] && [ "$DSH_WEB_HOME" != "$HOME/.local" ] || { dsh_fail 'Refusing to use shared home as data root.'; return 2; }
  case "$DSH_WEB_HOME/" in "$HOME/.dsh/"*) dsh_fail 'Do not share the desktop DSH profile.'; return 2;; esac
  for p in "$DSH_WEB_DSH_HOME" "$DSH_WEB_RUNTIME"; do dsh_abs "$p" || { dsh_fail 'Internal paths must be absolute.'; return 2; }; done
  [ "$DSH_WEB_DSH_HOME" != "$HOME" ] && [ "$DSH_WEB_DSH_HOME" != "/" ] && [ "$DSH_WEB_DSH_HOME" != "$DSH_WEB_HOME" ] || { dsh_fail 'Refusing to use the home directory, root, or manager root as DSH_HOME.'; return 2; }
  case "$DSH_WEB_DSH_HOME/" in "$DSH_WEB_RUNTIME/"*) dsh_fail 'DSH_HOME must not be inside the managed runtime.'; return 2;; esac
  if [ -e "$DSH_WEB_HOME/instance.json" ] || [ -d "$DSH_WEB_HOME/.installing" ] || [ -e "$DSH_WEB_DSH_HOME/.dsh-web-cli-owner.json" ] || [ -d "$DSH_WEB_DSH_HOME/.dsh-web-cli-active" ]; then
    dsh_fail 'Go-managed instance: use the Go binary with a separate root.'; return 2
  fi
  dsh_port "$DSH_WEB_PORT" || { dsh_fail 'DSH_WEB_PORT must be an integer 1024..65535.'; return 2; }
  [[ "$DSH_WEB_PROFILE" =~ ^[A-Za-z][A-Za-z0-9._-]*$ ]] && [ "$DSH_WEB_PROFILE" != desktop ] || { dsh_fail 'Choose an explicit supported profile (not desktop).'; return 2; }
  dsh_label "$DSH_WEB_LABEL" && dsh_label "$DSH_WEB_UPDATE_LABEL" || { dsh_fail 'Invalid service label.'; return 2; }
  case "$DSH_WEB_AUTOUPDATE" in 0|1) ;; *) dsh_fail 'DSH_WEB_AUTOUPDATE must be 0 or 1.'; return 2;; esac
  case "$DSH_WEB_CHANNEL" in stable|next|alpha) ;; *) dsh_fail 'Channel must be stable, next, or alpha.'; return 2;; esac
  case "$DSH_WEB_REGISTRY" in https://registry.npmjs.org|https://registry.npmjs.org/|https://registry.npmmirror.com|https://registry.npmmirror.com/) ;; *) dsh_fail 'Use npmjs or npmmirror registry.'; return 2;; esac
  [ -z "$DSH_WEB_VERSION" ] || dsh_is_version "$DSH_WEB_VERSION" || { dsh_fail 'Invalid DSH_WEB_VERSION.'; return 2; }
  dsh_require "$DSH_WEB_PYTHON" || return 2
}
