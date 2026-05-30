# LazyTool

LazyTool 是一个面向 macOS 的本地自动化工具。当前主形态是 macOS App 与内置 Go 后端一体化运行，后续可以继续扩展 web 端和更多 app 端。

## 当前能力

- macOS 一体化应用：SwiftUI 前端内嵌 Go 后端服务。
- 设备与进程探测：展示本机应用、进程、agent 进程和项目工作目录。
- 应用控制：支持解析自然语言动作，打开或切换应用，并在模糊匹配时要求用户确认。
- 规则自动化：通过自然语言生成、确认和执行自动化规则。
- 讨论室：多角色讨论方案，生成方案总结，并将后续步骤下发为任务。
- 任务历史：记录来自手动、规则和讨论室的执行任务。

## 目录结构

```text
cmd/server/          Go 后端入口
internal/            后端业务模块
configs/             默认配置与规则配置
macos/               macOS App、SwiftUI 视图和打包脚本
web/                 web 端代码，作为后续端形态保留
docs/                项目文档
```

## 本地运行

后端测试：

```bash
GOCACHE=/private/tmp/lazytool-go-build go test ./cmd/server ./internal/api ./internal/automation
```

macOS App 测试：

```bash
cd macos
swift test
```

打包并运行 macOS App：

```bash
cd macos
make bundle
open build/LazyTool.app
```

如果从受限终端启动 app，内置后端可能无法监听本地端口。需要在普通 macOS 环境中打开 app。

## Agent tools and MCP

LazyTool exposes local agent tools through the Go backend at `/api/tools`.
External MCP-capable agents can use the stdio adapter:

```bash
go run ./cmd/lazytool-mcp -backend http://127.0.0.1:8080
```

The MCP adapter delegates to the running LazyTool backend, so permission checks,
preview confirmation, receipts, whitelist, and audit all stay centralized.

## 配置

默认配置在 `configs/server.yaml`。模型供应商的 API Key 推荐通过环境变量提供，例如：

```bash
export OPENAI_API_KEY=...
export ANTHROPIC_API_KEY=...
```

macOS App 首次运行时会把配置复制到用户目录下的 LazyTool 配置目录，后续应用内设置会优先使用用户配置。

## Git 约定

以下内容属于本地生成、个人环境或协作过程资料，不进入仓库：

- `.vscode/`
- `.superpowers/`
- `**/docs/superpowers/`
- `macos/build/`
- `data/`
- `web/node_modules/`
- `web/dist/`
