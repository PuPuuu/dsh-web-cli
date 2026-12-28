#!/usr/bin/env bash
# Update only this manager's private runtime. Keep running code + data isolated while validating.
set -euo pipefail
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
# shellcheck source=../lib/common.sh
source "$ROOT/lib/common.sh"
# shellcheck source=../lib/config.sh
source "$ROOT/lib/config.sh"
# shellcheck source=../lib/versions.sh
source "$ROOT/lib/versions.sh"
# shellcheck source=../lib/runtime.sh
source "$ROOT/lib/runtime.sh"
# shellcheck source=../lib/lifecycle.sh
source "$ROOT/lib/lifecycle.sh"
# shellcheck source=../lib/endpoints.sh
source "$ROOT/lib/endpoints.sh"
# shellcheck source=../lib/platform.sh
dsh_config_check
dsh_profile_guard || exit 1
auto=0 dry=0
for a in "$@"; do case "$a" in --auto) auto=1;; --dry-run) dry=1;; *) dsh_fail '用法：dsh-web-cli upgrade [--dry-run]。先 dry-run，再手动执行。'; exit 2;; esac; done
iv="$(dsh_installed_version)" || { dsh_fail '尚未安装 DSH runtime，无法升级。'; exit 1; }
target="$(dsh_version_target)" || { dsh_fail '无法读取目标版本。请检查网络/Dsh registry 或显式设置 DSH_WEB_VERSION。'; exit 1; }
dsh_is_version "$target" || { dsh_fail '目标版本不是有效的语义版本号。'; exit 1; }
dsh_say "已安装：${iv}"; dsh_say "目标版本：${target}"
c=0; dsh_version_cmp "$target" "$iv" || c=$?
if [ "$c" -eq 1 ] || [ "$c" -eq 2 ]; then dsh_say '当前已是目标版本或更新，不自动降级；未作改动。'; exit 0; fi
if [ "$c" -ne 0 ]; then dsh_fail 'Could not compare installed and target versions.'; exit 1; fi
if [ "$dry" = 1 ]; then dsh_say '预览完成：将升级到上面的目标版本；未下载、未改文件、未重启。'; exit 0; fi
if [ "$auto" = 1 ]; then [ "$DSH_WEB_AUTOUPDATE" = 1 ] || { dsh_fail '未启用自动升级。请显式设定 DSH_WEB_AUTOUPDATE=1 并按安装文档审核自启，或手动 upgrade。'; exit 1; }; fi
[ -z "$(dsh_service_ready 2>/dev/null || true)" ] || { dsh_fail '请先停本实例（dsh-web-cli stop），再升级；升级尚未开始。'; exit 1; }
dsh_safe_generation || { dsh_fail '检测到自定义 profile 或插件；为保护配置未自动升级。请先人工核对兼容性并另做备份。'; exit 1; }
dsh_require npm node python3 curl lsof
dsh_node_valid "$(node -v | tr -d 'vr')" || { dsh_fail 'Installed Node is unsupported.'; exit 1; }
stage="$DSH_WEB_HOME/runtime.candidate.$$"
previous="$DSH_WEB_HOME/runtime.previous"
cleanup() { case "$stage" in "$DSH_WEB_HOME"/runtime.candidate.*) rm -rf -- "$stage";; esac; }
trap cleanup EXIT
mkdir -p "$stage" "$DSH_WEB_HOME/run"
npm_config_registry="$DSH_WEB_REGISTRY" npm install --prefix "$stage" --registry="$DSH_WEB_REGISTRY" --no-audit --no-fund --ignore-scripts --save-exact "$DSH_WEB_PACKAGE@$target" || { dsh_fail 'Candidate install failed; current install unchanged.'; exit 1; }
[ -x "$stage/node_modules/.bin/dsh" ] || { dsh_fail 'No candidate executable.'; exit 1; }
[ "$(DSH_HOME="$DSH_WEB_DSH_HOME" "$stage/node_modules/.bin/dsh" --version | tail -1 | tr -d '\r')" = "$target" ] || { dsh_fail 'Candidate version check failed.'; exit 1; }
if [ -d "$previous" ]; then rm -rf -- "$previous"; fi
mv "$DSH_WEB_RUNTIME" "$previous" || { dsh_fail 'Cannot back up old runtime.'; exit 1; }
if ! mv "$stage" "$DSH_WEB_RUNTIME"; then mv "$previous" "$DSH_WEB_RUNTIME"; dsh_fail 'Cannot activate candidate.'; exit 1; fi
# Store metadata only after binary version verification; activation uses the same private profile.
python3 - "$DSH_WEB_META" "$target" <<'PY'
import json,os,sys
with open(sys.argv[1],'w') as f: json.dump({'version':sys.argv[2]},f)
os.chmod(sys.argv[1],0o600)
PY
if ! dsh_service_start; then
  rm -rf -- "$DSH_WEB_RUNTIME"; mv "$previous" "$DSH_WEB_RUNTIME"
  python3 - "$DSH_WEB_META" "$iv" <<'PY'
import json,os,sys
with open(sys.argv[1],'w') as f: json.dump({'version':sys.argv[2]},f)
os.chmod(sys.argv[1],0o600)
PY
  dsh_fail 'New binary failed startup; restored old runtime and metadata.'; exit 1
fi
dsh_say "Upgraded to $target. Previous runtime kept at $previous."
