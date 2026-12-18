#!/usr/bin/env bash
# 从仓库根目录运行：读取 data/spider/*/games.json，复制素材到
# IDC/output/spider-assets/<source>/，并以 multipart 导入 idcd /api/resources。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# 所有额外参数原样转发给 idcspider，例如：
#   ./scripts/import-spider-data.sh -idc http://127.0.0.1:19000
cd "${ROOT}/IDC"
exec go run ./cmd/idcspider -import -out "${ROOT}/data" "$@"
