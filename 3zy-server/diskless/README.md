# 无盘系统

## 作用

顾客机无硬盘启动、系统镜像集中管理与秒级还原。

## 技术

C++ 实现 PXE/iPXE 引导、DHCP/TFTP、iSCSI Target、VHD/VMDK 母盘与差分回写、回写缓存与多级队列调度。Windows 虚拟磁盘驱动需要 WDK 开发 + EV 代码签名。

## 职责

- 母盘只读共享，每台顾客机独立差分回写盘（优先 NVMe / 内存）。
- 网卡显卡 PNP、镜像版本管理、顾客机分组与秒级还原。
- 启动前通过本地 HTTP/JSON 调用 `portald/api/diskless/auth` 校验机位授权，未授权不派发镜像。

## 约定

- 顾客机侧驱动与守护程序由客户端程序提供（本机为服务端部分）。
- 网关、监控、审计不属于本模块。
- 建议最后实施：先跑通有盘 + 计费闭环。
- 如果不自研驱动，可基于开源 iSCSI Target（TGT/LIO/TiSCSI）做 C++ 管理与调度层。

## 已实现

`CMakeLists.txt` + `src/main.cpp`：C++17 骨架，启动前反向调用portal `POST /api/diskless/auth?machine_id=` 校验机位授权，未授权或主界面不可达则拒绝挂载。默认连接 `http://127.0.0.1:19001`，可传参数覆盖。本机无 g++（只有 cmake），未编译验证。正式版需补 PXE/iPXE 引导、iSCSI Target、母盘与差分回写、虚拟磁盘驱动（WDK + EV 签名）。

## TODO

- [ ] 技术选型：自研驱动 or 基于开源 iSCSI Target
- [ ] DHCP / TFTP / iPXE 引导配置（BIOS + UEFI）
- [ ] iSCSI Target、CHAP、IQN 规划
- [ ] 母盘制作（sysprep、驱动、关闭休眠与自动更新）
- [ ] 差分回写盘与 NVMe / 内存缓存
- [ ] 镜像版本管理、分组、秒级还原
- [ ] 网卡显卡 PNP 驱动库
- [ ] 启动前机位授权校验
- [ ] 200 台并发启动压测（回写 IOPS、万兆上行）
- [ ] 自研驱动的 EV 签名
