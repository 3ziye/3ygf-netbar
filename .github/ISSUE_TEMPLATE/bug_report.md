name: Bug 报告
description: 报告程序错误、崩溃或与文档不符的行为
title: "[Bug] "
labels: ["bug"]
body:
  - type: markdown
    attributes:
      value: |
        感谢反馈！提交前请先搜索已有 Issue，并确认你使用的是最新版本（当前为 **0.1.0** 早期版本）。
        请不要在 Issue 中粘贴密钥、真实门店数据或个人信息。
  - type: dropdown
    id: component
    attributes:
      label: 涉及端 / 模块
      options:
        - IDC（3zy-IDC / 3zy-IDC / 管理后台）
        - 服务端（portal / y-server-cashier / y-server-clientmgr / 看板）
        - 游戏同步（y-server-resource-layer3）
        - 无盘（y-server-diskless）
        - 顾客机（y-client-netbar-user-ui / y-client-netbar-user-guardian / y-client-netbar-user-patcher）
        - 收银台（y-client-cashier / y-client-cashier-ui）
        - 打包脚本 / CI（package.sh / GitHub Actions）
        - 文档
        - 其他
    validations:
      required: true
  - type: dropdown
    id: os
    attributes:
      label: 操作系统与架构
      options:
        - Windows amd64 (x64)
        - Windows 386 / arm64
        - Linux amd64
        - Linux arm64
        - macOS amd64
        - macOS arm64
        - 其他
    validations:
      required: true
  - type: input
    id: version
    attributes:
      label: 版本
      description: 各端 /health 的 version 字段，或安装包文件名中的版本
      placeholder: "0.1.0"
    validations:
      required: true
  - type: textarea
    id: what-happened
    attributes:
      label: 现象描述
      description: 发生了什么？期望的结果是什么？
    validations:
      required: true
  - type: textarea
    id: steps
    attributes:
      label: 复现步骤
      placeholder: |
        1. 启动 3zy-IDC：cd dist/3zy-IDC && ./3zy-IDC.exe
        2. ...
        3. ...
    validations:
      required: true
  - type: textarea
    id: logs
    attributes:
      label: 日志与截图
      description: 相关日志（/tmp/netbar/ 或程序目录的日志）、curl 输出或界面截图
      render: text
    validations:
      required: false
  - type: textarea
    id: config
    attributes:
      label: 相关配置（请先脱敏）
      description: 涉及的 JSON 配置片段，务必去掉密码、密钥、令牌
      render: json
    validations:
      required: false
  - type: checkboxes
    id: checks
    attributes:
      label: 确认
      options:
        - label: 我已搜索过已有 Issue，没有发现重复问题
          required: true
        - label: 我已移除日志与配置中的密钥、密码等敏感信息
          required: true
