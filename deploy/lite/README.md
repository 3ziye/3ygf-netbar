# 单机轻量模式配置模板

本目录是「个人多设备」单机轻量模式的配置事实源（说明见 [docs/LITE-MODE.md](../../docs/LITE-MODE.md)）：

- `config/*.json`：7 个最小服务的默认 JSON，默认绑定 `127.0.0.1`，数据全部落在运行目录的相对路径下。
- `bash scripts/start-lite.sh`：复制模板到 `deploy/lite/run/`、编译或使用入门包中的程序、按依赖顺序启动并做健康检查。
- `bash scripts/stop-lite.sh`：按 `deploy/lite/run/lite.pids` 停止服务。

运行期数据目录 `deploy/lite/run/` 已由 `.gitignore` 忽略，不会入库。
