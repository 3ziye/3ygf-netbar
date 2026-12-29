# testdata · 测试数据模拟工具

向各服务端 HTTP API 批量灌入带统一前缀的演示数据，用于联调、演示与压测准备。纯标准库实现，数据经服务端真实接口落库（等价于手工操作），产生的数据均带 `-<prefix>` 标识，便于整批识别与清理。

## 用法

```bash
go run ./tools/testdata                              # 全部端，每端 5 条
go run ./tools/testdata -target cashier -count 3
go run ./tools/testdata -target cashierd -count 20 -prefix demo
```

## 参数

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-target` | `all` | `all\|y-IDC\|cashierd\|clientmgrd\|plugind\|cashier` |
| `-count` | `5` | 每端生成的条目数（1~200） |
| `-prefix` | `test` | 数据标识前缀（账号/机位/资源编号均带此前缀） |
| `-y-IDC-url` | `http://127.0.0.1:21000` | IDC 服务（y-IDC）地址 |
| `-cashierd-url` | `http://127.0.0.1:22001` | 收银台服务端（cashierd）地址 |
| `-clientmgrd-url` | `http://127.0.0.1:22002` | 客户机管理（clientmgrd）地址 |
| `-plugind-url` | `http://127.0.0.1:22003` | 营销插件（plugind）地址 |
| `-cashier-url` | `http://127.0.0.1:24000` | 收银台（cashier）地址 |
| `-admin-user` / `-admin-pass` | `admin` / `admin123` | IDC 管理员账号 |

## 各端生成内容

| 端 | 数据 |
| --- | --- |
| `y-IDC` | 管理员登录 → 批量导入网页类演示资源（`launch_type=url`，无需实体文件，编号 `<PREFIX>-WEB-001…`） |
| `cashierd` | VIP 价格规则（2 元/小时）+ 会员 + 实名记录 + 上机会话（先下机清场，可重复执行） |
| `clientmgrd` | 心跳注册在线客户机 `<prefix>-PC-01…` |
| `cashier` | 实名核验 → 开卡（余额 50）→ 充值 100 赠 20 → 上机，完整收银闭环 |
| `plugind` | 广告位 `<prefix>-banner-01…`（桌面/登录/菜单三种投放位轮换） |

计费与收银端产生的会话保持「进行中」，方便演示机位计费、结账与呼叫流程；不再需要时对相应机位调用下机接口即可结清。
