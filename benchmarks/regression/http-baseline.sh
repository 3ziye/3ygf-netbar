#!/usr/bin/env bash
# HTTP 性能回归基线：对固定端点与固定机位（A01）采样，统计平均/p50/p95 延迟。
# 由 scripts/e2e.sh 在服务存活期间调用；单独执行需先自行启动各端服务。
# 环境变量：SAMPLES（默认 20）、MAX_AVG_MS（默认 250）、MAX_P95_MS（默认 800）。
set -u

SAMPLES="${SAMPLES:-20}"
MAX_AVG_MS="${MAX_AVG_MS:-250}"
MAX_P95_MS="${MAX_P95_MS:-800}"
OUT="${NETBAR_LOG:-/tmp/netbar}/perf-baseline.json"
RAW="$(mktemp)"
mkdir -p "$(dirname "$OUT")"
trap 'rm -f "$RAW" 2>/dev/null || true' EXIT

# 固定 fixture：端点、机位与语言，保证各次回归可比
FIXTURES=(
  "idc-health|http://127.0.0.1:21000/health"
  "portal-health|http://127.0.0.1:22000/health"
  "portal-bootstrap|http://127.0.0.1:22000/api/bootstrap?lang=zh-CN&machine_id=A01"
  "cashierd-health|http://127.0.0.1:22001/health"
  "portal-metrics|http://127.0.0.1:22000/metrics"
)

echo "==> HTTP 性能回归基线（每端点 $SAMPLES 次采样）"
for entry in "${FIXTURES[@]}"; do
  name="${entry%%|*}"
  url="${entry#*|}"
  for _ in $(seq 1 "$SAMPLES"); do
    t="$(curl -s -m 10 --noproxy '*' -o /dev/null -w '%{time_total}' "$url" 2>/dev/null)"
    printf '%s %s\n' "$name" "$t" >> "$RAW"
  done
done

python - "$RAW" "$OUT" "$MAX_AVG_MS" "$MAX_P95_MS" <<'PY'
import json, statistics, sys
raw, out, max_avg, max_p95 = sys.argv[1], sys.argv[2], float(sys.argv[3]), float(sys.argv[4])
data = {}
for line in open(raw, encoding='utf-8'):
    name, sec = line.strip().split()
    data.setdefault(name, []).append(float(sec) * 1000)

report = {}
failed = False
for name, vals in data.items():
    vals.sort()
    avg = statistics.mean(vals)
    p50 = vals[int(len(vals) * 0.50)]
    p95 = vals[min(int(len(vals) * 0.95), len(vals) - 1)]
    ok = avg <= max_avg and p95 <= max_p95
    failed = failed or not ok
    report[name] = {"samples": len(vals), "avg_ms": round(avg, 2), "p50_ms": round(p50, 2), "p95_ms": round(p95, 2), "ok": ok}
    print(f"  {'PASS' if ok else 'FAIL'} {name}: avg={avg:.2f}ms p50={p50:.2f}ms p95={p95:.2f}ms")
with open(out, 'w', encoding='utf-8') as f:
    json.dump({"thresholds": {"max_avg_ms": max_avg, "max_p95_ms": max_p95}, "endpoints": report}, f, indent=2, ensure_ascii=False)
print(f"==> 性能报告: {out}")
sys.exit(1 if failed else 0)
PY
