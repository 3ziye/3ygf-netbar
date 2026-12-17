# game

## Purpose

Merged from the former "game update" and "game management" modules: manages game library metadata and downloads games from the central source, distributing them in three tiers to client machines. One service covers both "what games are available" and "how games get there".

## Tech

Go + MySQL; `games`, `game_categories`, `game_versions`, and `game_menu` store metadata, `update_manifest` stores versions and chunk manifests; HTTP Range chunked downloads with SHA-256 verification; P2P based on `github.com/anacrolix/torrent` or a simplified in-house tracker.

## Responsibilities

- Game ingestion: name, category, version, launch arguments, icon, dependency components.
- Publish / unpublish, menu ordering, featured flags, VIP visibility.
- Version release and rollback, with a policy for retaining old versions.
- Pull updates from the central source, generate / verify manifests, and incrementally distribute to client machines.
- Tracker records which chunks each client holds, so clients share chunks with each other.
- Rate limiting, priority, pre-caching of popular games, and resumable downloads.
- Provides the game menu and "version ready" status to portal.

## Conventions

- Client machines never access the central source directly.
- A failed checksum forces a re-download; incomplete files must never be loaded.
- Handles game content only: no client control and no billing.
- Confirm the corresponding version is fully downloaded before publishing.

## Implemented

`go.mod` (module `netbar-game`) + `cmd/gamed/main.go` + `internal/store/`. Listens on `:9104` by default; data goes to SQLite (`-db data/gamed.db`, transitional), pass `-dsn` to switch to MySQL. Tables: `games` (seeds demo League of Legends / Genshin Impact entries on first start), `game_versions` (version records: hash / size / source).

Endpoints: `GET /health`, `GET /api/games` (returns visible games by default, `?all=1` for all), `POST /api/games` (ingest / update), `POST /api/games/batch` (**batch-sync IDC game resources**, idempotent), `GET /api/games/versions?game_id=` (version list), `POST /api/launch` (launch validation: exists + visible + ready, otherwise 404 with reason).

**IDC integration**: after portal syncs IDC resources, it batch-pushes kind=game resources here; the game library and version records update automatically (idempotent per id + version). The client game whitelist currently still follows the menu delivered by portald bootstrap.

## TODO

- [x] `games` and `game_versions` table design (`game_categories`, `game_menu` pending)
- [x] Game ingestion / editing endpoint (POST /api/games upsert)
- [ ] Delete / unpublish endpoints (the `visible` field is already in place)
- [x] Launch validation (exists + visible + ready, 404 with reason)
- [ ] Category, tag, featured, and VIP visibility rules
- [ ] Version release and rollback
- [ ] Menu ordering and personalized grouping
- [ ] Fetch and verify manifests from the source
- [ ] File chunking and HTTP Range serving
- [ ] SHA-256 verification and re-download on failure
- [ ] P2P tracker (peer / chunk index)
- [ ] LAN peer sharing and rate-limiting policies
- [ ] Resumable downloads and incremental updates
- [ ] Pre-caching of popular games
- [x] Provide menu and ready status to portal (IDC → game library → bootstrap flow wired up)
- [ ] Usage stats (launch counts, popularity ranking)
