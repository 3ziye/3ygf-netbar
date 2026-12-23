# Per-endpoint unit / e2e scripts

Each endpoint has its own pair of stand-alone scripts. They never start or stop
services: they only test what is already running (or run in-process unit tests).
The existing `scripts/e2e.sh` is untouched.

## Layout

```
tests/
  common.sh                shared helpers (sourced, not executed)
  run-all.sh               run every endpoint: unit first, then e2e
  <endpoint>/unit.sh       unit tests for one endpoint
  <endpoint>/e2e.sh        HTTP e2e checks for one endpoint
```

Endpoints (directory names under `tests/`, same as the Go module directory
names): `3zy-IDC`, `portal`, `auth`, `y-server-cashier`, `y-server-clientmgr`,
`y-server-diskless`, `y-server-resource-layer3`, `y-client-netbar-user-patcher`, `y-client-netbar-user-guardian`,
`y-client-cashier`, `portal-ui`, `y-client-netbar-user-ui`.

All scripts locate the repo root by walking upwards for `go.work`, so they work
from any current directory. All paths are relative to that root.

## Run one endpoint

```bash
bash tests/3zy-IDC/unit.sh
bash tests/3zy-IDC/e2e.sh

bash tests/portal/unit.sh
bash tests/portal/e2e.sh
```

Or let `run-all.sh` filter:

```bash
ONLY=3zy-IDC bash tests/run-all.sh
```

`unit.sh` runs `go test ./...` in the endpoint's Go module. The two Electron
endpoints have no Go module: their `unit.sh` runs `node --check` on the renderer
(and main / preload) JavaScript instead.

`e2e.sh` preflights the endpoint, then checks `/health` plus 1-3 key HTTP
endpoints with `check_http`. `portal/e2e.sh` additionally covers the group
APIs (`GET/POST /api/groups`, `/api/groups/games?query=`,
`/api/groups/machine?machine_id=A01`), `GET /api/bootstrap?lang=zh-CN&machine_id=A01`
and `POST /api/diskless/auth` with a `machine_id`. The POST uses a unique group
name so repeated CI runs do not collide.

`y-client-cashier/e2e.sh` additionally checks the redesigned console page markers, local
request validation, call-ack persistence (`POST /api/calls/{id}/ack`, restored to
`pending` afterwards), and the P1 proxies (orders, member ledger, deposits,
shifts, daily report). Those proxies sit behind portal's store license gate: a
403 (invalid/missing license) is reported as a single `SKIP` instead of failing;
`scripts/e2e.sh` issues a license and then exercises the full P0/P1 cashier flow
(checkout discount/credit/settle/refund, deposits, shift summary, daily report).

`portal-ui` and `y-client-netbar-user-ui` are Electron apps without their own HTTP
port; their e2e checks the backend endpoints they consume (`portal` and
`guardian` respectively).

## Run everything in CI

```bash
bash tests/run-all.sh
```

CI can use the per-script `NB_RESULT` line (machine readable) or just the exit
code:

- exit `0`: no endpoint failed (SKIP is allowed);
- exit `1`: at least one endpoint failed.

`run-all.sh` prints one `PASS` / `FAIL` / `SKIP` line per endpoint and a final
`TOTAL:` summary. Any failure makes the whole run non-zero.

Unreachable services are **not** reported as success. By default
`SKIP_UNREACHABLE=1`: when an endpoint cannot be contacted, its e2e prints an
explicit `SKIP` and the endpoint is counted as skipped. Set it to `0` to make
unreachable endpoints a hard `FAIL`:

```bash
SKIP_UNREACHABLE=0 bash tests/run-all.sh
```

`run-all.sh` passes the variable through to every child script.

## Environment variables / overrides

Defaults (override by exporting any of these before the script):

| Variable | Default URL | Endpoint |
| --- | --- | --- |
| `IDC_URL` | `http://127.0.0.1:19000` | 3zy-IDC |
| `PORTALD_URL` | `http://127.0.0.1:19001` | portal / portal-ui |
| `BILLINGD_URL` | `http://127.0.0.1:9101` | y-server-cashier |
| `CLIENTMGRD_URL` | `http://127.0.0.1:9103` | y-server-clientmgr |
| `LAYER3D_URL` | `http://127.0.0.1:19220` | y-server-resource-layer3 |
| `PATCHD_URL` | `http://127.0.0.1:19210` | y-client-netbar-user-patcher |
| `GUARDIAND_URL` | `http://127.0.0.1:19100` | y-client-netbar-user-guardian / y-client-netbar-user-ui |
| `CASHIERD_URL` | `http://127.0.0.1:19300` | y-client-cashier |

Example:

```bash
IDC_URL=http://10.0.0.8:19000 bash tests/3zy-IDC/e2e.sh
```

Other knobs:

- `SKIP_UNREACHABLE` (default `1`) - skip vs fail unreachable endpoints.
- `HTTP_TIMEOUT` (default `10`) - per-request curl timeout in seconds.
- `HEALTH_WAIT` (default `5`) - seconds `wait_health` waits for `/health`.
- `NETBAR_ENV_FILE` (default `<root>/.env`) - optional file with `KEY=VALUE`
  lines used as defaults. Values already set in the environment win over the
  file.

An optional `.env` at the repo root is loaded if present. Lines starting with
`#`, blank lines, optional `export ` prefixes and single/double quoted values
are supported. Environment variables always take precedence over `.env`, and
`.env` values only fill variables that are otherwise unset.

## Helper API in common.sh

- `wait_health <url> [timeout]` - poll `<url>/health` with sleep (no `timeout`
  command needed).
- `check_http <method> <url> [expected_code] [json_body]` - return `0` pass,
  `1` fail, `2` skipped. `expected_code` accepts a comma list such as
  `200,201`.
- `go_unit <module>` - `go test ./...` in `<root>/<module>`.
- `nb_pass` / `nb_fail` / `nb_skip` / `nb_summary` - unified output and exit
  status.

## Compatibility

`#!/usr/bin/env bash`; tested for Git Bash on Windows. The scripts rely only on
`bash`, `curl` (checked at startup) and standard coreutils; they do not use the
`timeout` command and do not require `jq` or `python`.
