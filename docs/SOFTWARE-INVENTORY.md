# Internet Cafe Software Inventory (Organized by Purpose)

> Note: The current directory is empty. This document is a **general reference list** of common software found in internet cafes (net cafes / esports arenas / esports hotels) and what they do; it does not imply that any of them are installed on this machine.

## 1. Core Operations: Billing, Checkout, and Membership (Essential)

| Category | Purpose | Common Products |
| --- | --- | --- |
| Billing management | Session start/end timing and charges, member top-ups, machine switching and idle sessions, time-slot pricing, reports | Pubwin (万象网管), Longguanjia (龙管家), Duduniu (嘟嘟牛), Yaoqianshu (摇钱树), Panda Shopkeeper (熊猫掌柜), Billing Master (计费大师) |
| Checkout & payment | Card issuance and checkout, WeChat / Alipay / face-scan payments, refunds and reconciliation | Usually integrated into the billing system (Pubwin, Duduniu, etc.) or via external payment plugins |
| Membership marketing | Top-up bonuses, discounts, event lotteries, membership tiers, push notifications | Built-in marketing modules of billing systems, Shunwang Net Cafe Manager (顺网网吧管家), Star Media (星传媒) |
| Operations assistance | Cashier protection, fare-evasion monitoring, convenience store, call-staff, voice announcements, data dashboards | Shunwang Net Cafe Manager / X Manager, Net Cafe Star (网吧之星) |

## 2. System Deployment and Content Distribution (Server + Clients)

| Category | Purpose | Common Products |
| --- | --- | --- |
| Diskless / virtual disk systems | Diskless client boot, unified imaging and centralized management, PXE network boot | Wangwei Master (网维大师), Cloud Update (云更新), Yileyoo (易乐游), Ruichi Diskless / Ruichi CGO (锐起无盘/锐起 CGO), Xinyou (信佑), Xunshan (迅闪) |
| Game & resource updates | Layer 3, incremental distribution, download-and-play for popular games, game menus | Built-in update modules of Wangwei Master, Cloud Update, Yileyoo |
| Hardware PnP / driver management | Automatic detection and deployment of NIC, GPU, and motherboard drivers | Built-in PnP modules of Wangwei Master, Cloud Update, etc. |
| Restore & protection | Client reboot-to-restore, defense against viruses and trojans, protection of system images | Built-in dynamic restore of diskless systems; restore cards/software such as Deep Freeze (冰点还原) and Little Sentinel (小哨兵) |
| Desktop & personal disks | Customized client desktops, personal save disks for members | Companion components of diskless systems |

## 3. Compliance and Security Auditing (Strictly Regulated)

| Category | Purpose | Common Products |
| --- | --- | --- |
| Real-name registration / internet access auditing | Real-name card issuance with ID, retention of access records, identity verification | Audit systems designated by local public security / culture & tourism authorities, e.g., Jingwang Pioneer (净网先锋), Filter King (过滤王), Wenlutong (文旅通) |
| Cloud billing auditing | Billing data integration with regulatory platforms | Cloud billing audit (Lingwo / 领沃), etc. |
| Content & URL filtering | Blocking undesirable websites, keyword filtering, internet behavior management | Built into audit systems, or internet behavior management gateways |
| Endpoint security | Antivirus, anti-ARP attacks, defense against cheating/hacks, system hardening | Security centers of diskless systems (e.g., Cloud Update's eight security features), antivirus software |

## 4. Network and Infrastructure

| Category | Purpose | Common Products / Solutions |
| --- | --- | --- |
| Routing & traffic control | Internet egress, bandwidth throttling and load balancing, multi-ISP access, failover | iKuai (爱快), RouterOS (ROS), Panabit, OpenWrt |
| Switching & networking | 10GbE backbone, VLAN isolation (guest network / management network / surveillance network) | Switch firmware / network management platforms (mostly hardware) |
| Security surveillance | Camera recording, checkout-area monitoring, NVR storage | Hikvision / Dahua NVRs and management platforms |
| Remote operations | Remote desktop, batch deployment, wake-on-LAN, hardware monitoring | ToDesk, Sunflower (向日葵), built-in monitoring of diskless systems |

## 5. Customer-Facing Client Software

- **Browsers**: Chrome / Edge, etc.
- **Input methods**: Sogou, Microsoft Pinyin, etc.
- **Communication & social**: QQ, WeChat (web / client)
- **Office**: WPS / Office, PDF readers
- **Media & entertainment**: Video players, music software, live-streaming platforms
- **Gaming platforms**: WeGame, Steam, and the various games in the net-maintenance menu
- **Utilities**: Archiving, downloading, screenshot/screen recording, etc. (usually distributed uniformly via the game menu / desktop)

## 6. Ancillary Value-Added Services (Common in Net Cafes / Esports Hotels)

- Esports hotel management, room and access-control integration
- QR-code ordering, beverage/merchandise retail, bar checkout
- Self-service kiosks, member mini-programs
- Integration with platforms for companion play, live streaming, and esports events (e.g., Shunwang Star Media)

## 7. Typical Deployment Structure

```
Checkout counter: billing/checkout client + payment plugin + audit frontend
Server: billing service + diskless/game update server + routing & traffic control + surveillance NVR
Clients: diskless boot -> billing client lock screen -> game menu/desktop -> customer applications
```

## 8. Selection Tips

- Large chains / esports arenas: Pubwin, Longguanjia + Wangwei Master / Cloud Update, emphasizing stability and centralized control.
- Small and medium internet cafes: Duduniu, Yaoqianshu, etc., emphasizing cost-effectiveness and ease of use.
- Compliance first: confirm the real-name audit system designated by local public security / culture & tourism authorities; log retention is not optional.
- Compatibility: the degree of integration between the billing system and the diskless system (e.g., Pubwin + Wangwei Master) affects maintenance costs.

## 9. Technology Choices (Finalized)

- Overall: both desktop clients and the server are primarily built with **Go**; the client's rich UI uses **Ebitengine** (a Go game engine, chosen on 2026-12-04 to replace Godot: single-file exe, no extra engine runtime, same stack as the daemon services); data uses **MySQL** only, with no other databases such as Redis/MongoDB/ES; game updates (three-tier distribution / P2P) use **Go**; the diskless system uses **C++**; gateways, surveillance, and auditing use mature off-the-shelf products with integration.

### 9.1 Client: How the Ebitengine UI and Go Daemon Services Work Together

- **Finalized approach**: the Ebitengine UI and the Go daemon services are two separate processes communicating over HTTP/JSON on `127.0.0.1` (2-second timeout + token authentication). The UI handles the full-screen display, animations, and game menu; the daemon services handle heartbeats, billing state, process protection, and remote commands. Even if the UI is closed, the daemon can still lock or log off the machine, making fare-evasion prevention more reliable.
- Historical approaches (abandoned): a standalone Godot UI process (requires 1.28 GB export templates and an extra engine runtime) and GDExtension mixed-language builds (complex cgo, signing, and crash isolation) were evaluated; the pure-Go Ebitengine approach avoids these issues.
- UI logic is written with Ebitengine and compiled into a single Windows exe; kage shaders / particles are used for visual effects; a full-screen kiosk serves as the lock screen; text rendering needs a bundled Chinese font (text/v2).
- Note: Ebitengine is not a traditional UI framework either; form-heavy admin screens are less efficient than Web/Qt. The admin backend is still recommended to use Go HTTP + front-end pages.

### 9.2 Server: Go

- Modules: billing, members and products, reports, update scheduling / tracker, device management, audit integration.
- Machine assignment uses the MySQL transaction `SELECT ... FOR UPDATE` to guarantee atomicity; periodic billing uses a Go ticker + transactions.
- **Alternatives to Redis**:
  - Machine / online status: a MySQL table stores `status` + `last_heartbeat`, with an in-process Go `sync.Map` as a short-term cache that is flushed periodically.
  - Real-time push: maintain a WebSocket connection pool (hub) within the Go process; no cross-node broadcasting.
  - Cross-service events: a MySQL event table + polling (or `GET_LOCK`) replaces a message queue; simplest for single-node deployment.
  - Session tokens: in-process Go memory or a MySQL table.
- Single-node first; for future multi-node setups, use direct gRPC or a MySQL event table, without introducing Redis.

### 9.3 Data: MySQL Only

- Core tables: `members`, `machines`, `sessions` (session records), `transactions` (top-ups and spending), `billing_rules`, `products/orders`, `audit_logs`, `update_manifest`, `events`.
- Standardize on `utf8mb4` + InnoDB; high-frequency status tables may use the MySQL `MEMORY` engine (still MySQL).
- Backups via mysqldump / scheduled snapshots; reports are generated directly with SQL + Go, without introducing ES/BI.

### 9.4 Game Updates: Go Three-Tier Distribution + P2P

- Three tiers: central server → regional cache nodes → clients; clients pull from LAN peers first.
- Chunked downloads via HTTP Range + SHA-256 manifest verification, supporting resumable and incremental updates.
- P2P: a Go tracker records chunk holders, and each client is both a downloader and an uploader; either build on `github.com/anacrolix/torrent` for the mature BitTorrent protocol, or implement a simplified version in-house (tracker + HTTP chunk exchange).
- Rate limiting, prioritization, and pre-caching of popular games; update status is written to MySQL.

### 9.5 Diskless System: C++

- Scope: PXE/iPXE boot, DHCP/TFTP services, iSCSI target, image management (VHD/VMDK/differencing disks), write-back caching and scheduling, and client virtual-disk drivers/daemons.
- A Windows virtual-disk driver requires WDK development + EV code signing; if not developing a driver in-house, build a C++ management and scheduling layer on top of an open-source iSCSI target (TGT/LIO/TiSCSI).
- Shares machine status with the Go billing system via local HTTP/gRPC or MySQL: images verify with billing before booting.

### 9.6 Gateway / Surveillance / Auditing: Integration of Mature Solutions

- Gateway traffic control: iKuai / ROS / OpenWrt, with Go services calling APIs for rate limiting and MAC binding.
- Surveillance: Hikvision / Dahua NVR + RTSP, with Go-side integration for recording search and snapshots.
- Real-name auditing: use the system designated by local public security / culture & tourism authorities; Go billing calls its API on session start/end to report, and logs are kept in MySQL.

### 9.7 Risks and Trade-offs

- The diskless driver has the longest development cycle; it is recommended to first complete the loop of "local disk + Go billing + Ebitengine client", then integrate diskless.
- When Ebitengine handles the lock screen, tamper resistance depends on the Go service and system privileges, not on the UI alone.
- Not using Redis limits horizontal scaling across multiple nodes; a single store / single node is fully sufficient.
