# testdata · 测试数据模拟工具

向各服务端 HTTP API 批量灌入带统一前缀的演示数据，用于联调、演示与压测准备。纯标准库实现，数据经服务端真实接口落库（等价于手工操作），产生的数据均带 `-<prefix>` 标识，便于整批识别与清理。

## 用法

```bash
go run ./tools/testdata                              # 全部端，每端 5 条
go run ./tools/testdata -target y-client-cashier -count 3
go run ./tools/testdata -target y-server-cashier -count 20 -prefix demo
```

## 参数

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-target` | `all` | `all\|3zy-IDC\|y-server-cashier\|y-server-clientmgr\|y-server-plugin\|y-client-cashier` |
| `-count` | `5` | 每端生成的条目数（1~200） |
| `-prefix` | `test` | 数据标识前缀（账号/机位/资源编号均带此前缀） |
| `-3zy-IDC-url` | `http://127.0.0.1:19000` | IDC 服务（3zy-IDC）地址 |
| `-y-server-cashier-url` | `http://127.0.0.1:9101` | 收银台服务端（y-server-cashier）地址 |
| `-y-server-clientmgr-url` | `http://127.0.0.1:9103` | 客户机管理（y-server-clientmgr）地址 |
| `-y-server-plugin-url` | `http://127.0.0.1:9106` | 营销插件（y-server-plugin）地址 |
| `-y-client-cashier-url` | `http://127.0.0.1:19300` | 收银台（y-client-cashier）地址 |
| `-admin-user` / `-admin-pass` | `admin` / `admin123` | IDC 管理员账号 |

## 各端生成内容

| 端 | 数据 |
| --- | --- |
| `3zy-IDC` | 管理员登录 → 批量导入网页类演示资源（`launch_type=url`，无需实体文件，编号 `<PREFIX>-WEB-001…`） |
| `y-server-cashier` | VIP 价格规则（2 元/小时）+ 会员 + 实名记录 + 上机会话（先下机清场，可重复执行） |
| `y-server-clientmgr` | 心跳注册在线客户机 `<prefix>-PC-01…` |
| `y-client-cashier` | 实名核验 → 开卡（余额 50）→ 充值 100 赠 20 → 上机，完整收银闭环 |
| `y-server-plugin` | 广告位 `<prefix>-banner-01…`（桌面/登录/菜单三种投放位轮换） |

计费与收银端产生的会话保持「进行中」，方便演示机位计费、结账与呼叫流程；不再需要时对相应机位调用下机接口即可结清。
