# Feishu Style Refresh Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refresh the macOS SwiftUI app into a polished Feishu-style productivity interface while preserving the existing three-column architecture and business behavior.

**Architecture:** Keep the existing SwiftUI shell, ViewModels, and model flow intact. Add shared visual tokens and small reusable style helpers in `Theme.swift`, then apply them across the main shell, list rows, detail pages, chat screens, and settings. Avoid new dependencies and keep feature-specific view logic in the current folders.

**Tech Stack:** Swift 5.10, SwiftUI, Swift Package Manager, Swift Testing.

---

## File Structure

- Modify `LazyTool/Theme.swift`: add Feishu-style color tokens, sizing tokens, and small reusable SwiftUI helpers such as badges, icon buttons, section panels, and empty states.
- Modify `LazyTool/Views/MainWindow/MainWindowView.swift`: replace plain empty text states, pass page metadata into the list sidebar, and refine the main three-column shell background.
- Modify `LazyTool/Views/MainWindow/NavigationSidebar.swift`: add app identity and polish navigation items.
- Modify `LazyTool/Views/MainWindow/ListSidebar.swift`: add header, count, search-style affordance, content padding, and refined collapse control.
- Modify `LazyTool/Views/Devices/DeviceListItem.swift`: refresh device rows and collapsed device icons.
- Modify `LazyTool/Views/Rules/RuleListItem.swift`: refresh rule rows and collapsed rule icons.
- Modify `LazyTool/Views/Discussion/DiscussionListItem.swift`: refresh discussion rows and collapsed discussion icons.
- Modify `LazyTool/Views/Tasks/TaskListItem.swift`: refresh task rows and collapsed task icons.
- Modify `LazyTool/Views/Devices/DeviceDetailView.swift`: add detail header, metric cards, app list panels, and consistent badges.
- Modify `LazyTool/Views/Tasks/TaskDetailView.swift`: add detail header, metadata badges, and better log panel.
- Modify `LazyTool/Views/Settings/SettingsView.swift`: refresh settings sections and form controls.
- Modify `LazyTool/Views/Rules/RuleChatView.swift`: add chat header, polished message bubbles, rule preview card, and input bar.
- Modify `LazyTool/Views/Discussion/DiscussionChatView.swift`: add chat header, progress card, message polish.
- Modify `LazyTool/Views/Discussion/ExecutionPanel.swift`: refresh summary panel, execution cards, and action controls.
- Modify `LazyTool/Views/MenuBar/MenuBarPanel.swift`: align menubar panel with the refreshed theme.
- Test with `swift test` and `swift build`.

## Task 1: Theme Tokens And Shared UI Helpers

**Files:**
- Modify: `LazyTool/Theme.swift`

- [ ] **Step 1: Inspect current theme usage**

Run:

```bash
rg -n "Theme\\." LazyTool
```

Expected: output lists all current call sites so changes can preserve existing token names.

- [ ] **Step 2: Extend `Theme.swift`**

Replace `LazyTool/Theme.swift` with a version that keeps existing public names and adds new tokens/helpers:

```swift
import SwiftUI

public enum Theme {
    public static let primary = Color(hex: 0x3370FF)
    public static let primaryHover = Color(hex: 0x245BDB)
    public static let primarySoft = Color(hex: 0xE8F0FF)
    public static let background = Color(hex: 0xF5F6F7)
    public static let workspace = Color(hex: 0xF7F8FA)
    public static let sidebarBackground = Color.white
    public static let panelBackground = Color.white
    public static let cardBackground = Color.white
    public static let raisedBackground = Color(hex: 0xFBFCFD)
    public static let hoverBackground = Color(hex: 0xF2F3F5)
    public static let selectedBackground = Color(hex: 0xE8F0FF)
    public static let border = Color(hex: 0xDEE0E3)
    public static let separator = Color(hex: 0xEFF0F2)
    public static let textPrimary = Color(hex: 0x1F2329)
    public static let textSecondary = Color(hex: 0x646A73)
    public static let textTertiary = Color(hex: 0x8F959E)
    public static let success = Color(hex: 0x34C759)
    public static let warning = Color(hex: 0xFFB020)
    public static let danger = Color(hex: 0xFF3B30)

    public static let navExpandedWidth: CGFloat = 156
    public static let navCollapsedWidth: CGFloat = 56
    public static let listExpandedWidth: CGFloat = 268
    public static let listCollapsedWidth: CGFloat = 56
    public static let cornerRadius: CGFloat = 8
    public static let cardRadius: CGFloat = 10
    public static let panelRadius: CGFloat = 12
    public static let windowCornerRadius: CGFloat = 12
    public static let hairline: CGFloat = 1

    public static func pageTitleFont() -> Font {
        .system(size: 15, weight: .semibold)
    }

    public static func sectionTitleFont() -> Font {
        .system(size: 13, weight: .semibold)
    }

    public static func rowTitleFont() -> Font {
        .system(size: 12, weight: .medium)
    }

    public static func metadataFont() -> Font {
        .system(size: 11)
    }
}

public extension Color {
    init(hex: UInt, opacity: Double = 1.0) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: opacity
        )
    }
}

public extension View {
    func feishuPanel(cornerRadius: CGFloat = Theme.panelRadius) -> some View {
        background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }

    func feishuCard(cornerRadius: CGFloat = Theme.cardRadius) -> some View {
        background(Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }
}

public struct StatusPill: View {
    private let title: String
    private let color: Color
    private let icon: String?

    public init(_ title: String, color: Color, icon: String? = nil) {
        self.title = title
        self.color = color
        self.icon = icon
    }

    public var body: some View {
        HStack(spacing: 4) {
            if let icon {
                Image(systemName: icon)
                    .font(.system(size: 9, weight: .semibold))
            }
            Text(title)
                .font(.system(size: 11, weight: .medium))
        }
        .foregroundStyle(color)
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(color.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
    }
}

public struct EmptyStateView: View {
    private let icon: String
    private let title: String
    private let message: String
    private let actionTitle: String?
    private let action: (() -> Void)?

    public init(
        icon: String,
        title: String,
        message: String,
        actionTitle: String? = nil,
        action: (() -> Void)? = nil
    ) {
        self.icon = icon
        self.title = title
        self.message = message
        self.actionTitle = actionTitle
        self.action = action
    }

    public var body: some View {
        VStack(spacing: 12) {
            Image(systemName: icon)
                .font(.system(size: 28, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 52, height: 52)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            Text(title)
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .multilineTextAlignment(.center)
            if let actionTitle, let action {
                Button(actionTitle, action: action)
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .controlSize(.small)
            }
        }
        .frame(maxWidth: 260)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.panelBackground)
    }
}

public struct UtilityIconButton: View {
    private let icon: String
    private let help: String
    private let action: () -> Void

    public init(icon: String, help: String, action: @escaping () -> Void) {
        self.icon = icon
        self.help = help
        self.action = action
    }

    public var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
                .frame(width: 28, height: 28)
                .background(Theme.hoverBackground.opacity(0.75))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .help(help)
    }
}
```

- [ ] **Step 3: Build to catch public helper issues**

Run:

```bash
swift build
```

Expected: build either passes or fails only on existing unrelated dirty-worktree code. If it fails on `Theme.swift`, fix names, access control, or SwiftUI type errors before continuing.

- [ ] **Step 4: Commit**

Run:

```bash
git add LazyTool/Theme.swift
git commit -m "style(macos): add Feishu theme tokens"
```

Expected: commit includes only `LazyTool/Theme.swift`.

## Task 2: Main Shell, Navigation, And List Sidebar

**Files:**
- Modify: `LazyTool/Views/MainWindow/MainWindowView.swift`
- Modify: `LazyTool/Views/MainWindow/NavigationSidebar.swift`
- Modify: `LazyTool/Views/MainWindow/ListSidebar.swift`

- [ ] **Step 1: Update `ListSidebar.swift` API and layout**

Replace `LazyTool/Views/MainWindow/ListSidebar.swift` with:

```swift
import SwiftUI

public struct ListSidebar<Content: View>: View {
    public let title: String
    public let count: Int
    public let isSearchVisible: Bool
    @Binding public var isCollapsed: Bool
    @ViewBuilder public let content: () -> Content

    public init(
        title: String,
        count: Int,
        isCollapsed: Binding<Bool>,
        isSearchVisible: Bool = true,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.title = title
        self.count = count
        self.isSearchVisible = isSearchVisible
        self._isCollapsed = isCollapsed
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            if !isCollapsed {
                header
            }
            content()
                .padding(.horizontal, isCollapsed ? 8 : 10)
            Spacer(minLength: 0)
            collapseButton
        }
        .frame(width: isCollapsed ? Theme.listCollapsedWidth : Theme.listExpandedWidth)
        .background(Theme.workspace)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(title)
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                StatusPill("\(count)", color: Theme.textTertiary)
                Spacer()
            }

            if isSearchVisible {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    Text("搜索")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                    Spacer()
                }
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.top, 14)
        .padding(.bottom, 10)
    }

    private var collapseButton: some View {
        HStack {
            Spacer()
            UtilityIconButton(
                icon: isCollapsed ? "chevron.right" : "chevron.left",
                help: isCollapsed ? "展开列表" : "收起列表"
            ) {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isCollapsed.toggle()
                }
            }
            Spacer()
        }
        .padding(.vertical, 10)
    }
}
```

- [ ] **Step 2: Update `NavigationSidebar.swift`**

Replace `LazyTool/Views/MainWindow/NavigationSidebar.swift` with:

```swift
import SwiftUI

public struct NavigationSidebar: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        VStack(spacing: 10) {
            appIdentity
            VStack(spacing: 4) {
                ForEach(NavigationPage.allCases, id: \.self) { page in
                    NavItem(
                        page: page,
                        isSelected: appState.currentPage == page,
                        isCollapsed: appState.isNavCollapsed
                    ) {
                        appState.currentPage = page
                    }
                }
            }
            Spacer()
            UtilityIconButton(
                icon: appState.isNavCollapsed ? "sidebar.right" : "sidebar.left",
                help: appState.isNavCollapsed ? "展开导航" : "收起导航"
            ) {
                withAnimation(.easeInOut(duration: 0.2)) {
                    appState.isNavCollapsed.toggle()
                }
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, appState.isNavCollapsed ? 8 : 10)
        .frame(width: appState.isNavCollapsed ? Theme.navCollapsedWidth : Theme.navExpandedWidth)
        .background(Theme.sidebarBackground)
    }

    private var appIdentity: some View {
        HStack(spacing: 9) {
            Image(systemName: "sparkles")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: 32, height: 32)
                .background(Theme.primary)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            if !appState.isNavCollapsed {
                VStack(alignment: .leading, spacing: 1) {
                    Text("偷懒工具")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text("自动化工作台")
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer(minLength: 0)
            }
        }
        .frame(height: 36)
        .padding(.horizontal, appState.isNavCollapsed ? 0 : 2)
    }
}

private struct NavItem: View {
    let page: NavigationPage
    let isSelected: Bool
    let isCollapsed: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 9) {
                Image(systemName: page.icon)
                    .font(.system(size: 14, weight: isSelected ? .semibold : .regular))
                    .frame(width: 20)
                if !isCollapsed {
                    Text(page.rawValue)
                        .font(.system(size: 13, weight: isSelected ? .semibold : .regular))
                        .lineLimit(1)
                    Spacer(minLength: 0)
                }
            }
            .padding(.horizontal, isCollapsed ? 10 : 12)
            .frame(height: 36)
            .background(isSelected ? Theme.selectedBackground : Color.clear)
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Color.clear, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(isCollapsed ? page.rawValue : "")
    }
}
```

- [ ] **Step 3: Update `MainWindowView.swift`**

In `LazyTool/Views/MainWindow/MainWindowView.swift`, update `body`, `listColumn`, and empty states to use the new `ListSidebar` API. Keep existing switch behavior. Use these helper properties and empty states:

```swift
public var body: some View {
    HStack(spacing: 0) {
        NavigationSidebar(appState: appState)
        Rectangle()
            .fill(Theme.separator)
            .frame(width: Theme.hairline)
        listColumn
        Rectangle()
            .fill(Theme.separator)
            .frame(width: Theme.hairline)
        detailColumn
    }
    .background(Theme.workspace)
}

private var currentListTitle: String {
    appState.currentPage.rawValue
}

private var currentListCount: Int {
    switch appState.currentPage {
    case .devices: return appState.deviceVM.devices.count
    case .rules: return appState.ruleVM.rules.count
    case .discussion: return appState.discussionVM.discussions.count
    case .tasks: return appState.taskVM.filteredTasks.count
    case .settings: return 0
    }
}
```

The `ListSidebar` call should become:

```swift
ListSidebar(
    title: currentListTitle,
    count: currentListCount,
    isCollapsed: $appState.isListCollapsed,
    isSearchVisible: appState.currentPage != .settings
) {
    // existing switch content
}
```

Replace plain empty `Text` states with:

```swift
EmptyStateView(
    icon: "desktopcomputer",
    title: "选择一个设备",
    message: "在左侧选择设备后查看实时指标、运行中的应用和进程操作。"
)
```

For rules empty state:

```swift
EmptyStateView(
    icon: "bolt.fill",
    title: "还没有规则",
    message: "用自然语言描述自动化任务，系统会帮你生成可确认的规则。",
    actionTitle: "创建第一条规则"
) {
    appState.ruleVM.startNewRule()
}
```

For discussion empty state:

```swift
EmptyStateView(
    icon: "bubble.left.and.bubble.right",
    title: "选择一个讨论",
    message: "在左侧选择讨论后查看协作过程、共识进度和执行方案。"
)
```

For task empty state:

```swift
EmptyStateView(
    icon: "clock.arrow.circlepath",
    title: "选择一个任务",
    message: "在左侧选择任务后查看执行状态、来源和日志输出。"
)
```

- [ ] **Step 4: Build**

Run:

```bash
swift build
```

Expected: compile errors from `ListSidebar` API migration are fixed before moving on.

- [ ] **Step 5: Commit**

Run:

```bash
git add LazyTool/Views/MainWindow/MainWindowView.swift LazyTool/Views/MainWindow/NavigationSidebar.swift LazyTool/Views/MainWindow/ListSidebar.swift
git commit -m "style(macos): refresh main shell"
```

Expected: commit contains only main shell files.

## Task 3: List Row Refresh

**Files:**
- Modify: `LazyTool/Views/Devices/DeviceListItem.swift`
- Modify: `LazyTool/Views/Rules/RuleListItem.swift`
- Modify: `LazyTool/Views/Discussion/DiscussionListItem.swift`
- Modify: `LazyTool/Views/Tasks/TaskListItem.swift`

- [ ] **Step 1: Refresh `DeviceListItem.swift`**

Keep the existing public initializer and behavior. Update row geometry to:

```swift
.padding(.horizontal, 12)
.frame(height: 58)
.background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
.clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
.overlay {
    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
        .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
}
```

Use `Theme.rowTitleFont()` for device name, `Theme.metadataFont()` for metrics, and `StatusPill(device.isOnline ? "在线" : "离线", color: device.isOnline ? Theme.success : Theme.textTertiary)` for status in the expanded row.

- [ ] **Step 2: Refresh `RuleListItem.swift`**

Use the same selected row surface as device rows. Expanded rows should show:

```swift
Image(systemName: rule.isEnabled ? "bolt.fill" : "bolt.slash")
StatusPill(rule.isEnabled ? "启用" : "停用", color: rule.isEnabled ? Theme.success : Theme.textTertiary)
```

Keep `rule.name` and `rule.triggerSummary` line-limited to one line.

- [ ] **Step 3: Refresh `DiscussionListItem.swift`**

Use the same row surface. Keep existing status mapping, but render `statusLabel` with `StatusPill(statusLabel, color: statusColor)`.

The metadata line should include:

```swift
Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
```

with `Theme.metadataFont()` and `Theme.textTertiary`.

- [ ] **Step 4: Refresh `TaskListItem.swift`**

Use the same row surface. Add `StatusPill(sourceLabel, color: Theme.textTertiary)` and keep status icon color mapping.

- [ ] **Step 5: Build**

Run:

```bash
swift build
```

Expected: no list-row compile errors.

- [ ] **Step 6: Commit**

Run:

```bash
git add LazyTool/Views/Devices/DeviceListItem.swift LazyTool/Views/Rules/RuleListItem.swift LazyTool/Views/Discussion/DiscussionListItem.swift LazyTool/Views/Tasks/TaskListItem.swift
git commit -m "style(macos): unify list rows"
```

Expected: commit contains only list item files.

## Task 4: Detail Pages And Settings

**Files:**
- Modify: `LazyTool/Views/Devices/DeviceDetailView.swift`
- Modify: `LazyTool/Views/Tasks/TaskDetailView.swift`
- Modify: `LazyTool/Views/Settings/SettingsView.swift`

- [ ] **Step 1: Refresh `DeviceDetailView.swift`**

Keep public API unchanged. Change the root background to `Theme.workspace`, add `headerSection.feishuPanel()`, and wrap metric/app sections in panels.

Use `StatusPill(isOnline ? "在线" : "离线", color: isOnline ? Theme.success : Theme.textTertiary, icon: isOnline ? "checkmark.circle.fill" : "minus.circle")` for status.

Metric cards should be flexible:

```swift
.frame(maxWidth: .infinity, minHeight: 76)
.background(Theme.raisedBackground)
.clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
.overlay {
    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
        .stroke(Theme.separator, lineWidth: Theme.hairline)
}
```

`AppRow` should use a white or raised row surface and the existing kill behavior unchanged.

- [ ] **Step 2: Refresh `TaskDetailView.swift`**

Add a header with task name, status pill, and source pill. Use a white panel around log content. Keep monospaced log text and add an empty log state:

```swift
Text("暂无执行日志")
    .font(.system(size: 12))
    .foregroundStyle(Theme.textTertiary)
    .frame(maxWidth: .infinity, minHeight: 120)
    .background(Theme.raisedBackground)
    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
```

- [ ] **Step 3: Refresh `SettingsView.swift`**

Use `Theme.workspace` as root background. Add a page header:

```swift
VStack(alignment: .leading, spacing: 4) {
    Text("设置")
        .font(.system(size: 18, weight: .semibold))
        .foregroundStyle(Theme.textPrimary)
    Text("管理启动、服务、AI 提供商和通知偏好。")
        .font(.system(size: 12))
        .foregroundStyle(Theme.textTertiary)
}
```

Update `section` to use `.feishuPanel()` instead of `Theme.background`, and keep existing `@AppStorage` bindings unchanged.

- [ ] **Step 4: Build**

Run:

```bash
swift build
```

Expected: no compile errors in detail/settings views.

- [ ] **Step 5: Commit**

Run:

```bash
git add LazyTool/Views/Devices/DeviceDetailView.swift LazyTool/Views/Tasks/TaskDetailView.swift LazyTool/Views/Settings/SettingsView.swift
git commit -m "style(macos): polish detail pages"
```

Expected: commit contains only detail/settings files.

## Task 5: Chat, Discussion, Execution, And Menubar Polish

**Files:**
- Modify: `LazyTool/Views/Rules/RuleChatView.swift`
- Modify: `LazyTool/Views/Discussion/DiscussionChatView.swift`
- Modify: `LazyTool/Views/Discussion/ExecutionPanel.swift`
- Modify: `LazyTool/Views/MenuBar/MenuBarPanel.swift`

- [ ] **Step 1: Refresh `RuleChatView.swift`**

Add a top header with title `规则助手` and subtitle `用自然语言创建和调整自动化规则`. Use `Theme.workspace` for the scroll background. Give message bubbles rounded surfaces:

```swift
.padding(12)
.background(message.role == .user ? Theme.selectedBackground : Theme.cardBackground)
.clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
.overlay {
    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
        .stroke(message.role == .user ? Theme.primary.opacity(0.18) : Theme.separator, lineWidth: Theme.hairline)
}
```

Input bar should be a white bordered surface with the existing `TextField` and send action unchanged.

- [ ] **Step 2: Refresh `RuleCardPreview`**

Use `.feishuPanel(cornerRadius: Theme.cardRadius)`, `StatusPill(rule.isEnabled ? "启用" : "停用", color: rule.isEnabled ? Theme.success : Theme.textTertiary)`, and keep the existing "继续修改" and "确认创建" buttons.

- [ ] **Step 3: Refresh `DiscussionChatView.swift`**

Add a header panel with topic, participant/round metadata, and a compact consensus score block. Keep the existing message iteration and participant lookup.

Use a circular avatar, white message panels, and `StatusPill(role, color: Theme.textTertiary)` for participant roles.

- [ ] **Step 4: Refresh `ExecutionPanel.swift`**

Use `Theme.workspace` as root background. Convert `summaryColumn` and each `stepCard` to Feishu panels. Keep `refine()`, `execute()`, `toggleDevice(_:)`, and all state variables unchanged.

Use `StatusPill("共识已达成", color: Theme.success, icon: "checkmark.circle.fill")` in the summary.

- [ ] **Step 5: Refresh `MenuBarPanel.swift`**

Align surfaces and rows with the refreshed theme:

- Header background `Theme.panelBackground`.
- Device rows use `Theme.raisedBackground` on hover-free card surfaces.
- Footer uses `Theme.workspace`.
- Keep `openWindow(id: "main")` unchanged.

- [ ] **Step 6: Build**

Run:

```bash
swift build
```

Expected: no compile errors in chat, execution, or menubar views.

- [ ] **Step 7: Commit**

Run:

```bash
git add LazyTool/Views/Rules/RuleChatView.swift LazyTool/Views/Discussion/DiscussionChatView.swift LazyTool/Views/Discussion/ExecutionPanel.swift LazyTool/Views/MenuBar/MenuBarPanel.swift
git commit -m "style(macos): polish chat and execution views"
```

Expected: commit contains only chat, execution, and menubar files.

## Task 6: Full Verification And Visual Review

**Files:**
- No intended source edits unless verification reveals compile issues.

- [ ] **Step 1: Run tests**

Run:

```bash
swift test
```

Expected: existing tests pass. If tests fail due a visual-only compile issue, fix the source file and rerun. If tests fail due unrelated pre-existing app behavior, record the failure and do not change unrelated behavior.

- [ ] **Step 2: Run build**

Run:

```bash
swift build
```

Expected: build passes.

- [ ] **Step 3: Launch app for visual inspection if available**

Run:

```bash
swift run LazyTool
```

Expected: app launches. Check:

- Expanded navigation has app identity, selected state, and no clipped text.
- Collapsed navigation and list sidebars remain usable.
- List sidebar headers show title, count, and search affordance.
- Device, rule, discussion, and task rows use consistent spacing and selected state.
- Device detail, task detail, and settings use white panels over light gray workspace.
- Rule chat, discussion chat, and execution panel share the same visual language.
- Menubar panel still opens the main window.

- [ ] **Step 4: Final diff review**

Run:

```bash
git diff --stat HEAD
git diff -- LazyTool/Theme.swift LazyTool/Views
```

Expected: diff only contains intended visual refresh changes.

- [ ] **Step 5: Commit final fixes if any**

If Step 1-4 required fixes, run:

```bash
git add LazyTool/Theme.swift LazyTool/Views
git commit -m "fix(macos): address Feishu refresh verification"
```

Expected: commit only exists if verification required follow-up edits.
