name: 文档问题
description: 报告文档错误、缺失、过时或难以理解的地方
title: "[Docs] "
labels: ["documentation"]
body:
  - type: markdown
    attributes:
      value: |
        感谢指出文档问题！文档位于 [docs/](https://github.com/3ziye/3ygf-netbar/tree/main/docs) 与根目录 README。
        如果是代码行为与文档不符，请优先按 Bug 反馈，并在此处说明。
  - type: input
    id: location
    attributes:
      label: 文档位置
      description: 文件路径与章节/链接
      placeholder: "docs/PACKAGING.md 第 6 节「跨平台 / 跨架构与 CI」"
    validations:
      required: true
  - type: textarea
    id: issue
    attributes:
      label: 问题描述
      description: 哪里写错了、过时了或看不懂？实际应为什么？
    validations:
      required: true
  - type: textarea
    id: suggestion
    attributes:
      label: 修改建议
      description: 可直接给出建议文字或 PR 链接
    validations:
      required: false
  - type: checkboxes
    id: checks
    attributes:
      label: 确认
      options:
        - label: 我已搜索过已有 Issue，没有发现重复的文档问题
          required: true
