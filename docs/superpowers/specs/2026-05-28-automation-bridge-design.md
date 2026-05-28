# LazyTool Automation Bridge — 设计文档

## 概述

Automation Bridge 是 LazyTool 的受控外部应用驱动层。它让首页 Agent 能驱动 macOS 本机外部应用、开发 CLI 和部分办公/浏览场景，但模型不能直接执行脚本、点击 UI 或绕过用户确认。

第一版目标是打通完整闭环：

```
用户意图 -> Agent 结构化意图 -> 动作预览 -> 用户确认 -> Bridge 执行 -> 回执 -> 审计日志
```

设计方向选择“分层 Automation Bridge”：底座按全能力路线设计，第一版只开放每类 1-2 个代表动作，后续按权限、风险和 adapter 质量逐步扩展。

## 已确认决策

- 架构路线：全能力底座，分阶段启用。
- 第一版范围：混合最小闭环，每类能力只放 1-2 个动作。
- 确认策略：默认所有外部动作都预览确认，后续允许低风险动作加入白名单。
- 目标组：macOS 基础、开发工具、办公/浏览三组都做最小动作。
- 上下文读取：默认读取窗口标题和 Accessibility 控件树；截图/OCR 只做单次确认预留。
- 设备范围：架构预留 `device_id`，第一版只实装本机 macOS。

## 系统架构

```
┌────────────────────────────────────────────────────────┐
│ 首页 Agent                                             │
│ - 理解用户意图                                          │
│ - 输出 automation_request / run_executor 等结构化动作    │
└─────────────────────┬──────────────────────────────────┘
                      │
┌─────────────────────▼──────────────────────────────────┐
│ SwiftUI 前端                                            │
│ - 展示 AutomationPreview                                │
│ - 处理确认/取消/白名单                                  │
│ - 展示 AutomationReceipt                                │
└─────────────────────┬──────────────────────────────────┘
                      │ HTTP
┌─────────────────────▼──────────────────────────────────┐
│ Go 后端 Automation Bridge                               │
│ - 权限检查                                              │
│ - 风险判定                                              │
│ - Adapter 路由                                          │
│ - 审计日志                                              │
└──────┬──────────────────┬──────────────────┬────────────┘
       │                  │                  │
┌──────▼──────┐   ┌───────▼───────┐   ┌──────▼────────┐
│ macOS Adapter│   │ Dev Adapter   │   │ Office Adapter│
│ App/AX/URL   │   │ CLI/Task      │   │ Browser/Feishu│
└─────────────┘   └───────────────┘   └───────────────┘
```

Agent 只产出结构化意图，不直接执行外部动作。Automation Bridge 是唯一执行入口。

## 核心模块

### AutomationIntent

Agent 输出的外部控制意图，只描述“想做什么”。它不能包含任意 shell 脚本或未经注册的执行代码。

示例：

```json
{
  "type": "automation_request",
  "payload": {
    "capability": "browser.open_url",
    "target": "Google Chrome",
    "url": "https://example.com",
    "device_id": "local-mac"
  }
}
```

### AutomationPlanner

把 `AutomationIntent` 解析为一个或多个 `AutomationAction`：

- 识别目标应用、URL、CLI、Shortcut、窗口。
- 补齐风险级别、所需权限、预期效果。
- 处理目标歧义。
- 判断是否命中低风险白名单。
- 生成前端可展示的 `AutomationPreview`。

Planner 不执行动作。

### AutomationBridge

后端统一执行入口。职责：

- 校验 action 是否属于注册能力。
- 检查权限和风险。
- 拒绝模型传入的任意脚本。
- 调用对应 adapter。
- 生成 `AutomationReceipt`。
- 写审计日志。

### Adapters

第一版包含三类 adapter：

- macOS 基础：打开/切换应用、读取前台窗口标题和 Accessibility 控件树摘要。
- 开发工具：向 Codex、Claude Code、OpenCode、Terminal 派发任务。
- 办公/浏览：浏览器打开 URL；飞书打开/切换/搜索入口。

### AutomationReceipt

每次执行返回结构化回执：

```json
{
  "id": "automation-20260528174500",
  "status": "success",
  "action": "browser.open_url",
  "target": "Google Chrome",
  "summary": "已在 Google Chrome 打开 https://example.com",
  "duration_ms": 420,
  "risk": "low",
  "device_id": "local-mac"
}
```

## 动作和权限模型

### 风险分级

`low`

- 打开应用
- 切换应用
- 打开 URL
- 启动 Shortcut
- 读取应用/窗口元数据

默认仍展示确认，用户可加入白名单。

`medium`

- 读取 Accessibility 控件树
- 向终端/CLI 派任务
- 在输入框填入文本但不提交
- 打开飞书搜索并填关键词

必须确认。后续可按应用和动作加入白名单。

`high`

- 点击会产生外部副作用的按钮
- 发送消息
- 提交表单
- 删除、关闭、终止
- 截图/OCR
- 跨应用复制粘贴

第一版必须每次确认，不允许白名单自动执行。

### 权限类型

- `accessibility`: 读取控件树、点击、输入。
- `automation`: AppleScript 或控制其他 App。
- `screen_recording`: 截图/OCR，第一版只预留检测和单次确认。
- `shell`: 执行 CLI、Shortcut、脚本型 adapter。
- `network`: 打开 URL 或未来调用外部 App API。

### AutomationPreview

执行前前端展示：

- 目标应用或目标工具
- 动作说明
- 风险级别
- 所需权限
- 将要输入、打开或派发的内容
- 是否来自白名单
- 确认和取消按钮

高风险动作即使命中未来白名单，也必须重新确认。

## 第一版动作清单

### `macos.open_app`

按 bundle id 或应用名打开/切换应用。

示例：打开飞书、切到终端。

### `macos.read_frontmost_context`

读取前台应用名、窗口标题、Accessibility 控件树摘要。默认不截图。

### `browser.open_url`

在默认浏览器或指定浏览器打开 URL。

### `dev.run_cli_task`

向 `codex`、`claude-code`、`opencode` 或 `terminal` 派任务。复用现有 executor/task 体系，返回任务 ID 和输出入口。

### `lark.open_search`

打开或切换飞书，并进入搜索入口。第一版可以填关键词，但不自动发送消息。

### `shortcut.run`

运行指定 macOS Shortcut，作为低代码扩展通道。

## 数据流

1. 用户在首页 Agent 输入需求。
2. 后端 Agent 返回 `automation_request` 或现有 `run_executor`。
3. 前端创建 `AutomationPreview` 卡片，不直接执行。
4. 用户点击确认。
5. 前端调用 `/api/automation/execute`。
6. 后端 `AutomationBridge` 检查权限、风险和白名单。
7. Bridge 调用 adapter 执行动作。
8. 后端返回 `AutomationReceipt`。
9. 前端把回执写入聊天和通知。
10. 后端写本地审计日志。

## API 草案

### `POST /api/automation/preview`

输入 Agent action，输出可确认动作。

```json
{
  "intent": {
    "capability": "browser.open_url",
    "target": "Google Chrome",
    "url": "https://example.com",
    "device_id": "local-mac"
  }
}
```

响应：

```json
{
  "preview": {
    "id": "preview-1",
    "action": "browser.open_url",
    "target": "Google Chrome",
    "risk": "low",
    "permissions": ["automation"],
    "summary": "将在 Google Chrome 打开 https://example.com",
    "requires_confirmation": true,
    "allow_whitelist": true
  }
}
```

### `POST /api/automation/execute`

执行用户确认后的 preview。

```json
{
  "preview_id": "preview-1",
  "confirmed": true,
  "remember_for_low_risk": false
}
```

响应：

```json
{
  "receipt": {
    "id": "automation-20260528174500",
    "status": "success",
    "action": "browser.open_url",
    "summary": "已打开 URL",
    "duration_ms": 420
  }
}
```

### `GET /api/automation/permissions`

返回当前权限状态，用于设置页展示和 preview 阻断提示。

### `GET /api/automation/audit`

返回本地审计日志，后续可接入任务历史页。

## 错误处理

- `permission_required`: 缺少 Accessibility、Automation、Screen Recording 或 Shell 权限。前端显示授权入口和说明。
- `app_not_found`: 目标应用找不到。前端允许用户选择应用或改用 URL/CLI。
- `ambiguous_target`: 多个目标匹配。前端要求用户选择 App、窗口或进程。
- `confirmation_required`: 需要用户确认。高风险动作始终返回该状态。
- `execution_failed`: Adapter 执行失败。回执保留原始错误和用户可读说明。
- `timeout`: 动作超时。回执标记可能已部分执行，要求用户确认当前状态。
- `unsupported_capability`: 模型请求了未注册能力。Bridge 拒绝执行并提示可用动作。

## 测试计划

### Go 后端单测

- intent 到 action 的归一化。
- 风险分类。
- 权限缺失。
- 白名单判断。
- adapter mock 执行。
- 审计日志写入。
- 高风险动作无法自动执行。

### Swift 前端单测

- preview 卡片渲染状态。
- 确认、取消、白名单按钮状态。
- receipt 展示。
- 权限缺失提示。
- 确认状态持久化。

### 集成冒烟

- 打开 App。
- 打开 URL。
- 派发 Codex 任务。
- 飞书搜索入口。
- Shortcut 执行。

### 手动验收

- 首次权限缺失引导。
- 白名单加入和撤销。
- 高风险动作无法自动执行。
- 审计日志可追溯。

## 非目标

第一版不做：

- 自动发送飞书消息。
- 无确认点击购买、删除、提交、发送类按钮。
- 远程设备外部应用控制。
- 持续屏幕监控。
- 默认截图/OCR。
- 执行模型输出的任意脚本。

## 版本路线

### v1: Automation Bridge MVP

目标是打通“意图 -> 预览 -> 确认 -> 执行 -> 回执 -> 审计”的闭环。

能力范围：

- 打开/切换 App。
- 读取前台上下文。
- 打开 URL。
- 派发 Codex、Claude Code、OpenCode、Terminal 任务。
- 飞书打开搜索入口。
- 运行 Shortcut。

重点是权限、风险、白名单、审计和回执模型稳定。

### v2: App Context 和专用 Adapter

让 Agent 更懂外部应用当前状态。

新增：

- 按应用读取窗口和控件树摘要。
- 浏览器当前标签上下文。
- 终端当前目录和命令状态。
- 开发 CLI 任务状态追踪。
- 飞书打开会话、草拟消息、搜索联系人。

飞书仍不自动发送消息。

### v3: 受控 UI 自动化

加入 Accessibility 点击、输入、菜单选择、表单填写。

要求：

- 动作计划可视化。
- 用户能看到要点哪里、输入什么、会产生什么影响。
- 高风险动作每次确认，不允许白名单自动执行。

### v4: 工作流编排

把多个外部动作串成 workflow。

示例：

```
读取浏览器页面 -> 派给 Codex 分析 -> 打开飞书草拟总结 -> 等用户确认发送
```

支持暂停、继续、失败回滚提示和每步回执。

### v5: 多设备 Automation

把 `device_id` 从预留变成真实能力。

本机作为控制中心，远程设备通过 LazyTool agent 执行本地 adapter。

要求：

- 远程权限独立授权。
- 动作独立确认。
- 审计日志区分设备。

### v6: 视觉理解增强

在用户单次授权下接入截图、OCR 和视觉定位，用于控件树不足的应用。

默认不开启持续监控，只做单次任务授权。

## 验收标准

- 外部动作不会由模型直接执行，必须经过 preview 或已确认白名单。
- 高风险动作无法被白名单自动执行。
- 第一版动作均能返回结构化 receipt。
- 权限缺失时有明确错误和授权引导。
- 本地审计日志能追溯每次外部动作。
- `device_id` 在数据模型中保留，但第一版只允许 `local-mac` 执行外部应用动作。
- Codex、Claude Code、OpenCode 派发继续复用现有 task/executor 模型。

