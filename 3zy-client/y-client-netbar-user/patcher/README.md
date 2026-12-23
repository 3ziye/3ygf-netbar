# patcher (patchd)

## Purpose

A resident Go program deployed on client machines: it periodically (every hour by default) fetches IDC patch config through the store server `portald`; downloads the zip patches that are effective but not yet applied, verifies SHA-256 and extracts/applies them on demand; peers on the same subnet share patch zips over local HTTP P2P to reduce repeated requests to IDC / the store's uplink.

## Build and run

```bash
cd 3zy-client/y-client-netbar-user/patcher
go build -o bin/patchd.exe ./cmd/patchd

# Recommended: use a config file — patchd.json next to the exe (dist/client/patchd.exe + patchd.json)
./bin/patchd.exe

# Or point at another config file
./bin/patchd.exe -config /path/to/patchd.json
```

- `-config`: path to the JSON config file, defaulting to `patchd.json` next to the exe; a missing file means all defaults are used.
- `portal`: store server address; `patchd` only requests `/api/patches/config` and `/api/files/{zipID}` (in the current test environment this can point directly at IDC).
- `peers`: other client-machine nodes on the same subnet. Nodes exchange `patchID@hash` via `GET /api/ping`; on a hit the zip is downloaded from the peer.
- `data`: cache and extraction directory (`cache/` keeps zips for P2P sharing, `applied/<patchID>/` holds extracted results).
- `db` / `dsn`: SQLite state DB; can be switched to MySQL in production.
- `poll`: config fetch interval, default `1h`. Version comes from `3zy-client/y-client-netbar-user/patcher/VERSION` (embedded, `GET /health` → `version`).

## Interfaces

This node's HTTP server:

- `GET /health`: status + list of applied patches.
- `GET /api/ping`: P2P self-description, returning `patches: ["<patchID>@<hash>", ...]`.
- `GET /api/patch/{id}`: the patch zip cached by this node.

Upstream server / IDC interfaces:

- `GET /api/patches/config`: list of effective patches (ID/hash/zipID/effective_at/mode/enabled).
- `GET /api/files/{zipID}`: download a patch zip.

## Apply flow

1. Fetch patch config, skipping entries with `enabled=false`.
2. Skip if `IsApplied(id, hash)` already matches in SQLite (a changed hash for the same patch triggers reapplication).
3. Ping peers concurrently; on an `id@hash` hit prefer the zip from the peer; on failure or hash mismatch fall back to the portal.
4. Verify the whole package's SHA-256 → write to cache → extract into `applied/<patchID>/` (blocking zip path traversal) → record the apply time, patch code (`code`) and target directory.

## Verified (2026-12-07)

- IDC uploaded a 269-byte test patch zip (`effective_at=2026-12-07T00:00:00+08:00`, `enabled=true`); config delivery worked.
- Node A downloaded and applied it straight from the portal on start: `downloads_from.portal=1`, the `applied` record had the correct hash, and `config/settings.ini` and `docs/readme.txt` extracted successfully.
- Node B was given `-peers` pointing at A: `downloads_from.peer=1`, the same patch was applied via P2P, and the extracted content matched.

## TODO

统一待办见 [TODO.md](../../TODO.md)；模块 README 不再保留 TODO 区块（2026-12-17 起）。
