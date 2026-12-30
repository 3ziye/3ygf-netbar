# 示例部署拓扑（DEPLOYMENT-TOPOLOGIES）

按规模给出 4 套参考拓扑；选包、必改配置与安装顺序见 [DEPLOYMENT.md](DEPLOYMENT.md)，个人单机体验见 [LITE-MODE.md](LITE-MODE.md)，端口与防火墙见 [PORTS.md](PORTS.md)。

## 1. 单机轻量 / 个人多设备（1 台机器）

适合个人多设备、实验室与 5 分钟体验：IDC + 门户中心 + 计费/客户机/营销 + 守护服务全部在一台机器上，使用 SQLite，无需 MySQL/Docker/无盘。

```mermaid
flowchart LR
    HOST["个人主机 / 小型服务器<br/>IDC :21000 · portal-ui :22000<br/>cashierd :22001 · clientmgrd :22002 · plugind :22003<br/>c-guardian :23000 · cashier :24000（可选）"]
    DEVS["手机 / 平板 / 其他电脑<br/>浏览器访问管理后台或小程序"]
    HOST -->|"HTTP 局域网"| DEVS
```

启动：`bash scripts/start-lite.sh`（详见 [LITE-MODE.md](LITE-MODE.md)）。仅监听局域网所需端口，所有数据落在 `data/`。

## 2. 单门店标准拓扑（推荐起步）

```mermaid
flowchart LR
    IDC["IDC 机房（公网）<br/>y-IDC :21000<br/>资源/授权/更新包/更新通道"]
    SRV["门店服务器（内网）<br/>portal-ui :22000<br/>cashierd :22001 · clientmgrd :22002<br/>plugind :22003 · resource-layer3d :22004"]
    CASH["收银机<br/>cashier :24000 + cashier-ui"]
    CLI["顾客机 ×N<br/>c-guardian :23000 · c-patcher :23001 · c-ui"]
    IDC <-->|"资源与授权同步（出站长连接）"| SRV
    SRV <-->|"计费/会员/呼叫"| CASH
    SRV <-->|"菜单/心跳/指令/游戏分发"| CLI
```

- 只需门店服务器放行到 IDC `:21000` 的出站；IDC 不必能主动访问门店内网。
- 顾客机 `machine-id` 逐台唯一；`c-guardian.json` 的 `portal` 指向门店服务器 IP `:22000`。
- 升级顺序：IDC → 门店服务端 → 收银机 → 顾客机；版本一致性由 `make check-version` 保证。

## 3. 连锁多门店 + IDC 中继 P2P

```mermaid
flowchart TB
    IDC["IDC 中心机房 :21000<br/>资源库 / 授权 / 更新包 / P2P 中继"]
    S1["门店 A<br/>portal-ui :22000<br/>layer3d :22004 (peer-url)"]
    S2["门店 B<br/>portal-ui :22000<br/>layer3d :22004 (peer-url)"]
    S3["门店 C<br/>portal-ui :22000<br/>layer3d :22004 (peer-url)"]
    IDC <--> S1 & S2 & S3
    S1 -.->|"分块直连 / IDC 中继"| S2
    S2 -.->|"分块直连 / IDC 中继"| S3
```

- 每店 `server-id` 与 `server-secret` 在 IDC `server-secrets` 中登记；`resource-layer3d.json` 的 `peer-url` 必须填写其他门店可达的真实地址，否则中继代理 `/api/piece` 会 502。
- 分块来源优先级：直连 peers → IDC 中继 → IDC Range；实测与排障见 [THREE-LAYER-P2P.md](THREE-LAYER-P2P.md)。
- 生产建议将 IDC 数据库切到 MySQL，并按 [RUNBOOK.md](RUNBOOK.md) §2.1 定时任务快照备份。

## 4. 无盘门店（独立无盘服务器）

```mermaid
flowchart LR
    IDC["IDC :21000"] --> SRV["门店服务器 :22000–22004"]
    SRV <-->|"挂载前授权 /api/diskless/auth"| DSK["无盘服务器<br/>disklessd :22005<br/>iSCSI :3260 · ProxyDHCP :67 · TFTP :69"]
    DSK -->|"iPXE sanboot + iSCSI 差分盘"| CLI["无盘顾客机<br/>c-diskless :23002 · c-guardian :23000 · c-ui"]
    CLI <-->|"守护/菜单/心跳"| SRV
```

- `disklessd` 建议独立部署（PXE/iSCSI 与门店业务端口隔离），需要 UDP `67`/`69` 与 TCP `3260` 放行，Linux 下绑定特权端口需 root 或 `CAP_NET_BIND_SERVICE`。
- Windows 端不使用 Docker/WSL2（会与无盘驱动冲突），采用原生服务 + NSIS 安装器，见 [ADR-0003](ADR/0003-windows-native-services.md) 与 [deploy/windows/README.md](../deploy/windows/README.md)。
- 母盘制作、秒级还原与 QEMU 测试见 [DISKLESS-IMAGE.md](DISKLESS-IMAGE.md)、[DISKLESS-CONFIG.md](DISKLESS-CONFIG.md)。
