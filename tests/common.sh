#!/usr/bin/env bash
# Shared helpers for the per-endpoint unit/e2e scripts.
# Source it (do not execute directly):
#   . "$(dirname "${BASH_SOURCE[0]}")/../common.sh" || exit 1
set -u

# Result counters are reset every time this file is sourced.
NB_PASS=0
NB_FAIL=0
NB_SKIP=0
NB_NAME="${NB_NAME:-tests}"

# ---------------------------------------------------------------------------
# Locate repo root by walking upwards until go.work is found.
# ---------------------------------------------------------------------------
nb_find_root() {
  local dir="$1" parent
  while :; do
    if [ -f "$dir/go.work" ]; then
      printf '%s' "$dir"
      return 0
    fi
    parent="$(dirname "$dir")"
    [ "$parent" = "$dir" ] && break
    dir="$parent"
  done
  return 1
}

NB_TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(nb_find_root "$NB_TESTS_DIR")" || {
  echo "ERROR: cannot find repo root (no go.work above $NB_TESTS_DIR)" >&2
  return 1 2>/dev/null || exit 1
}
export ROOT

# ---------------------------------------------------------------------------
# Optional .env. Real environment variables and CLI overrides always win.
# ---------------------------------------------------------------------------
NB_ENV_FILE="${NETBAR_ENV_FILE:-$ROOT/.env}"
if [ -f "$NB_ENV_FILE" ]; then
  while IFS= read -r nb_line || [ -n "$nb_line" ]; do
    case "$nb_line" in ''|\#*) continue ;; esac
    nb_line="${nb_line#export }"
    nb_key="${nb_line%%=*}"
    [ "$nb_key" = "$nb_line" ] && continue
    case "$nb_key" in [A-Za-z_]*) ;; *) continue ;; esac
    case "$nb_key" in *[!A-Za-z0-9_]*) continue ;; esac
    nb_val="${nb_line#*=}"
    case "$nb_val" in
      \"*\") nb_val="${nb_val#\"}"; nb_val="${nb_val%\"}" ;;
      \'*\') nb_val="${nb_val#\'}"; nb_val="${nb_val%\'}" ;;
    esac
    if [ -z "${!nb_key+x}" ]; then
      export "$nb_key=$nb_val"
    fi
  done < "$NB_ENV_FILE"
fi
unset nb_line nb_key nb_val

# ---------------------------------------------------------------------------
# Endpoint URLs. Defaults match scripts/e2e.sh where it pins a port; the
# remaining defaults are reasonable and every value can be overridden by env.
# ---------------------------------------------------------------------------
: "${IDC_URL:=http://127.0.0.1:21000}"
: "${PORTAL_UI_URL:=http://127.0.0.1:22000}"
: "${CASHIERD_URL:=http://127.0.0.1:22001}"
: "${CLIENTMGRD_URL:=http://127.0.0.1:22002}"
: "${RESOURCE_LAYER3D_URL:=http://127.0.0.1:22004}"
: "${DISKLESSD_URL:=http://127.0.0.1:22005}"
: "${C_PATCHER_URL:=http://127.0.0.1:23001}"
: "${C_GUARDIAN_URL:=http://127.0.0.1:23000}"
: "${CASHIER_URL:=http://127.0.0.1:24000}"
: "${C_DISKLESS_URL:=http://127.0.0.1:23002}"
export IDC_URL PORTAL_UI_URL CASHIERD_URL CLIENTMGRD_URL \
       RESOURCE_LAYER3D_URL DISKLESSD_URL C_PATCHER_URL C_GUARDIAN_URL CASHIER_URL C_DISKLESS_URL

: "${SKIP_UNREACHABLE:=1}"
: "${HTTP_TIMEOUT:=10}"
: "${HEALTH_WAIT:=5}"
export SKIP_UNREACHABLE HTTP_TIMEOUT HEALTH_WAIT

if ! command -v curl >/dev/null 2>&1; then
  echo "ERROR: curl not found in PATH; install curl before running these tests." >&2
  return 1 2>/dev/null || exit 1
fi

# ---------------------------------------------------------------------------
# Unified output + exit status.
# A script exits 0 when NB_FAIL == 0 (skips are reported but not failures),
# and 1 otherwise. NB_RESULT is machine-readable for run-all.sh / CI.
# ---------------------------------------------------------------------------
nb_pass() { NB_PASS=$((NB_PASS+1)); echo "  PASS $*"; }
nb_fail() { NB_FAIL=$((NB_FAIL+1)); echo "  FAIL $*"; }
nb_skip() { NB_SKIP=$((NB_SKIP+1)); echo "  SKIP $*"; }

nb_summary() {
  echo "---- $NB_NAME: PASS=$NB_PASS FAIL=$NB_FAIL SKIP=$NB_SKIP ----"
  echo "NB_RESULT name=$NB_NAME pass=$NB_PASS fail=$NB_FAIL skip=$NB_SKIP"
  [ "$NB_FAIL" -eq 0 ]
}

# ---------------------------------------------------------------------------
# HTTP helpers. No dependency on the `timeout` command (Windows Git Bash
# friendly): only curl -m plus loops with sleep are used.
# ---------------------------------------------------------------------------
# Optional per-endpoint auth headers. When NB_CASHIER_TOKEN is set, requests
# to CASHIER_URL carry X-Operator-Token so cashier operator auth is exercised.
nb_auth_args() {
  local url="$1"
  NB_AUTH_ARGS=()
  if [ -n "${NB_CASHIER_TOKEN:-}" ]; then
    case "$url" in
      "$CASHIER_URL"*) NB_AUTH_ARGS=(-H "X-Operator-Token: $NB_CASHIER_TOKEN") ;;
    esac
  fi
}

nb_http_code() {
  local url="$1" limit="${2:-$HTTP_TIMEOUT}" code
  nb_auth_args "$url"
  code="$(curl -s -m "$limit" --noproxy '*' "${NB_AUTH_ARGS[@]}" -o /dev/null -w '%{http_code}' "$url" 2>/dev/null)"
  case "$code" in ''|*[!0-9]*) code=000 ;; esac
  printf '%s' "$code"
}

nb_reachable() {
  local url="$1"
  [ "$(nb_http_code "$url" 3)" != "000" ]
}

# Preflight for an endpoint. Skips (or fails) the whole endpoint when down.
nb_require_service() {
  local url="$1" label="$2"
  if nb_reachable "$url"; then
    return 0
  fi
  if [ "${SKIP_UNREACHABLE:-1}" = "1" ]; then
    nb_skip "$label e2e: $url unreachable (SKIP_UNREACHABLE=1)"
  else
    nb_fail "$label e2e: $url unreachable (SKIP_UNREACHABLE=0)"
  fi
  return 1
}

# wait_health <url> [timeout_seconds] -- base URL or full /health URL.
wait_health() {
  local base="$1" limit="${2:-$HEALTH_WAIT}" url code i=0
  case "$base" in
    */health) url="$base" ;;
    */) url="${base}health" ;;
    *) url="$base/health" ;;
  esac
  while [ "$i" -lt "$limit" ]; do
    code="$(nb_http_code "$url" 3)"
    [ "$code" = "200" ] && return 0
    i=$((i+1))
    sleep 1
  done
  return 1
}

# check_http <method> <url> [expected_code] [json_body]
# expected_code may be a comma separated list, e.g. "200,201".
# Returns: 0 pass, 1 fail, 2 skipped (unreachable with SKIP_UNREACHABLE=1).
check_http() {
  local method="$1" url="$2" expected="${3:-200}" body="${4:-}"
  local out rc code resp ok=0 c oldifs nl=$'\n'
  nb_auth_args "$url"
  # curl appends the status after a newline; on transport failure it is 000.
  # No temp file is used, so this also works with Git Bash TMPDIR drive paths.
  if [ -n "$body" ]; then
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      -H 'Content-Type: application/json' "${NB_AUTH_ARGS[@]}" -d "$body" -w '\n%{http_code}' "$url" 2>/dev/null)"
    rc=$?
  else
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      "${NB_AUTH_ARGS[@]}" -w '\n%{http_code}' "$url" 2>/dev/null)"
    rc=$?
  fi
  code="${out##*$nl}"
  resp="${out%$nl*}"
  resp="${resp:0:240}"
  case "$code" in ''|*[!0-9]*) code=000 ;; esac

  if [ "$rc" -ne 0 ] || [ "$code" = "000" ]; then
    if [ "${SKIP_UNREACHABLE:-1}" = "1" ]; then
      nb_skip "$method $url (unreachable)"
      return 2
    fi
    nb_fail "$method $url (unreachable)"
    return 1
  fi

  oldifs="$IFS"
  IFS=','
  for c in $expected; do
    if [ "$c" = "$code" ]; then
      ok=1
      break
    fi
  done
  IFS="$oldifs"

  if [ "$ok" -eq 1 ]; then
    nb_pass "$method $url [$code]"
    return 0
  fi
  nb_fail "$method $url (expected $expected, got $code; body: $resp)"
  return 1
}

# Cashier operator token: logs in as admin with NETBAR_OPERATOR_PASS (default admin123)
# and caches NB_CASHIER_TOKEN for subsequent check_http / nb_http_code calls.
nb_cashier_token() {
  if [ -n "${NB_CASHIER_TOKEN:-}" ]; then
    printf '%s' "$NB_CASHIER_TOKEN"
    return 0
  fi
  local tok
  tok="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X POST -H 'Content-Type: application/json' \
    -d "{\"username\":\"admin\",\"password\":\"${NETBAR_OPERATOR_PASS:-admin123}\"}" \
    "$CASHIER_URL/api/auth/login" 2>/dev/null | \
    python -c "import sys,json; print(json.load(sys.stdin).get('token',''))" 2>/dev/null)"
  [ -n "$tok" ] && export NB_CASHIER_TOKEN="$tok"
  printf '%s' "$tok"
}

# Guardian local API token: c-guardian writes it to %APPDATA%/netbar/c-guardian.token
# and requires the X-NetBar-Token header on every /api/* endpoint.
nb_guardian_token() {
  local f="${NETBAR_TOKEN_FILE:-}"
  if [ -n "${GUARDIAN_TOKEN:-}" ]; then
    printf '%s' "$GUARDIAN_TOKEN"
    return 0
  fi
  if [ -z "$f" ]; then
    f="${APPDATA:-}/netbar/c-guardian.token"
    [ -f "$f" ] || f="${HOME:-}/.config/netbar/c-guardian.token"
    [ -f "$f" ] || f="/c/Users/jacky/AppData/Roaming/netbar/c-guardian.token"
  fi
  [ -f "$f" ] && tr -d ' \r\n\t' < "$f" 2>/dev/null
}

# check_http_auth <method> <url> [expected_code] [json_body]
# Same as check_http but sends the c-guardian token header when available.
check_http_auth() {
  local method="$1" url="$2" expected="${3:-200}" body="${4:-}"
  local tok out rc code resp ok=0 c oldifs nl=$'\n'
  tok="$(nb_guardian_token)"
  if [ -n "$body" ]; then
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      -H 'Content-Type: application/json' ${tok:+-H "X-NetBar-Token: $tok"} \
      -d "$body" -w '\n%{http_code}' "$url" 2>/dev/null)"
    rc=$?
  else
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      ${tok:+-H "X-NetBar-Token: $tok"} -w '\n%{http_code}' "$url" 2>/dev/null)"
    rc=$?
  fi
  code="${out##*$nl}"
  resp="${out%$nl*}"
  resp="${resp:0:240}"
  case "$code" in ''|*[!0-9]*) code=000 ;; esac
  if [ "$rc" -ne 0 ] || [ "$code" = "000" ]; then
    if [ "${SKIP_UNREACHABLE:-1}" = "1" ]; then
      nb_skip "$method $url (unreachable)"
      return 2
    fi
    nb_fail "$method $url (unreachable)"
    return 1
  fi
  oldifs="$IFS"; IFS=','
  for c in $expected; do
    if [ "$c" = "$code" ]; then ok=1; break; fi
  done
  IFS="$oldifs"
  if [ "$ok" -eq 1 ]; then
    nb_pass "$method $url [$code]"
    return 0
  fi
  nb_fail "$method $url (expected $expected, got $code; body: $resp)"
  return 1
}

# go_unit <module_relative_path> [label] -- runs go test ./... in that module.
go_unit() {
  local module="$1" label="${2:-$1}"
  echo "==> go test ./... ($module)"
  if (cd "$ROOT/$module" && go test ./...); then
    nb_pass "unit $label"
    return 0
  fi
  nb_fail "unit $label"
  return 1
}

# node_check <js_relative_path> [label] -- syntax check for renderer JavaScript.
node_check() {
  local file="$1" label="${2:-$1}"
  if ! command -v node >/dev/null 2>&1; then
    nb_skip "unit $label (node not found in PATH)"
    return 2
  fi
  if (cd "$ROOT" && node --check "$file"); then
    nb_pass "unit $label (node --check $file)"
    return 0
  fi
  nb_fail "unit $label (node --check $file)"
  return 1
}
