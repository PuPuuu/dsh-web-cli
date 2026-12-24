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
auto=0 dry=0
for a in "$@"; do case "$a" in --auto) auto=1;; --dry-run) dry=1;; *) dsh_fail 'upgrade [--auto] [--dry-run]'; exit 2;; esac; done
iv="$(dsh_installed_version)" || { dsh_fail 'Install first.'; exit 1; }
target="$(dsh_version_target)" || { dsh_fail 'Cannot resolve target version.'; exit 1; }
dsh_is_version "$target" || { dsh_fail 'Invalid target version.'; exit 1; }
dsh_say "Installed: $iv"; dsh_say "Target: $target"
c=0; dsh_version_cmp "$target" "$iv" || c=$?
if [ "$c" -eq 1 ] || [ "$c" -eq 2 ]; then dsh_say 'Already current; no downgrade.'; exit 0; fi
if [ "$c" -ne 0 ]; then dsh_fail 'Could not compare installed and target versions.'; exit 1; fi
if [ "$dry" = 1 ]; then dsh_say 'Dry run: no changes.'; exit 0; fi
if [ "$auto" = 1 ]; then [ "$DSH_WEB_AUTOUPDATE" = 1 ] || { dsh_fail 'Automatic updates not opted in.'; exit 1; }; fi
[ -z "$(dsh_service_ready 2>/dev/null || true)" ] || { dsh_fail 'Stop service before upgrade.'; exit 1; }
dsh_safe_generation || { dsh_fail 'Custom profile/plugins found: verify and upgrade separately, not automatically.'; exit 1; }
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
