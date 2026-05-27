# 偷懒工具 — 设计文档

## 概述

多设备监测 + AI 任务自动化工具。监测各设备运行的 app，根据规则自动触发编程任务，并提供多 AI 讨论室协商决策。

**技术栈：** Go 后端 + React 前端（Vite + TailwindCSS）  
**架构：** 微内核（Core Scheduler + 可插拔模块）  
**存储：** SQLite（嵌入式，零运维）

---

## 系统架构

```
Web Dashboard (React + WebSocket)
         │
    Core Scheduler
    ├── Event Bus (内部事件总线)
    ├── Rule Engine (触发规则)
    ├── Plugin Manager (插件注册/发现)
    └── State Store (SQLite)
         │
    ┌────┼────────┬──────────────┐
    │    │        │              │
 Probes  Executors  Discussion  Notifier
 (探针)   (执行器)    Room       (通知器)
```

所有模块通过 Event Bus 通信，Plugin Manager 统一注册。

---

## 模块一：Probes（设备探针）

**混合模式：** 电脑 Agent 主动上报，手机中心轮询。

### 插件接口

```go
type Probe interface {
    Name() string
    Start(ctx context.Context) error
    Stop() error
    Subscribe() <-chan DeviceEvent
}
```

### 数据模型

```go
type DeviceEvent struct {
    DeviceID   string
    DeviceName string
    Platform   string       // "macos","linux","android","ios"
    Apps       []RunningApp
    Timestamp  time.Time
}

type RunningApp struct {
    BundleID string
    Name     string
    PID      int
    IsFront  bool
}
```

### 各平台实现

| 平台 | 方式 | 采集方法 | 部署 |
|------|------|----------|------|
| macOS | Agent 上报 | NSWorkspace.runningApplications | LaunchDaemon |
| Linux | Agent 上报 | /proc 遍历 或 D-Bus | systemd service |
| Android | 中心轮询 | adb shell dumpsys activity | USB/WiFi ADB |
| iOS | 中心轮询 | libimobiledevice | USB/WiFi 配对 |

Agent 变更时推送，否则 5s 心跳。轮询间隔 3-5s。

---

## 模块二：Executors（任务执行器）

### 插件接口

```go
type Executor interface {
    Name() string
    Capabilities() []string
    Execute(ctx context.Context, task Task) (Result, error)
    Status() ExecutorStatus
}

type Task struct {
    ID          string
    Prompt      string
    Context     map[string]any
    Priority    int
    Timeout     time.Duration
    TriggeredBy string
}

type Result struct {
    TaskID    string
    Output    string
    Artifacts []string
    Duration  time.Duration
    Status    string // "success" / "failed" / "timeout"
}
```

### 三种执行器

**Claude Code CLI：** 调用 `claude -p "prompt" --output-format json`，支持指定工作目录和模型。适合代码生成、重构、分析。

**IDE Plugin：** VS Code REST API / JetBrains Gateway API，触发 run/debug/refactor。适合项目内操作。

**Script Runner：** 执行用户预定义脚本（sh/python/node），通过环境变量注入设备上下文。适合构建、部署、自定义流程。

### 调度策略

- 并发控制：每个执行器可配置最大并发数（默认 1）
- 优先级：讨论室产出 > 规则触发 > 手动任务
- 超时：默认 5 分钟，可按任务类型配置
- 重试：最多 2 次，指数退避

---

## 模块三：Discussion Room（AI 讨论室）

### 讨论流程

```
Round 1: 各 AI 独立给出初始方案（并发，互不可见）
Round 2: 看到他人方案，给出评价 + 修正
Round 3+: 综合反馈，给出最终立场
→ 共识检测通过 → 生成 Plan → 交给 Executor
→ 轮次耗尽 → 多数投票 + 分歧标注
```

### 参与者配置

支持多模型提供商（Claude/GPT/Gemini/DeepSeek）+ 角色分配（架构师/安全专家/性能顾问等）。每个参与者通过 system prompt 限定发言范围。

### 防失控机制

| 机制 | 默认值 | 说明 |
|------|--------|------|
| 轮次上限 | 5 轮 | 可配置 3-10，耗尽后强制投票 |
| 共识检测 | score ≥ 0.8 | 轻量模型做裁判，提前结束 |
| 发言长度 | 500 tokens/次 | 防止长篇大论 |
| 角色约束 | system prompt | 限定发言范围，防跑题 |

### 共识检测

用轻量模型（Haiku 级别）做裁判。输入各方最新立场摘要，输出 consensus_score (0-1) + 分歧点列表。成本极低。

---

## 模块四：Rule Engine + Notifier

### 规则配置 (YAML)

```yaml
rules:
  - name: "Xcode 长时间运行时跑测试"
    when:
      device: "macbook-pro"
      app: "com.apple.dt.Xcode"
      condition: "foreground_duration > 30m"
    then:
      - execute:
          executor: "claude-code"
          prompt: "运行所有单元测试并报告结果"
      - notify:
          channel: "telegram"
          message: "已自动触发测试"
```

### 条件类型

app_running / app_stopped / app_foreground / app_background / device_online / device_offline / duration > N / schedule (cron) / compound (AND/OR)

### 通知渠道

- **Desktop：** macOS osascript / Linux notify-send
- **Telegram：** Bot API，支持按钮交互
- **Webhook：** 通用 HTTP POST（Slack/Discord/飞书）
- **Email：** SMTP，支持 HTML 模板

---

## 模块五：Web Dashboard

### 布局

三栏布局：左侧设备列表 + 中间主区域 + 右侧讨论室面板。

### 设备展示（类 macOS "我的设备" 风格）

**卡片概览：**
- 设备图标 + 名称 + 系统版本/芯片
- 在线状态 + 电量
- 当前前台应用 + 运行 app 数量
- 规则触发提示（如摸鱼检测告警）

**详情展开（点击卡片）：**
- 左侧：设备完整信息（系统、芯片、内存、电量、连接方式）
- 右侧：运行中 app 网格视图，区分前台/后台，显示运行时长

### 其他页面

- **任务中心：** 活跃任务列表 + 历史记录 + 执行日志
- **规则管理：** YAML 编辑器 + 规则启用/禁用开关
- **讨论室：** 实时对话流 + 共识进度条 + 历史讨论归档

### 技术选型

- React + Vite + TailwindCSS
- WebSocket: 实时设备状态推送
- SSE: 讨论室消息流
- REST API: CRUD 操作

---

## 项目结构

```
偷懒工具/
├── cmd/
│   ├── server/main.go        # 主服务入口
│   └── agent/main.go         # 设备 Agent 入口
├── internal/
│   ├── core/                  # 核心调度器
│   │   ├── scheduler.go
│   │   ├── eventbus.go
│   │   ├── plugin.go
│   │   └── store.go
│   ├── probes/                # 探针插件
│   │   ├── probe.go           # 接口定义
│   │   ├── macos.go
│   │   ├── linux.go
│   │   ├── android.go
│   │   └── ios.go
│   ├── executors/             # 执行器插件
│   │   ├── executor.go
│   │   ├── claude.go
│   │   ├── ide.go
│   │   └── script.go
│   ├── discussion/            # 讨论室
│   │   ├── room.go
│   │   ├── consensus.go
│   │   └── participant.go
│   ├── rules/                 # 规则引擎
│   │   ├── engine.go
│   │   └── parser.go
│   ├── notify/                # 通知器
│   │   ├── notifier.go
│   │   ├── telegram.go
│   │   ├── desktop.go
│   │   └── webhook.go
│   └── api/                   # HTTP/WS API
│       ├── router.go
│       ├── handlers.go
│       └── ws.go
├── web/                       # React 前端
├── configs/                   # 配置文件示例
│   ├── server.yaml
│   └── rules.yaml
└── go.mod
```

---

## 非功能需求

- **单二进制部署：** `go build` 产出一个二进制，内嵌前端静态文件
- **零外部依赖：** SQLite 嵌入式存储，无需数据库服务
- **配置热加载：** 修改 rules.yaml 后无需重启
- **优雅退出：** 收到 SIGTERM 时完成进行中的任务再退出

---

## 配置管理

### server.yaml 示例

```yaml
server:
  port: 8080
  data_dir: "./data"

providers:
  claude:
    api_key: "${ANTHROPIC_API_KEY}"
    default_model: "claude-sonnet-4-6"
  openai:
    api_key: "${OPENAI_API_KEY}"
    default_model: "gpt-4o"
  gemini:
    api_key: "${GEMINI_API_KEY}"
    default_model: "gemini-2.0-flash"

discussion:
  max_rounds: 5
  max_tokens_per_turn: 500
  consensus_threshold: 0.8
  judge_model: "claude-haiku-4-5-20251001"

notify:
  telegram:
    bot_token: "${TELEGRAM_BOT_TOKEN}"
    chat_id: "123456"
  webhook:
    url: "https://hooks.slack.com/..."
```

API Key 通过环境变量注入，不硬编码在配置文件中。
