#!/usr/bin/env bash
# 停止 scripts/start.sh 启动的全部进程。
# 用法：bash scripts/stop.sh
set -u

echo "==> 停止网吧链路进程"

# 按进程名精确匹配后按 PID 结束。
# 不使用 taskkill /IM（名称匹配过宽，可能误杀无关进程）。
tasklist //NH //FO CSV 2>/dev/null | while IFS=, read -r name pid _rest; do
  name="${name//\"/}"
  case "$name" in
    y-IDC.exe|portal-ui.exe|cashierd.exe|clientmgrd.exe|plugind.exe|\
    resource-layer3d.exe|disklessd.exe|c-diskless.exe|c-guardian.exe|c-patcher.exe|\
    cashier.exe|cashier-ui.exe|c-ui.exe|pnode.exe)
      pid="${pid//\"/}"
      echo "    停止 $name (PID $pid)"
      taskkill //F //PID "$pid" > /dev/null 2>&1
      ;;
  esac
done

echo "==> 已停止"
