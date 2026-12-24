# shellcheck shell=bash
# Validation and comparison helpers shared by CLI, installer and offline tests.
dsh_say() { printf '%s\n' "$*"; }
dsh_warn() { printf 'dsh-web-cli: WARNING: %s\n' "$*" >&2; }
dsh_fail() { printf 'dsh-web-cli: ERROR: %s\n' "$*" >&2; return 1; }
dsh_require() {
  local x
  for x in "$@"; do command -v "$x" >/dev/null 2>&1 || { dsh_fail "Missing prerequisite: $x"; return 1; }; done
}
dsh_is_int() { case "${1:-}" in ''|*[!0-9]*) return 1;; *) return 0;; esac; }
dsh_port() { dsh_is_int "$1" && [ "$1" -ge 1024 ] && [ "$1" -le 65535 ]; }
dsh_abs() { case "$1" in /*) return 0;; *) return 1;; esac; }
dsh_label() { case "$1" in ''|*[!A-Za-z0-9._-]*) return 1;; *) return 0;; esac; }
dsh_is_version() {
  local rc=0
  [[ "${1:-}" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.+-]+)?$ ]] || return 1
  dsh_version_cmp "$1" "$1" >/dev/null || rc=$?
  [ "$rc" -eq 2 ]
}
dsh_py_json() {
  "$DSH_WEB_PYTHON" - "$1" "$2" <<'PY'
import json,sys
try:
 d=json.load(open(sys.argv[1]))
 for k in sys.argv[2].split('.'): d=d[k]
 if type(d) not in (str,int): raise ValueError
 print(d)
except (OSError,ValueError,KeyError,TypeError): raise SystemExit(1)
PY
}
# Pre-release/build handling per SemVer. Exit 0 if a newer than b, 1 if older, 2 equal, 3 bad.
dsh_version_cmp() {
  "$DSH_WEB_PYTHON" - "$1" "$2" <<'PY'
import re,sys
p=re.compile(r'^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$')
def key(v):
    m=p.fullmatch(v)
    if not m: raise ValueError
    pre=m.group(4)
    if pre and any(x.isdigit() and len(x)>1 and x[0]=='0' for x in pre.split('.')): raise ValueError
    ident=None if not pre else [(0,int(x)) if x.isdigit() else (1,x) for x in pre.split('.')]
    return tuple(int(m.group(i)) for i in (1,2,3)),ident
def cmp(a,b):
    if a[0]!=b[0]: return (a[0]>b[0])-(a[0]<b[0])
    if a[1] is None or b[1] is None: return (a[1] is None)-(b[1] is None)
    for x,y in zip(a[1],b[1]):
        if x!=y: return (x>y)-(x<y)
    return (len(a[1])>len(b[1]))-(len(a[1])<len(b[1]))
try: d=cmp(key(sys.argv[1]),key(sys.argv[2]))
except ValueError: sys.exit(3)
sys.exit(0 if d>0 else 1 if d<0 else 2)
PY
}
dsh_node_valid() {
  "$DSH_WEB_PYTHON" - "$1" <<'PY'
import sys
try: a=tuple(map(int,sys.argv[1].split('.'))); assert len(a)==3
except Exception: raise SystemExit(1)
sys.exit(0 if (a>=(24,22,3) and a<(25,0,0)) or a>=(26,13,1) else 1)
PY
}
# File names are not process identifiers. For a launch we record a freshly created file's inode;
# a matching inode + creation time is evidence of the same process, never a command-line substring.
dsh_start_id() {
  local p=$1 raw
  if [ -r "/proc/$p/stat" ]; then
    raw="$(cat "/proc/$p/stat" 2>/dev/null)" || return 1
    raw="${raw##*) }"; printf 'linux:%s\n' "${raw%% *}"
  else
    raw="$(ps -p "$p" -o lstart= -o uid= 2>/dev/null)" || return 1
    printf 'darwin:%s\n' "$(printf '%s\n' "$raw" | awk 'NF{print $1"-"$2"-"$3"-"$4"-"$5"-"$6"-"$7}')"
  fi
}
