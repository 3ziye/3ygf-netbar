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
: "${IDC_URL:=http://127.0.0.1:19000}"
: "${PORTALD_URL:=http://127.0.0.1:19001}"
: "${BILLINGD_URL:=http://127.0.0.1:9101}"
: "${SHOPD_URL:=http://127.0.0.1:9102}"
: "${CLIENTMGRD_URL:=http://127.0.0.1:9103}"
: "${GAMED_URL:=http://127.0.0.1:9104}"
: "${OPSD_URL:=http://127.0.0.1:9106}"
: "${AUDITD_URL:=http://127.0.0.1:9107}"
: "${LAYER3D_URL:=http://127.0.0.1:19220}"
: "${PATCHD_URL:=http://127.0.0.1:19210}"
: "${GUARDIAND_URL:=http://127.0.0.1:19100}"
: "${CASHIERD_URL:=http://127.0.0.1:19300}"
export IDC_URL PORTALD_URL BILLINGD_URL SHOPD_URL CLIENTMGRD_URL GAMED_URL \
       OPSD_URL AUDITD_URL LAYER3D_URL PATCHD_URL GUARDIAND_URL CASHIERD_URL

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
nb_http_code() {
  local url="$1" limit="${2:-$HTTP_TIMEOUT}" code
  code="$(curl -s -m "$limit" --noproxy '*' -o /dev/null -w '%{http_code}' "$url" 2>/dev/null)"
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
  # curl appends the status after a newline; on transport failure it is 000.
  # No temp file is used, so this also works with Git Bash TMPDIR drive paths.
  if [ -n "$body" ]; then
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      -H 'Content-Type: application/json' -d "$body" -w '\n%{http_code}' "$url" 2>/dev/null)"
    rc=$?
  else
    out="$(curl -s -m "$HTTP_TIMEOUT" --noproxy '*' -X "$method" \
      -w '\n%{http_code}' "$url" 2>/dev/null)"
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

# Guardian local API token: guardiand writes it to %APPDATA%/netbar/guardian.token
# and requires the X-NetBar-Token header on every /api/* endpoint.
nb_guardian_token() {
  local f="${NETBAR_TOKEN_FILE:-}"
  if [ -n "${GUARDIAN_TOKEN:-}" ]; then
    printf '%s' "$GUARDIAN_TOKEN"
    return 0
  fi
  if [ -z "$f" ]; then
    f="${APPDATA:-}/netbar/guardian.token"
    [ -f "$f" ] || f="/c/Users/jacky/AppData/Roaming/netbar/guardian.token"
  fi
  [ -f "$f" ] && tr -d ' \r\n\t' < "$f" 2>/dev/null
}

# check_http_auth <method> <url> [expected_code] [json_body]
# Same as check_http but sends the guardian token header when available.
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

# node_check <js_relative_path> [label] -- syntax check for Electron JS.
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
