# y-server-plugin（补丁与营销服务）

`y-server-plugin` 是 v0.2.0 新增的独立服务端模块，负责补丁配置下发代理与网吧客户端广告位/营销内容维护。

## 定位

- **补丁通道**：为客户端补丁通道提供与 `portal /api/patches/config` 同源的补丁配置镜像。
- **营销汇总**：维护客户端广告位（桌面壁纸、登录弹窗、游戏菜单横幅等）的投放状态，供 IDC「营销」模块汇总展示。
- **不参与 portal 四块核心汇总**：portal 汇总 `y-server-cashier`、`y-server-clientmgr`、`y-server-diskless`、`y-server-resource-layer3`，补丁服务单独由 IDC 营销模块消费。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查与版本号 |
| GET | `/api/patches/config` | 代理 `portal /api/patches/config` 补丁配置 |
| GET | `/api/marketing/overview` | 广告位总数、启用数与明细 |
| POST | `/api/marketing/ad-slots` | 新增或更新广告位（`id` 必填） |

## 配置

`y-server-plugin.json`（默认取程序同目录或当前目录，`-config` 可覆盖）：

```json
{
  "addr": ":9106",
  "portal": "http://127.0.0.1:19001",
  "ad_slots": [
    { "id": "desktop-wallpaper", "name": "桌面壁纸", "placement": "client_desktop", "content": "", "status": "idle" }
  ]
}
```

## 构建与运行

```bash
go build -o bin/y-server-plugin.exe ./cmd/plugind
./bin/y-server-plugin.exe
curl -s --noproxy '*' http://127.0.0.1:9106/health
```
