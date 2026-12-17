# ops Service

## Purpose

Merged from the former "gateway" and "monitoring" modules: a unified integration layer for off-the-shelf external devices (routers / NVRs), providing network policy and video retrieval capabilities internally.

## Tech

Go + MySQL; iKuai / RouterOS / OpenWrt APIs for rate limiting, binding, and access control; Hikvision / Dahua NVR RTSP for video retrieval and snapshots; MySQL stores only configuration and index metadata, never video.

## Responsibilities

- Multi-WAN, traffic shaping / load balancing, and failover.
- MAC/IP binding per machine, disconnect on arrears, and restore on rebind.
- Integration with billing: allow network on check-in, deny on check-out.
- Video storage and retrieval for the cashier area, entrances/exits, and the game floor.
- Locate the corresponding time window of footage when correlating with alerts.
- Configuration changes are written to MySQL and support rollback.

## Conventions

- Do not build our own routing kernel, traffic-control algorithms, video codecs, or storage service.
- Video is stored on the NVR, with retention configured per local requirements.
- Video access requires permission control and privacy protection.
- External device outages must raise alerts without affecting the main billing flow.

## Implemented

`go.mod` (module `netbar-ops`) + `cmd/opsd/main.go` + `internal/store/`. Listens on `:9106` by default; data goes to SQLite (`-db data/opsd.db`, transitional), pass `-dsn` to switch to MySQL. Tables: `devices` (device inventory, seeds gateway / NVR demo entries on first start), `network_events` (log of allow / deny actions).

Endpoints: `GET /health`, `GET /api/status` (aggregated gateway / NVR online status + device list), `POST /api/devices` (add / update a device), `POST /api/network` (check-in allow / check-out deny, action persisted; production writes the real result after integrating with the iKuai / ROS API).

## TODO

- [ ] Router selection (iKuai / ROS / OpenWrt) and API enablement
- [ ] Per-machine MAC/IP binding table
- [x] Persist check-in allow / check-out deny actions (POST /api/network allow/deny)
- [ ] Integrate with the real gateway API (iKuai / ROS)
- [ ] Rate-limiting and traffic-splitting policy templates
- [ ] Multi-WAN and failover
- [ ] NVR and camera placement (cashier, entrances/exits, game floor)
- [ ] RTSP streaming and video retrieval endpoints
- [ ] Clip snapshots and download
- [ ] Video retention period configuration
- [ ] Locate footage by alert event timestamp
- [ ] External device offline alerts
- [ ] Video access permissions and privacy protection
