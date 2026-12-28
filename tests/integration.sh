#!/usr/bin/env bash
# Opt-in smoke test against an existing official npm distribution. Never changes real project
# state, launchd/systemd, PATH or credentials. Uses a disposable HOME with an
# explicit legacy ~/.dsh data home, a non-default profile and a dedicated port.
set -euo pipefail
[ -n "${DSH_WEB_INTEGRATION_DIST:-}" ] || { printf 'Set DSH_WEB_INTEGRATION_DIST to a local installed DSH prefix (its node_modules contains @deepseek-ai/dsh).\n' >&2; exit 2; }
dist=$(realpath "$DSH_WEB_INTEGRATION_DIST")
[ -d "$dist/node_modules/@deepseek-ai/dsh" ] || { printf 'Need a local prefix with node_modules/@deepseek-ai/dsh.\n' >&2; exit 2; }
ROOT=$(PWD=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P); printf '%s' "$PWD")
TESTHOME=$(mktemp -d "${TMPDIR:-/tmp}/dsh-web-cli-integration.XXXXXX")
ROOTDATA="$TESTHOME/data"; PORT="${DSH_WEB_INTEGRATION_PORT:-18488}"
LEGACY="$TESTHOME/.dsh"; PROFILE=dsh-cli
case "$PORT" in 7788|7796|7797|7799|2345|23456) printf 'Refusing default or previously used port.\n' >&2; exit 2;; esac
cleanup() {
  HOME="$TESTHOME" DSH_WEB_HOME="$ROOTDATA" DSH_WEB_DSH_HOME="$LEGACY" DSH_WEB_PROFILE="$PROFILE" DSH_WEB_PORT="$PORT" "$ROOT/bin/dsh-web-cli" stop >/dev/null 2>&1 || true
  # Never clean by port alone: only the process group of this disposable integration fixture.
  if [ -f "$TESTHOME/.test-group" ]; then
    pgid=$(cat "$TESTHOME/.test-group")
    if [ "$pgid" -gt 1 ] && [ "$pgid" != "$$" ] && ps -p "$pgid" -o command= | grep -Fq "$TESTHOME/"; then kill -TERM -- "-$pgid" 2>/dev/null || true; sleep 1; fi
  fi
  rm -rf -- "$TESTHOME"
}
trap cleanup EXIT
HOME="$TESTHOME"
DSH_WEB_HOME="$ROOTDATA"
DSH_WEB_DSH_HOME="$LEGACY"
DSH_WEB_PROFILE="$PROFILE"
DSH_WEB_PORT="$PORT"
export HOME DSH_WEB_HOME DSH_WEB_DSH_HOME DSH_WEB_PROFILE DSH_WEB_PORT
# Don't install into default state; build a private runtime tree and version metadata.
# Never symlink package directories: tools that unlink direct children would follow and
# mutate the user's real install. Use a small real directory and two read-only references.
mkdir -p "$ROOTDATA/runtime/node_modules/.bin" "$ROOTDATA/logs" "$ROOTDATA/run" "$LEGACY/profiles/$PROFILE" "$ROOTDATA/runtime/node_modules/@deepseek-ai"
ln -s "$dist/node_modules/@deepseek-ai/dsh" "$ROOTDATA/runtime/node_modules/@deepseek-ai/dsh"
ln -s "$dist/node_modules/@deepseek-ai/dsh/lib/bin.js" "$ROOTDATA/runtime/node_modules/.bin/dsh"
VERSION=$(node -p 'require(process.argv[1]).version' "$dist/node_modules/@deepseek-ai/dsh/package.json")
printf '{"version":"%s"}\n' "$VERSION" > "$ROOTDATA/install.json"
"$ROOT/bin/dsh-web-cli" status --json || true
# Missing selected profiles must fail before a process is started.
bad_out="$(DSH_WEB_PROFILE=missing "$ROOT/bin/dsh-web-cli" start 2>&1 || true)"
case "$bad_out" in *'DSH_WEB_PROFILE'*'dsh-cli'*) :;; *) printf 'Profile guard output was unexpected: %s\n' "$bad_out" >&2; exit 1;; esac
# Create a genuine minimal web profile in the disposable home using the
# installed distribution's own initializer; no user profile or plugins involved.
(cd "$dist/node_modules/@deepseek-ai/dsh" && node --input-type=module - "$LEGACY/profiles/$PROFILE" <<'JS'
import { initProfile } from '@deepseek-ai/dsh-app-boot';
import { PROFILE_TEMPLATES } from '@deepseek-ai/dsh-official-bundles';
initProfile(process.argv[2], PROFILE_TEMPLATES.web.bundles);
JS
)
if ! "$ROOT/bin/dsh-web-cli" start > "$TESTHOME/start.log" 2>&1; then
  printf 'Integration start failed (redacted):\n' >&2
  sed -E 's/token=[A-Za-z0-9_-]+/token=<redacted>/g' "$TESTHOME/start.log" >&2
  if [ -r "$ROOTDATA/run/process.json" ]; then cp "$ROOTDATA/run/process.json" "$TESTHOME/.test-state.json"; python3 - "$TESTHOME/.test-state.json" "$TESTHOME/.test-group" <<'PY5'
import json,sys
p=json.load(open(sys.argv[1])); open(sys.argv[2],"w").write(str(p["pid"]))
PY5
  fi
  exit 1
fi
python3 - "$ROOTDATA/run/process.json" "$TESTHOME/.test-group" <<'PY5'
import json,sys
p=json.load(open(sys.argv[1])); open(sys.argv[2],"w").write(str(p["pid"]))
PY5
grep -q '已就绪：pid' "$TESTHOME/start.log"
grep -q 'token=' "$TESTHOME/start.log"
[ -d "$LEGACY/profiles/$PROFILE" ] && [ ! -e "$ROOTDATA/dsh-home" ]
python3 - "$ROOTDATA/run/process.json" "$ROOTDATA" "$LEGACY" <<'PY'
import json,sys
state=json.load(open(sys.argv[1])); assert state['home']==sys.argv[2]
PY
URL=$("$ROOT/bin/dsh-web-cli" url --raw)
TOKEN=${URL#*token=}
# A fresh browser trade a token for a cookie through a redirect. Check the exchange and then
# access the authenticated home with that cookie; do not print either credential.
CODE=$(curl -s -D "$TESTHOME/headers" -o "$TESTHOME/page" -w '%{http_code}' "http://127.0.0.1:$PORT/?token=$TOKEN" 2>/dev/null || true)
# The exchange returns a Set-Cookie + Location; the authenticated home must then be readable.
if [ "$CODE" = 303 ] || [ "$CODE" = 302 ]; then
  python3 - "$TESTHOME/headers" "$TESTHOME/cookie" <<'PY2'
import sys
raw=open(sys.argv[1],errors='ignore').read()
for line in raw.splitlines():
    if line.lower().startswith('set-cookie:'):
        open(sys.argv[2],'w').write(line.split(':',1)[1].strip().split(';',1)[0]+'\n'); break
PY2
  CODE=$(curl -s --config - -o "$TESTHOME/page" -w '%{http_code}' "http://127.0.0.1:$PORT/" <<EOF
header = "$(cat "$TESTHOME/cookie")"
EOF
)
fi
[ "$CODE" = 200 ] && grep -qi '<html\|<!doctype' "$TESTHOME/page"
"$ROOT/bin/dsh-web-cli" status --json > "$TESTHOME/status.json"
python3 - "$TESTHOME/status.json" "$PORT" "$VERSION" <<'PY'
import json,sys
d=json.load(open(sys.argv[1])); assert d['running'] and d['port']==int(sys.argv[2]) and d['running_version']==sys.argv[3]
PY
"$ROOT/bin/dsh-web-cli" stop > "$TESTHOME/stop.log"
grep -q '已停止。' "$TESTHOME/stop.log"
[ "$(curl -s --max-time 2 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/" || true)" = 000 ]
printf 'PASS explicit-home smoke: missing-profile guard, authenticated page, launcher, status JSON, stop\n'
