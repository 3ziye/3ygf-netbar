#!/usr/bin/env bash
# 兼容旧入口：等价于 scripts/spider.sh import
# （读取 tools/spider/*/games.json，复制素材到 3zy-IDC/output/spider-assets/<source>/，
#  并以 multipart 导入 idcd /api/resources）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec "${SCRIPT_DIR}/spider.sh" import "$@"
