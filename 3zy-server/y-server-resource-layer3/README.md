# Server-side layer3 (y-server-resource-layer3)

## Purpose

The **game resource layer3 program** deployed on the local server of an internet cafe: it downloads the full game resource zip and launch config from IDC onto the store's server; multiple stores/nodes transfer chunks to each other over HTTP P2P to reduce IDC egress pressure; and it periodically reports each game's update status to IDC for the "IDC → layer3" page.

Three-tier positioning: IDC origin (tier 1) → `y-server-resource-layer3` store-server cache (tier 2, this program) → client `patcher` (tier 3; design in `docs/PATCH-SERVICE.md`).

## Build and run

```bash
cd 3zy-server/y-server-resource-layer3
go build -o bin/y-server-resource-layer3.exe ./cmd/layer3d

./bin/y-server-resource-layer3.exe   # 读取同目录 layer3d.json（或 -config <文件>）：addr/idc/server-id/secret/name/peers/data/chunk/poll/report/db/dsn
```

- `peers` (in `layer3d.json`; comma-separated string): addresses of other `y-server-resource-layer3` nodes. Nodes use `GET /api/ping` to discover which packages each fully owns, prefer chunks from a peer, and fall back to IDC on failure.
- `chunk`: suggested local chunk size (MB). When the IDC manifest supplies `chunk_size`, IDC takes precedence.
- `dsn`: MySQL DSN (takes precedence when non-empty); defaults to SQLite `data/layer3d.db` (`db`).
- `poll` / `report`: intervals (seconds) for fetching the game manifest and reporting progress.
- Version comes from `3zy-server/y-server-resource-layer3/VERSION` (embedded at build time, returned by `GET /health` as `version`).

## API

This node's HTTP service:

- `GET /health`: running status + all local game progress.
- `GET /api/ping`: P2P self-description, returning `packages: ["<gameID>@<hash>", ...]`.
- `GET /api/piece/{gameID}/{idx}?chunk=N`: slice chunk `idx` from this node's cached zip.
- `POST /api/retry`: reset `failed` progress to `pending` and trigger an immediate async poll. No body / `{}` retries all failed games; `{"game_id":"<id>"}` retries just that game. Returns `{"ok":true,"retried":N}`.

IDC APIs depended on:

- `POST /api/server/login`: server login to obtain a token.
- `GET /api/game-packages/config`: fetch the game package manifest (full zip hash/size/launch config).
- `GET /api/files/{id}`: HTTP Range chunked file download.
- `POST /api/server/game-progress`: report progress (`X-Server-Token`).

## Sync flow

1. Log in to IDC → fetch the game package manifest (including resource code `code`) → concurrently ping peers to build a `gameID@hash → peer` index.
2. For each package: skip if already installed with a matching hash; clear old resume state when the hash changes.
3. Download chunk by chunk (peer first, falling back to IDC Range), write to the `.part` file, and record completed chunks for resumability.
4. After writing, close `.part` → verify the whole-package SHA-256 → promote to `cache/<gameID>.zip` (also serving as a P2P source) → extract to `games/<safeID>/`.
5. Automatically find the first exe inside the zip (including one subdirectory level) and write `launch.json` (`exe`/`args`/`work_dir`).
6. Persist progress (status, percent, source `idc|peer`, chunk progress, errors, resource code `game_code`) to SQLite and periodically report it in batches to IDC.

## Verified (2026-12-07)

- Node A downloaded a 9.3MB game package from IDC, split into 3 chunks of 4MB, `chunk_done=3/3`, whole-package hash verification passed, extracted `Game.exe`, and generated `launch.json`.
- Node B was configured with `-peers` pointing to A; all 3 packages downloaded with `source=peer`, `downloads_from.peer=5`, and IDC `/api/server/game-progress` received all progress from server-01 / server-02.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
