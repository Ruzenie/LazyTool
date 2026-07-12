# LazyTool

LazyTool 是一个面向 macOS 的本地自动化工具。当前产品形态是 macOS App 与嵌入式 Go 后端一体化运行，后续可在现有架构上扩展更多客户端。

## 当前能力

- macOS 一体化应用：SwiftUI 前端内嵌 Go 后端服务。
- 首页 Agent：面向自然语言任务的主入口，支持应用控制、工具调用、联网研究和媒体生成结果展示。
- 设备与进程探测：展示本机应用、进程、Agent 进程和项目工作目录。
- 应用控制：支持解析自然语言动作，打开或切换应用，并在模糊匹配时要求用户确认。
- 屏幕 OCR：通过 `macos.ocr` 自动化能力截取屏幕并使用 Apple Vision 离线识别文字，结果落入资产中心和任务历史。
- 资产中心：集中管理 LazyTool 产物与本地文件索引；生成图片等远程临时 URL 会落成本地文件后登记。
- 工作流：通过节点编排和运行记录承载可重复执行的自动化流程。
- 规则自动化：通过自然语言生成、确认和执行自动化规则。
- 讨论室：多角色讨论方案，生成方案总结，并可下发后续执行步骤。
- Agent 会话：托管外部 Agent 进程会话，关联工作目录和执行上下文。
- 任务历史：记录来自手动、规则、工作流和讨论室的执行任务。
- 设置中心：管理 AI Provider、默认模型、Agent 库、后端服务和通知。

## 系统架构

![LazyTool 系统架构](assets/system-architecture.png)

### LazyTool Next Electron/Python Runtime

`apps/desktop-electron` 与 `kernel/python` 是新的跨平台桌面运行时：

- Electron Renderer 只能通过 sandbox preload 暴露的类型化 IPC 调用能力。
- Electron main 监督随应用打包的 PyInstaller Kernel sidecar，不依赖用户系统 Python。
- macOS/Linux 使用用户私有 Unix Socket；Windows 使用仅绑定 `127.0.0.1` 的随机端口。
- 所有 Kernel API 使用进程级临时 Bearer token，契约由 FastAPI/Pydantic 自动生成。
- sidecar 以 one-dir 形式打包，确保 Electron 监督 PID 与实际 Kernel PID 一致。

开发和验证命令：

```bash
pnpm kernel:setup
pnpm test:kernel
pnpm test:desktop
pnpm test:integration
pnpm dev:desktop
pnpm package:desktop:dir
```

`pnpm dev:desktop` 会构建当前平台 Kernel 并显式传入 sidecar 路径；生产应用只从 `resources/kernel/<platform>-<arch>/` 加载 Kernel，不会回退到 PATH 中的 `python` 或 `python3`。

## 目录结构

```text
cmd/server/          Go 后端入口
cmd/lazytool-mcp/    MCP stdio 适配器
internal/            后端业务模块
configs/             默认配置与规则配置
macos/               macOS App、SwiftUI 视图和打包脚本
docs/                本地文档和 UI demo，默认不进入 git
```

## 本地运行

Go 后端测试：

```bash
go test ./internal/assets ./internal/api ./internal/appserver/httpapi
```

macOS App 测试：

```bash
cd macos
swift test
```

完整打包：

```bash
cd macos
make bundle
```

打包并运行 macOS App：

```bash
cd macos
open build/LazyTool.app
```

或直接：

```bash
cd macos
make run
```

打包后的 LazyTool App 默认不监听 TCP 端口。macOS App 会启动内嵌 Go 后端，并通过用户私有目录下的 Unix Domain Socket 与后端通信。

开发调试时可以手动开启 localhost TCP：

```bash
LAZYTOOL_AUTH_TOKEN=dev-token go run ./cmd/server --listen tcp --host 127.0.0.1 --port 8080
curl -H 'Authorization: Bearer dev-token' http://127.0.0.1:8080/api/agent/config
```

正式 App 不会自动回退到 TCP。若需要 MCP 或 curl 调试，请启动上面的开发模式。

如果从受限终端启动 app，内置后端可能无法创建 IPC socket。需要在普通 macOS 环境中打开 app。

## 资产中心删除语义

资产中心区分 LazyTool 产物和本地文件索引：

- LazyTool 产物：删除默认移除产物记录；如果存在 LazyTool 托管本地副本，可由用户明确选择同时删除副本。
- 外部本地文件：默认删除只移除资产中心索引，不删除磁盘上的真实文件。
- 真实文件删除：必须由用户明确触发“移到系统废纸篓”这类危险动作。
- 缺失文件：只提供重新扫描或移除失效索引。
- 生成图片和其他远程产物：登记资产时应保存为本地文件，数据库记录使用本地 `file://` URI，原始远程 URL 只保留为元数据。

## Agent tools and MCP

LazyTool exposes local agent tools through the Go backend at `/api/tools`.
External MCP-capable agents can use the stdio adapter:

```bash
LAZYTOOL_AUTH_TOKEN=dev-token go run ./cmd/lazytool-mcp -backend http://127.0.0.1:8080
```

The MCP adapter delegates to the running LazyTool backend, so permission checks,
preview confirmation, receipts, whitelist, and audit all stay centralized.

## AI Provider 配置

模型配置可在应用内 `设置 -> AI 模型` 管理：

- 文本 Provider 用于首页 Agent、讨论室和工作流中的 LLM 节点。
- 图片 Provider 用于媒体生成。
- 每个 Provider 可维护默认模型和模型列表。
- Agent 库中的系统 Agent 可设置默认 Provider 和默认模型。

## 配置

默认配置在 `configs/server.yaml`。模型供应商的 API Key 推荐通过环境变量提供，例如：

```bash
export OPENAI_API_KEY=...
export ANTHROPIC_API_KEY=...
```

macOS App 首次运行时会把配置复制到用户目录下的 LazyTool 配置目录，后续应用内设置会优先使用用户配置。

用户态配置和数据默认位于：

```text
~/Library/Application Support/LazyTool/
```

## Git 约定

以下内容属于本地生成、个人环境或协作过程资料，不进入仓库：

- `.vscode/`
- `.superpowers/`
- `**/docs/superpowers/`
- `macos/build/`
- `data/`
- `docs/`
