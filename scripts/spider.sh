#!/usr/bin/env bash
# 爬虫统一入口：抓取（只落盘 tools/spider/）与同步（链接素材 + 上传 idcd）。
# 默认范围（两个数据源均为全量）：
#   - 4399：自动发现全部分类并翻完所有列表页；
#   - 17yoo：32 个分类全部列表页；每款只下两张图：图标 <id>.<ext> 与封面
#     <id>-cover.<ext>（与 4399 命名一致）。拿不到两张图的游戏直接丢弃。
# 并发：默认 worker 数 = 机器 CPU 核数（程序内 -workers 0 表示自动）。
# 可调环境变量：SPIDER_WORKERS(0=CPU 核数)、SPIDER_17YOO_PAGES(0=全部)、
#               SPIDER_17YOO_LIMIT(0=不限)
#
# 用法：
#   scripts/spider.sh crawl  [idcspider 参数...]  抓取到 tools/spider/（默认全量）
#   scripts/spider.sh import [idcspider 参数...]  同步 tools/spider/ 到 idcd
#   scripts/spider.sh import-csv [csv路径]         按 CSV 清单全字段导入 idcd（默认 docs/GAME-LIST.csv）
#   scripts/spider.sh repair                       只重抓素材缺失/0 字节的 17yoo 游戏（不扩大范围）
#   scripts/spider.sh sync   [idcspider 参数...]  先抓取再同步（默认）
#
# 示例：
#   ./scripts/spider.sh sync                                      # 4399 全量 + 17yoo 全量 + 导入
#   ./scripts/spider.sh crawl -source 17yoo -limit 400             # 17yoo 抽样
#   SPIDER_WORKERS=4 ./scripts/spider.sh sync                     # 限制并发数
#   ./scripts/spider.sh import -idc http://127.0.0.1:19000
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

usage() {
  sed -n '2,22p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

cmd="${1:-sync}"
if [ $# -gt 0 ]; then shift; fi

# 0 = 由 idcspider 取 runtime.NumCPU()（默认）
WORKERS="${SPIDER_WORKERS:-0}"

run() {
  (cd "${ROOT}/tools/idcspider" && go run . -out "${ROOT}/tools" "$@")
}

crawl4399() {
  run -source 4399 -pages 0 -limit 0 -workers "$WORKERS" "$@"
}

crawl17yoo() {
  run -source 17yoo -pages "${SPIDER_17YOO_PAGES:-0}" -limit "${SPIDER_17YOO_LIMIT:-0}" \
    -workers "$WORKERS" "$@"
}

has_source=0
for a in "$@"; do
  case "$a" in -source|-source=*) has_source=1 ;; esac
done

crawl() {
  if [ "$has_source" = 1 ]; then
    # 显式指定数据源时完全按调用方参数执行（可覆盖页数/条数/workers）。
    run -workers "$WORKERS" "$@"
  else
    crawl4399 "$@"
    crawl17yoo "$@"
  fi
}

case "$cmd" in
  crawl)  crawl "$@" ;;
  import) run -import "$@" ;;
  import-csv) run -import-csv "${1:-docs/GAME-LIST.csv}" ;;
  repair) run -repair "$@" ;;
  sync)   crawl "$@"; run -import "$@" ;;
  -h|--help|help) usage ;;
  *) echo "未知子命令: $cmd" >&2; usage >&2; exit 2 ;;
esac
