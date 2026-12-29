# IDC 端 Docker 部署（Docker Compose）

本文说明如何用 Docker 部署 **IDC 中心机房（`y-IDC`）**：持久化存储与监听端口通过卷和端口映射保留，镜像由 GitHub Actions 自动构建并发布到 GitHub Packages（GHCR）。门店服务端、顾客机与收银端仍按 [DEPLOYMENT.md](../docs/DEPLOYMENT.md) 使用绿色归档或安装包部署。

## 1. 镜像与发布方式

| 项目 | 值 |
| --- | --- |
| 镜像仓库 | `ghcr.io/3ziye/3ygf-netbar/idc` |
| 版本标签 | `0.5.0`、`latest`（main 分支最新） |
| 支持架构 | `linux/amd64`、`linux/arm64` |
| 构建文件 | `docker/Dockerfile.idc`（构建上下文为仓库根目录） |
| 发布工作流 | `../.github/workflows/docker.yml` |

工作流在推送 `main`、`v*` 标签或手动触发时，构建多架构镜像并推送到 GHCR；推送 `v*` 标签时会同时打上版本号与标签名（如 `0.5.0`、`v0.5.0`）。镜像内已内嵌与锁定依赖一致构建的 IDC 管理后台前端，无需运行时安装 Node.js。

若仓库包为私有，先登录 GitHub Container Registry（需要含 `read:packages` 权限的 Personal Access Token）：

```bash
echo "$GITHUB_TOKEN" | docker login ghcr.io -u <GitHub用户名> --password-stdin
```

## 2. 快速启动（docker compose）

在 `docker/` 目录下执行：

```bash
cd docker
docker compose up -d
docker compose ps
docker compose logs -f idc
```

也可在仓库根目录用 `docker compose -f docker/docker-compose.yml up -d` 启动；`build.context` 指向仓库根目录，`.dockerignore` 必须保留在仓库根目录（Docker 只读取构建上下文根目录的忽略文件）。

启动后访问 `http://127.0.0.1:21000/`（默认账号 `admin / admin123`，**生产必须修改**）；健康检查地址为 `http://127.0.0.1:21000/health`。

`docker/docker-compose.yml` 的关键配置：

- **存储挂载**：命名卷 `idc-data:/data`，容器内 `/data` 保存 `files/`（上传的游戏与更新包）、`idcd.db`（SQLite 数据库）、`kv.json` 等全部运行数据；容器重建或镜像升级不会丢失数据。
- **监听端口**：`${NETBAR_IDC_PORT:-21000}:21000`，默认把宿主机 `21000` 映射到容器 `21000`；改宿主机端口只需在 `.env` 中设置 `NETBAR_IDC_PORT`（例如 `21000` 被占用时设为 `22100`）。
- **权限**：容器以非 root 用户（UID `10001`）运行；命名卷由 Docker 初始化为可写。使用宿主机目录绑定时，需先执行 `chown -R 10001:10001 ./idc-data`（或按需在 compose 中覆盖 `user`）。

## 3. 自定义存储与端口

### 3.1 绑定到宿主机目录

将 `docker-compose.yml` 的 `volumes` 改为绑定挂载，便于直接备份与迁移：

```yaml
    volumes:
      - ./idc-data:/data
```

```bash
mkdir -p idc-data && chown -R 10001:10001 idc-data
docker compose up -d
```

### 3.2 修改监听地址与端口

常规情况只需改宿主机映射端口：

```bash
# .env
NETBAR_IDC_PORT=22100
```

若需要修改**容器内**监听端口，同时调整 `NETBAR_IDC_ADDR`、端口映射与健康检查地址（保持三处一致）：

```yaml
    environment:
      NETBAR_IDC_ADDR: ":22100"
    ports:
      - "22100:22100"
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:22100/health"]
```

默认端口与端口规划规则见 [PORTS.md](../docs/PORTS.md)。

## 4. 环境变量与配置文件

容器启动时读取环境变量作为配置默认值；如需完整自定义，可挂载自己的 `y-IDC.json` 到 `/app/y-IDC.json`，JSON 中出现的键会覆盖对应环境变量，未出现的键沿用环境变量。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `NETBAR_IDC_ADDR` | `:21000` | IDC 容器内监听地址与端口 |
| `NETBAR_DATA_DIR` | `/data` | 资源文件根目录（应指向挂载卷） |
| `NETBAR_DB_PATH` | `<NETBAR_DATA_DIR>/idcd.db` | SQLite 数据库路径；未显式设置时自动位于数据目录下 |
| `NETBAR_ADMIN_USER` | `admin` | 管理后台账号 |
| `NETBAR_ADMIN_PASS` | `admin123` | 管理后台口令，生产必须替换 |
| `NETBAR_SERVER_SECRETS` | 空 | 门店授权密钥列表，格式 `server_id:secret,...` |
| `NETBAR_MYSQL_DSN` | 空 | 设置后切换 MySQL，例如 `user:pass@tcp(mysql:3306)/netbar?charset=utf8mb4&parseTime=true` |
| `NETBAR_WECHAT_APPID` / `NETBAR_WECHAT_SECRET` | 空 | 微信小程序扫码登录配置 |
| `TZ` | `Asia/Shanghai` | 容器时区 |

配置优先级：`-config <路径>` > 挂载的 `/app/y-IDC.json` > 环境变量 > 程序内建默认值。建议在 `.env` 中设置敏感变量（`docker compose` 自动读取同目录 `.env`），不要写死在 `docker-compose.yml` 中：

```dotenv
NETBAR_VERSION=0.5.0
NETBAR_IDC_PORT=21000
NETBAR_ADMIN_PASS=改成强口令
NETBAR_SERVER_SECRETS=portal-01:改成强密钥,layer3-01:改成强密钥
```

## 5. 从源码构建

使用仓库自带的 `docker/Dockerfile.idc`（前端 `npm ci && npm run build` → Go 编译 → Alpine 运行时）：

```bash
docker compose up -d --build
# 或仅构建镜像
docker build -f docker/Dockerfile.idc -t netbar/idc:local .
```

构建需要联网安装 npm 与 Go 依赖；在工作流中通过 `FROM --platform=$BUILDPLATFORM` 与 `GOOS`/`GOARCH` 原生交叉编译 `linux/amd64`、`linux/arm64`，无需 QEMU 模拟。

## 6. 与门店端对接

Docker 中的 IDC 与绿色安装的 IDC 行为一致：门店 `portal-ui.json` 与 `resource-layer3d.json` 的 `idc` 填 `http://<Docker宿主机IP>:<NETBAR_IDC_PORT>`，并在 IDC 后台为对应 `server-id` 签发授权。详细步骤见 [DEPLOYMENT.md](../docs/DEPLOYMENT.md) 与 [RUNNING.md](../docs/RUNNING.md)。若 IDC 使用外部 MySQL，需保证容器网络可访问数据库地址（`3306`）。

## 7. 升级、备份与回滚

```bash
# 1) 备份数据卷（升级前建议执行）
docker run --rm -v netbar_idc-data:/data -v "$PWD":/backup alpine \
  tar -czf /backup/idc-data-backup.tgz -C /data .

# 2) 切换到目标版本（.env 中修改 NETBAR_VERSION）并拉取
echo "NETBAR_VERSION=0.5.0" >> .env
docker compose pull
docker compose up -d

# 3) 如需回滚：把 NETBAR_VERSION 改回旧版本后重复 pull + up -d，数据卷保持不变
```

容器只负责程序，数据全部在 `/data` 卷中，因此升级与回滚不会改动业务数据。`docker-compose.yml` 顶层 `name: netbar` 固定了命名卷 `netbar_idc-data`；若使用 §3.1 的绑定挂载，直接备份宿主机 `./idc-data` 即可。

## 8. 常见问题

- **默认口令警告**：启动日志出现 `管理后台仍在使用默认口令 admin123` 时，按上文设置 `NETBAR_ADMIN_PASS` 并 `docker compose up -d` 重建容器。
- **绑定目录权限不足**：宿主机目录属主不是 UID `10001` 时 IDC 无法写入 `/data`，执行 `chown -R 10001:10001 ./idc-data`。
- **端口被占用**：修改 `.env` 的 `NETBAR_IDC_PORT`；若端口在容器中也要变更，按 §3.2 同步调整 `NETBAR_IDC_ADDR` 与健康检查。
- **健康检查失败**：`docker compose logs --tail=100 idc` 查看启动日志；确认 `NETBAR_IDC_ADDR` 与 `healthcheck` 中端口一致，且未被自定义 `y-IDC.json` 覆盖。

## 9. 门店服务端 Linux 容器部署

`docker/Dockerfile.server` 构建单镜像，内含 `portal-ui`、`cashierd`、`clientmgrd`、`plugind`、`resource-layer3d` 五个静态二进制，由 `APP_MODULE` 选择入口；`docker/docker-compose.server.yml` 编排五个服务并共享命名卷 `netbar-server_server-data`（`/data/<模块>/` 各自保存 JSON 与数据库）。

```bash
cd docker
docker compose -f docker-compose.server.yml up -d --build
docker compose -f docker-compose.server.yml ps
```

- 端口映射：`NETBAR_PORTAL_PORT`（22000）、`NETBAR_CASHIERD_PORT`（22001）、`NETBAR_CLIENTMGRD_PORT`（22002）、`NETBAR_PLUGIND_PORT`（22003）、`NETBAR_LAYER3D_PORT`（22004），在 `.env` 中可覆盖。
- 首次启动自动把 `/app/conf/<模块>.json` 复制到 `/data/<模块>/<模块>.json`；修改配置后重启对应容器即可生效。
- `portal-ui.json` 的 `idc`、`server-id`、`server-secret` 须与 IDC 一致；`NETBAR_DISKLESSD_URL` 可指向无盘服务器地址。
- **无盘 `disklessd` 不容器化**：它需要 iSCSI `:3260`、ProxyDHCP `:67`、TFTP `:69` 与母盘直通，建议按 `docs/DEPLOYMENT.md` 在宿主机运行。
- **Windows 端不做容器化**：见 [deploy/windows/README.md](../deploy/windows/README.md)，使用原生服务 + NSIS 安装包；批量编排见 [deploy/ansible/README.md](../deploy/ansible/README.md)。
