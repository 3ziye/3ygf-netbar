# y-server/disklessd（无盘服务 disklessd）

## 定位

独立的**无盘服务器**程序（部署到与门店服务器分离的机器，可同机联调）：母盘只读共享、每顾客机独立差分回写、秒级还原、挂载前机位授权，并提供完整网络启动链路。Go 实现，替代原 `y-server/disklessd` 的 C++ 骨架（骨架仅有授权校验，未实现存储）。

- 服务端 iSCSI target（默认 `:3260`）：把每台顾客机的会话差分盘作为 iSCSI LUN 暴露，initiator 名称解析为机位。
- PXE/iPXE 引导（ProxyDHCP `:67` + TFTP `:69` + HTTP `/boot/script`）：只响应 PXE/iPXE 客户端，不分配 IP；下发 iPXE 固件与逐机位的 `sanboot` 引导脚本。
- 顾客机侧守护程序（`y-client/nbclient/c-diskless`）提供本机 iSCSI 虚拟盘与 HTTP 块代理；本模块不实现操作系统内核驱动。

## 存储模型

- **母盘**：`data/images/<name>.img` 原始镜像文件，只读共享，按固定分块（默认 4MB）被机位按需读取。
- **差分盘**：每台顾客机一个 `data/sessions/<sid>/` 目录，`meta.json` 记录机位/母盘/脏块清单，`<idx>.bin` 是该机位写过的块。读请求优先命中差分块，未命中回落母盘。
- **秒级还原**：清空某会话的差分块即可，母盘不动。
- **重启恢复**：服务重启后自动扫描会话目录重建索引，机位状态不丢。

## 无盘启动链路

```
顾客机 UEFI/BIOS(PXE)
   │ DHCP DISCOVER/REQUEST（广播）
   ▼
disklessd ProxyDHCP :67 ──► 固件（BIOS: undionly.kpxe / UEFI: ipxe.efi）
   │                         iPXE 再次 DHCP：返回 http://<主机>:<http>/boot/script?mac=&uuid=&arch=
   ▼
TFTP :69（仅提供配置的两个固件文件，支持 blksize/tsize/timeout）
   │
   ▼
HTTP /boot/script ──► #!ipxe 脚本：set initiator-iqn <prefix><机位>
   │                    set username/password（若配置 CHAP）
   │                    sanboot iscsi:<serverIP>::<port>:0:<IQN>
   ▼
iSCSI target :3260（common/go/iscsi）──► 机位会话差分盘（sessionBackend）
```

- 机位解析：优先 `iscsi-initiator-prefix`（默认 `iqn.2024-01.netbar:`）去掉前缀后的部分；否则取最后一个 `:` 之后；非法字符替换为 `-`，最长 64，作为 `machine_id` 走 `MountSession`。
- HTTP 脚本机位：`?machine_id=` 显式指定 > `boot-dir/machines.json` 的 MAC→机位映射 > `boot-machine-prefix`（默认 `PXE-`）+ 去分隔符大写 MAC；可用 `scripts/fetch-ipxe.sh` 下载固件到 `boot-dir`。
- 端点：`GET /boot/script?mac=&uuid=&arch=&machine_id=` 返回 `#!ipxe` 脚本；`GET /boot/{file}` 仅提供 `boot-bios-file`/`boot-efi-file`。

## 构建与运行

```bash
cd y-server/disklessd
go build -o bin/disklessd.exe ./cmd/disklessd

./bin/disklessd.exe   # 读取同目录 disklessd.json，或 -config <文件>
```

配置键（`disklessd.json`，未知键会报错）：

- HTTP：`addr`（默认 `:22005`）。
- 授权/存储：`portal`（portal-ui 地址，挂载会话前调用 `POST /api/diskless/auth?machine_id=` 校验机位授权并取分组 `disk_image`）、`data`（`data`）、`chunk`（4，单位 MB）、`strict-auth`（默认 `true`，portal 不可达时拒绝挂载）。
- iSCSI：`iscsi-addr`（`:3260`，置空关闭）、`iscsi-iqn`（`iqn.2024-01.netbar:diskless`）、`iscsi-initiator-prefix`（`iqn.2024-01.netbar:`）、`iscsi-image`（空=按授权/默认母盘）、`iscsi-chap-user`/`iscsi-chap-secret`（空=不认证）。
- 引导：`pxe-addr`（`:67`，置空关闭）、`tftp-addr`（`:69`，置空关闭）、`boot-dir`（`data/boot`）、`boot-http`（空=自动 `http://<serverIP>:<addr端口>`）、`boot-bios-file`（`undionly.kpxe`）、`boot-efi-file`（`ipxe.efi`）、`boot-machine-prefix`（`PXE-`）。

- 无数据库：母盘与会话状态全部落在 `data` 目录的文件里。版本见 `VERSION`（`/health` 的 `version`）。
- 无盘启动在 Windows 下可直接运行（UDP 67/69 与 TCP 3260 通常可绑定）；Linux 绑定 67/69 需 root 或 `setcap cap_net_bind_service=+ep`。

## API

- `GET /health`：运行状态 + 母盘/会话数量 + `iscsi`（enabled/addr/iqn）+ `boot`（pxe_addr/tftp_addr/http）。
- `GET /api/status`：母盘与会话全量概要（同上扩展信息）。
- 母盘管理：
  - `GET /api/images`：列表（名称/大小/分块数）。
  - `POST /api/images`：`{"name":"win11-lab","size_gb":64}` 建空白稀疏母盘；或 `{"name":"...","source":"D:\\img\\win11.img"}` 从本机文件导入。
  - `DELETE /api/images/{name}`：删除（有机位在使用时拒绝）。
  - `GET /api/image/{name}/chunk/{idx}`：母盘只读直读（更新代理/超级客户端用）。
- 会话（机位挂载 / 差分回写）：
  - `POST /api/session`：`{"machine_id":"PC-01","image":""}` → 授权校验 → 选母盘（请求指定 > 分组 disk_image > 首个母盘）→ 建/复用会话，返回 `session.id` 与分块大小。
  - `GET /api/session/{sid}/chunk/{idx}`：读块（差分优先，回落母盘）。
  - `POST /api/session/{sid}/chunk/{idx}`：写块（原始字节体），落为差分块。
  - `POST /api/session/{sid}/reset`：秒级还原（清差分块）。
  - `DELETE /api/session/{sid}`：解除挂载。
  - `GET /api/sessions`：会话列表（机位/镜像/脏块数/回写量）。
- 引导：`GET /boot/script`、`GET /boot/{file}`（见上）。

## 约定

- 授权链路与其他模块一致：disklessd → portal-ui → （演示版只校验格式与分组；生产接计费/授权体系，`PORTAL-AUTH` 等增强见 `docs/DISKLESS.md` P3）。
- 网关、监控、审计不属于本模块。
- 部署：独立机器上运行，`-portal` 指向门店服务器（或中心）地址；门店服务器侧在 portal-ui 里通过 `disklessd` 端点探活（默认 `http://<无盘机>:22005/health`，支持环境变量覆盖）。防火墙需放行 TCP 22005、TCP 3260、UDP 67/69（仅在需要 PXE/iPXE 时）。
- 顾客机必须与 ProxyDHCP 处于同一广播域（或由 DHCP relay 转发 giaddr）；真实 PXE 启动还需在 `boot-dir` 放置固件并准备可引导母盘。macOS 无原生 iSCSI 发起端，需第三方客户端，详见 `docs/DISKLESS-CONFIG.md`。

## TODO

统一待办见 [TODO.md](../../TODO.md)；现状盘点、差距分析与分阶段规划见 [`docs/DISKLESS.md`](../../docs/DISKLESS.md)；配置与部署实践（含 Windows/Linux/macOS 支持说明）见 [`docs/DISKLESS-CONFIG.md`](../../docs/DISKLESS-CONFIG.md)；母盘镜像制作流程（Windows/Ubuntu 24.04/OpenWrt 母盘、`scripts/build-windows-image.ps1` 与 `scripts/fetch-base-image.sh`、macOS 不支持说明）见 [`docs/DISKLESS-IMAGE.md`](../../docs/DISKLESS-IMAGE.md)；QEMU 虚拟机测试（`tests/disklessd/vm-test.sh`、`cmd/vmprobe` 引导探针、真实母盘与 PXE 操作及排查）见 [`docs/DISKLESS-VM-TEST.md`](../../docs/DISKLESS-VM-TEST.md)。
