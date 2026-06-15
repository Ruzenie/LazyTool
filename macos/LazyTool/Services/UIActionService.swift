import Foundation

/// Performs in-app UI actions received from the Go backend.
///
/// The backend cannot manipulate SwiftUI directly, so it broadcasts `ui.action`
/// events over WebSocket; this service maps those events to `AppState` changes.
public final class UIActionService {
    /// Maps stable English keys used by the backend to the Chinese raw values of
    /// `NavigationPage`.
    private static let pageMapping: [String: NavigationPage] = [
        "home": .home,
        "devices": .devices,
        "assets": .assets,
        "rules": .rules,
        "discussion": .discussion,
        "agents": .agents,
        "tasks": .tasks,
        "settings": .settings,
    ]

    private static let settingsCategoryMapping: [String: SettingsCategory] = [
        "general": .general,
        "api": .api,
        "agent_library": .agentLibrary,
        "agent-library": .agentLibrary,
        "backend": .backend,
        "notifications": .notifications,
        "about": .about,
    ]

    public init() {}

    @MainActor
    public func handle(_ event: WebSocketClient.UIActionEvent, appState: AppState) {
        switch event.action {
        case "ui.navigate_to":
            navigate(to: event.target, appState: appState)
        case "ui.workflow.create":
            createWorkflow(description: event.params?["description"] ?? event.target, appState: appState)
        case "ui.workflow.run":
            runWorkflow(id: event.target, appState: appState)
        case "ui.rule.create":
            createRule(description: event.params?["description"] ?? event.target, appState: appState)
        case "ui.rule.toggle":
            toggleRule(id: event.target, appState: appState)
        case "ui.settings.add_provider":
            addProvider(params: event.params ?? [:], appState: appState)
        case "ui.settings.navigate":
            navigateSettings(to: event.target, appState: appState)
        case "ui.asset.delete":
            deleteAsset(id: event.target, appState: appState)
        case "ui.asset.reindex":
            reindexAssets(sourceID: event.target, appState: appState)
        default:
            appState.showToast("未知 UI 动作: \(event.action)", level: .warning)
        }
    }

    @MainActor
    private func navigate(to target: String, appState: AppState) {
        let key = target.lowercased().trimmingCharacters(in: .whitespaces)
        guard let page = Self.pageMapping[key] else {
            appState.showToast("未知页面: \(target)", level: .error)
            return
        }
        appState.currentPage = page
        notifySuccess("已切换页面", message: page.title, appState: appState)
    }

    @MainActor
    private func createWorkflow(description: String, appState: AppState) {
        appState.currentPage = .rules
        Task {
            await appState.workflowVM.createWorkflowFromDescription(description)
        }
        notifySuccess("正在创建工作流", message: description, appState: appState)
    }

    @MainActor
    private func runWorkflow(id: String, appState: AppState) {
        appState.currentPage = .rules
        Task {
            await appState.workflowVM.runWorkflow(id: id)
        }
        notifySuccess("正在运行工作流", message: id, appState: appState)
    }

    @MainActor
    private func createRule(description: String, appState: AppState) {
        appState.currentPage = .rules
        appState.ruleVM.startNewRule(with: description)
        notifySuccess("正在创建规则", message: description, appState: appState)
    }

    @MainActor
    private func toggleRule(id: String, appState: AppState) {
        guard let rule = appState.ruleVM.rules.first(where: { $0.id == id }) else {
            appState.showToast("未找到规则 \(id)", level: .error)
            return
        }
        appState.ruleVM.toggleRule(id: id)
        let status = rule.isEnabled ? "已停用" : "已启用"
        notifySuccess("\(status)规则", message: rule.name, appState: appState)
    }

    @MainActor
    private func addProvider(params: [String: String], appState: AppState) {
        let name = params["name"] ?? ""
        let apiKey = params["api_key"] ?? params["apikey"] ?? ""
        let baseURL = params["base_url"] ?? params["baseurl"] ?? ""
        let model = params["model"] ?? ""

        guard !name.isEmpty, !apiKey.isEmpty, !baseURL.isEmpty, !model.isEmpty else {
            appState.showToast("添加 Provider 需要 name、api_key、base_url、model", level: .error)
            return
        }
        appState.currentPage = .settings
        appState.selectedSettingsCategory = .api
        Task {
            await appState.addProvider(name: name, apiKey: apiKey, baseURL: baseURL, defaultModel: model)
        }
        notifySuccess("正在添加 Provider", message: name, appState: appState)
    }

    @MainActor
    private func navigateSettings(to target: String, appState: AppState) {
        let key = target.lowercased().trimmingCharacters(in: .whitespaces)
        guard let category = Self.settingsCategoryMapping[key] else {
            appState.showToast("未知设置分类: \(target)", level: .error)
            return
        }
        appState.currentPage = .settings
        appState.selectedSettingsCategory = category
        notifySuccess("已切换到设置", message: category.rawValue, appState: appState)
    }

    @MainActor
    private func deleteAsset(id: String, appState: AppState) {
        guard !id.isEmpty else {
            appState.showToast("asset_id 不能为空", level: .error)
            return
        }
        appState.currentPage = .assets
        Task {
            await appState.assetVM.deleteAsset(id: id)
        }
        notifySuccess("已删除资产", message: id, appState: appState)
    }

    @MainActor
    private func reindexAssets(sourceID: String, appState: AppState) {
        appState.currentPage = .assets
        Task {
            if sourceID.isEmpty {
                for source in appState.assetVM.sources {
                    await appState.assetVM.scanSource(id: source.id)
                }
            } else {
                await appState.assetVM.scanSource(id: sourceID)
            }
        }
        if sourceID.isEmpty {
            notifySuccess("正在重新索引全部资产源", message: "", appState: appState)
        } else {
            notifySuccess("正在重新索引资产源", message: sourceID, appState: appState)
        }
    }

    @MainActor
    private func notifySuccess(_ title: String, message: String, appState: AppState) {
        appState.addNotification(
            title: title,
            message: message,
            level: .success,
            sendSystemNotification: false
        )
    }
}

public extension NavigationPage {
    var title: String { rawValue }
}
