name: 功能需求
description: 提出新功能、改进现有功能或使用场景建议
title: "[Feature] "
labels: ["enhancement"]
body:
  - type: markdown
    attributes:
      value: |
        提出功能前，建议先在 [Discussions 创意讨论](https://github.com/3ziye/3ygf-netbar/discussions) 里和大家聊聊；
        正式需求请尽量描述清楚场景与验收标准。全项目待办见 [TODO.md](https://github.com/3ziye/3ygf-netbar/blob/main/TODO.md)。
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
        - 打包脚本 / CI
        - 文档
        - 其他
    validations:
      required: true
  - type: textarea
    id: problem
    attributes:
      label: 要解决的问题
      description: 当前遇到了什么不便？请描述使用场景
    validations:
      required: true
  - type: textarea
    id: solution
    attributes:
      label: 期望的方案
      description: 你希望程序/界面/流程变成什么样？
    validations:
      required: true
  - type: textarea
    id: alternatives
    attributes:
      label: 备选方案
      description: 考虑过哪些其他做法？为什么不用？
    validations:
      required: false
  - type: textarea
    id: acceptance
    attributes:
      label: 验收标准
      description: 怎样算完成？例如需要新增哪些接口、界面元素或 e2e 检查
    validations:
      required: false
  - type: checkboxes
    id: checks
    attributes:
      label: 确认
      options:
        - label: 我已搜索过已有 Issue / TODO.md，没有发现重复需求
          required: true
