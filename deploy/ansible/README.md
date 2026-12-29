# Ansible 批量编排

Linux 主机用 SSH + Docker Compose，Windows 主机用 WinRM + `deploy/windows/install.ps1`（原生服务）。Helm/Kubernetes 不适用本项目的门店与终端场景，暂不立项。

## 前置条件

- 控制端安装 `ansible` 与 `ansible.windows` collection（`ansible-galaxy collection install ansible.windows`）。
- Linux 目标机安装 Docker 与 Compose 插件，并放置 `docker/` 目录。
- Windows 目标机启用 WinRM，已解压对应 Release 归档，并放置 `winsvc.exe` 与 `deploy/windows/install.ps1`。

## 使用

```bash
cp inventory.example.ini inventory.ini   # 修改主机地址与部署目录
ansible-playbook -i inventory.ini site.yml
# 指定服务与端口：
ansible-playbook -i inventory.ini site.yml -e 'netbar_service=NetBarPortal netbar_bin=portal-ui.exe netbar_port=22000'
```

Playbook 仅做两件事：Linux 上执行 `docker compose -f docker-compose.server.yml up -d` 并校验 `/health`；Windows 上调用 `install.ps1` 注册服务与防火墙规则。具体配置修改仍按 `docs/DEPLOYMENT.md` 的角色说明执行。
