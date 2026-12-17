# patcher (patchd)

## Purpose

A resident Go program deployed on client machines: it periodically (every hour by default) fetches IDC patch config through the store server `portald`; downloads the zip patches that are effective but not yet applied, verifies SHA-256 and extracts/applies them on demand; peers on the same subnet share patch zips over local HTTP P2P to reduce repeated requests to IDC / the store's uplink.

## Build and run

```bash
cd 3zy-client/patcher
go build -o ../output/patchd.exe ./cmd/patchd

# Recommended: use a config file — 3zy-client/output/patchd.json (auto-loaded when next to the exe)
../output/patchd.exe

# Or pass flags directly (explicit flags take priority over the config file)
../output/patchd.exe \
  -peer-addr :19210 \
  -portal http://127.0.0.1:19001 \
  -peers http://10.0.0.12:19210,http://10.0.0.13:19210 \
  -data data \
  -poll 1h
```

- `-config`: path to the JSON config file, defaulting to `patchd.json` next to the exe (config keys match the flag names; a missing file means all defaults are used).
- `-portal`: store server address; `patchd` only requests `/api/patches/config` and `/api/files/{zipID}` (in the current test environment this can point directly at IDC).
- `-peers`: other client-machine nodes on the same subnet. Nodes exchange `patchID@hash` via `GET /api/ping`; on a hit the zip is downloaded from the peer.
- `-data`: cache and extraction directory (`cache/` keeps zips for P2P sharing, `applied/<patchID>/` holds extracted results).
- `-db` / `-dsn`: SQLite state DB; can be switched to MySQL in production.
- `-poll`: config fetch interval, default `1h`.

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

- [ ] Verify the real chain proxied through `portald` (the current test points directly at IDC; the `portald` proxy endpoints are ready)
- [ ] Report apply results to IDC / portald (success rate, failure reasons, version distribution by patch `code`)
- [ ] Query / filter patch apply status by `code` and define local cleanup policy
- [ ] Make patch application transactional: roll back / clean up half-extracted directories on failure
- [ ] Scheduled application for future `effective_at` (wait rather than poll again when the time hasn't arrived)
- [ ] Patch execution hooks (run install.bat / registry changes / service restarts after apply)
- [ ] Differential patches (file/block diffs) to reduce full-zip traffic
- [ ] P2P chunking and resumable transfers (currently the whole zip is transferred)
- [ ] Report apply results to IDC / portald (success rate, failure reasons, version distribution)
- [ ] Patch signature verification (guard against tampered zips; currently only the hash is checked)
- [ ] Integrate with `guardiand`: notify the daemon to restart at a suitable time before applying patches that require a restart
