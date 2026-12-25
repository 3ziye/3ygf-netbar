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
    3zy-IDC.exe|portal.exe|y-client-netbar-user-guardian.exe|guardian.exe|y-server-cashier.exe|y-server-clientmgr.exe|y-server-plugin.exe|\
    y-server-resource-layer3.exe|y-server-diskless.exe|y-client-cashier.exe|y-client-cashier-ui.exe|y-client-netbar-user-ui.exe|portal-ui.exe|patcher.exe|pnode.exe|\
    idcd.exe|portald.exe|cashierd.exe|clientmgrd.exe|layer3d.exe|disklessd.exe|plugind.exe|y-client-netbar-user-guardian.exe|y-client-netbar-user-patcher.exe)
      pid="${pid//\"/}"
      echo "    停止 $name (PID $pid)"
      taskkill //F //PID "$pid" > /dev/null 2>&1
      ;;
  esac
done

echo "==> 已停止"
