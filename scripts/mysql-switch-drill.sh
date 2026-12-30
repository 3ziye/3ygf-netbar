#!/usr/bin/env bash
# SQLite → MySQL 生产切换演练：在真实 MySQL 上跑 dbmigrate 的全量迁移、校验与演练模式。
#
# 用法：
#   bash scripts/mysql-switch-drill.sh                                # 自动用 docker 起临时 MySQL 8
#   NETBAR_MYSQL_DSN="root:pass@tcp(127.0.0.1:3306)/netbar_drill?charset=utf8mb4&parseTime=true" \
#     bash scripts/mysql-switch-drill.sh                              # 使用已有 MySQL（CI service）
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONTAINER=""
cleanup() {
  if [ -n "$CONTAINER" ]; then
    docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

if [ -z "${NETBAR_MYSQL_DSN:-}" ]; then
  if ! command -v docker >/dev/null 2>&1; then
    echo "错误: 未设置 NETBAR_MYSQL_DSN 且未找到 docker，无法启动演练用 MySQL" >&2
    exit 1
  fi
  CONTAINER="netbar-mysql-drill-$$"
  echo "==> 启动临时 MySQL 8 容器 $CONTAINER"
  docker run -d --name "$CONTAINER" \
    -e MYSQL_ROOT_PASSWORD=drill -e MYSQL_DATABASE=netbar_drill \
    -p 127.0.0.1::3306 mysql:8.0 >/dev/null
  for _ in $(seq 1 60); do
    if docker exec "$CONTAINER" mysqladmin ping -h 127.0.0.1 -uroot -pdrill --silent >/dev/null 2>&1; then
      break
    fi
    sleep 2
  done
  if ! docker exec "$CONTAINER" mysqladmin ping -h 127.0.0.1 -uroot -pdrill --silent >/dev/null 2>&1; then
    echo "错误: 临时 MySQL 未在 120 秒内就绪" >&2
    exit 1
  fi
  port="$(docker port "$CONTAINER" 3306/tcp | head -1 | sed 's/.*://')"
  export NETBAR_MYSQL_DSN="root:drill@tcp(127.0.0.1:${port})/netbar_drill?charset=utf8mb4&parseTime=true"
fi

echo "==> 运行 SQLite → MySQL 切换演练（dbmigrate -drill / -verify）"
cd "$ROOT/common/go"
go test ./cmd/dbmigrate -run TestMySQLSwitchDrill -v -count=1
