# Server-side layer3 (layer3d)

## Purpose

The **game resource layer3 program** deployed on the local server of an internet cafe: it downloads the full game resource zip and launch config from IDC onto the store's server; multiple stores/nodes transfer chunks to each other over HTTP P2P to reduce IDC egress pressure; and it periodically reports each game's update status to IDC for the "IDC → layer3" page.

Three-tier positioning: IDC origin (tier 1) → `layer3d` store-server cache (tier 2, this program) → client `gamed` / patcher (tier 3).

## Build and run

```bash
cd 3zy-server/layer3
go build -o bin/layer3d.exe ./cmd/layer3d

./bin/layer3d.exe \
  -addr :19220 \
  -idc http://127.0.0.1:19000 \
  -server-id server-01 \
  -secret netbar-secret \
  -name 门店A \
  -peers http://10.0.0.2:19220,http://10.0.0.3:19220 \
  -data data \
  -chunk 4
```

- `-peers`: addresses of other `layer3d` nodes. Nodes use `GET /api/ping` to discover which packages each fully owns, prefer chunks from a peer, and fall back to IDC on failure.
- `-chunk`: suggested local chunk size (MB). When the IDC manifest supplies `chunk_size`, IDC takes precedence.
- `-dsn`: MySQL DSN (takes precedence when non-empty); defaults to SQLite `data/layer3d.db`.
- `-poll` / `-report`: intervals for fetching the game manifest and reporting progress.

## API

This node's HTTP service:

- `GET /health`: running status + all local game progress.
- `GET /api/ping`: P2P self-description, returning `packages: ["<gameID>@<hash>", ...]`.
- `GET /api/piece/{gameID}/{idx}?chunk=N`: slice chunk `idx` from this node's cached zip.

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

- [ ] Share server ID/secret config with `portald` to avoid two programs logging in repeatedly under the same store identity
- [ ] Query/filter update progress by `game_code`; let the P2P chunk API locate chunks by code
- [ ] Chunk-level hashes (currently only whole-package SHA-256; a bad chunk requires re-downloading the whole package)
- [ ] Download rate limiting, disk-space estimation, and automatic cleanup of old version caches
- [ ] Concurrent multi-source P2P chunk fetching (currently one package is pinned to a single peer)
- [ ] IDC policies for "intranet peers only / no fallback to origin" and version canary releases
- [ ] Launch config support for multiple exes, runtime detection, and registry scripts
- [ ] Self-healing when resume records or `.part` files are corrupted
- [ ] IDC page showing node online status, last report time, and rate curves
