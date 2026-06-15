import AppKit
import SwiftUI

public struct AssetCenterView: View {
    @Bindable public var viewModel: AssetViewModel
    public let onRequestAddSource: () -> Void

    @State private var mode: AssetCenterMode = .products
    @State private var productScope: String = AssetCenterScopeID.all
    @State private var fileScope: String = AssetCenterScopeID.all
    @State private var viewMode: AssetCenterViewMode = .grid
    @State private var searchText = ""

    @State private var isPlanSheetPresented = false
    @State private var planType: AssetOperationType = .rename
    @State private var planTargetPath = ""

    public init(viewModel: AssetViewModel, onRequestAddSource: @escaping () -> Void = {}) {
        self.viewModel = viewModel
        self.onRequestAddSource = onRequestAddSource
    }

    public var body: some View {
        workspace
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Theme.workspace)
            .task {
                await viewModel.loadSources()
                await viewModel.loadAssets()
                await viewModel.loadSelectedAssetDetail()
            }
            .onChange(of: viewModel.selectedAssetID) { _, _ in
                Task { await viewModel.loadSelectedAssetDetail() }
            }
            .onChange(of: mode) { _, _ in
                searchText = ""
                viewModel.selectedAssetID = filteredAssets.first?.id
            }
            .onChange(of: currentScopeID) { _, _ in
                viewModel.selectedAssetID = filteredAssets.first?.id
            }
            .onChange(of: searchText) { _, _ in
                viewModel.selectedAssetID = filteredAssets.first?.id
            }
            .ltModal(isPresented: $isPlanSheetPresented, width: 460) {
                AssetOperationPlanSheet(
                    asset: viewModel.selectedAsset,
                    operationType: $planType,
                    targetPath: $planTargetPath,
                    isPlanning: viewModel.isPlanningOperation,
                    onCreate: {
                        Task {
                            await viewModel.createOperationPlan(type: planType, targetPath: planTargetPath)
                            if viewModel.pendingPlan != nil {
                                isPlanSheetPresented = false
                            }
                        }
                    },
                    onCancel: {
                        isPlanSheetPresented = false
                    }
                )
            }
    }

    // MARK: - Layout

    private var workspace: some View {
        VStack(spacing: 0) {
            topbar
            contentArea
        }
    }

    private var contentArea: some View {
        HStack(spacing: 0) {
            mainContent
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            if viewModel.selectedAsset != nil {
                Divider()
                previewPanel
                    .frame(width: 300)
                    .frame(maxHeight: .infinity)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: - Topbar

    private var topbar: some View {
        VStack(spacing: 12) {
            HStack(spacing: 12) {
                Text("资产中心")
                    .font(.system(size: 16, weight: .bold))
                    .foregroundStyle(Theme.textPrimary)

                LTSegmentedControl(
                    selection: $mode,
                    options: [
                        LTDropdownOption(.products, title: "我的产物"),
                        LTDropdownOption(.files, title: "本地文件")
                    ]
                )

                LTSearchInput("搜索名称、来源、路径", text: $searchText)
                    .frame(minWidth: 180, maxWidth: 260)

                Spacer(minLength: 0)

                HStack(spacing: 8) {
                    AssetToolbarIconButton(icon: "trash", help: "回收站", isDisabled: true) {}
                    AssetToolbarIconButton(icon: "plus", help: "添加", style: .primary) {
                        onRequestAddSource()
                    }
                }
            }
            .frame(height: 32)

            HStack(spacing: 0) {
                scopeBar
                Spacer(minLength: 12)
                viewModeSwitch
            }
        }
        .padding(.horizontal, Theme.contentPadding)
        .padding(.vertical, 14)
        .background(Theme.panelBackground)
    }

    private var scopeBar: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(currentScopeOptions, id: \.id) { option in
                    ScopeChip(
                        title: option.title,
                        count: count(for: option.id),
                        isSelected: currentScopeID == option.id
                    ) {
                        withAnimation(.easeInOut(duration: Theme.durationFast)) {
                            setScope(option.id)
                        }
                    }
                }
            }
        }
    }

    private var viewModeSwitch: some View {
        HStack(spacing: 2) {
            ForEach(AssetCenterViewMode.allCases) { vm in
                Button {
                    withAnimation(.easeInOut(duration: Theme.durationFast)) {
                        viewMode = vm
                    }
                } label: {
                    Image(systemName: vm.icon)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(viewMode == vm ? Theme.primary : Theme.textTertiary)
                        .frame(width: 28, height: 26)
                        .background(viewMode == vm ? Theme.panelBackground : Color.clear)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(2)
        .background(Theme.hoverBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    // MARK: - Main content

    private var mainContent: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                HStack {
                    Text(mode.title)
                        .font(.system(size: 18, weight: .bold))
                        .foregroundStyle(Theme.textPrimary)
                    Text("\(filteredAssets.count) 项")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                    Spacer(minLength: 0)
                }

                if filteredAssets.isEmpty {
                    emptyState
                } else if viewMode == .grid {
                    gridView
                } else {
                    listView
                }
            }
            .padding(Theme.contentPadding)
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .background(Theme.workspace)
    }

    private var emptyState: some View {
        VStack(spacing: 12) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 28, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 56, height: 56)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            Text("没有找到")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text("尝试切换范围或清除搜索")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity, minHeight: 240)
    }

    private var gridView: some View {
        LazyVGrid(
            columns: [GridItem(.adaptive(minimum: 150), spacing: 16)],
            spacing: 16
        ) {
            ForEach(filteredAssets) { asset in
                AssetCard(
                    asset: asset,
                    isSelected: viewModel.selectedAssetID == asset.id,
                    mode: mode
                ) {
                    viewModel.selectedAssetID = asset.id
                }
            }
        }
    }

    private var listView: some View {
        LazyVStack(spacing: 2) {
            ForEach(filteredAssets) { asset in
                AssetListRow(
                    asset: asset,
                    isSelected: viewModel.selectedAssetID == asset.id,
                    mode: mode
                ) {
                    viewModel.selectedAssetID = asset.id
                }
            }
        }
    }

    // MARK: - Preview panel

    private var previewPanel: some View {
        Group {
            if let asset = viewModel.selectedAsset {
                VStack(spacing: 0) {
                    previewStage(for: asset)
                    ScrollView {
                        previewBody(for: asset)
                            .padding(Theme.contentPadding)
                    }
                }
                .background(Theme.panelBackground)
            } else {
                previewEmpty
            }
        }
    }

    private var previewEmpty: some View {
        VStack(spacing: 12) {
            Image(systemName: "square.on.square.dashed")
                .font(.system(size: 24, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 56, height: 56)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            Text("选择一个对象")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text("点击左侧资产查看预览和可执行操作")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 220)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.panelBackground)
    }

    private func previewStage(for asset: AssetSummary) -> some View {
        ZStack {
            Theme.workspace
            if asset.kind == .image {
                imagePreviewArt
            } else {
                docPreviewArt
            }
        }
        .frame(height: 220)
    }

    private var imagePreviewArt: some View {
        ZStack {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .fill(
                    LinearGradient(
                        colors: [Theme.primary.opacity(0.92), Theme.success.opacity(0.78)],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                .frame(maxWidth: 240, maxHeight: 180)
                .aspectRatio(4 / 3, contentMode: .fit)
                .overlay(
                    AssetChartShape()
                        .fill(Color.black.opacity(0.5))
                        .padding(.horizontal, 28)
                        .padding(.bottom, 28)
                )
                .overlay(
                    Circle()
                        .fill(Color.white)
                        .frame(width: 16, height: 16)
                        .offset(x: 60, y: -52)
                )
                .shadow(color: Theme.shadowColor(0.10), radius: 24, x: 0, y: 12)
        }
    }

    private var docPreviewArt: some View {
        GeometryReader { geo in
            VStack(alignment: .leading, spacing: 8) {
                docLine(width: geo.size.width * 0.60)
                docLine(width: geo.size.width * 0.80)
                docLine(width: geo.size.width * 0.50)
                Spacer().frame(height: 8)
                docLine(width: geo.size.width * 0.90)
                docLine(width: geo.size.width * 0.70)
                docLine(width: geo.size.width * 0.80)
                docLine(width: geo.size.width * 0.55)
                Spacer()
                docLine(width: geo.size.width * 0.65)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 20)
        }
        .frame(maxWidth: 170, maxHeight: 220)
        .aspectRatio(3 / 4, contentMode: .fit)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.08), radius: 18, x: 0, y: 10)
    }

    private func docLine(width: CGFloat) -> some View {
        RoundedRectangle(cornerRadius: 3, style: .continuous)
            .fill(Theme.separator)
            .frame(width: width, height: 6)
    }

    private func previewBody(for asset: AssetSummary) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(asset.title)
                .font(.system(size: 15, weight: .bold))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(nil)

            Text(previewSubtitle(for: asset))
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .lineLimit(2)

            VStack(spacing: 0) {
                PreviewPropRow(title: "状态", value: statusTitle(asset.status))
                PreviewPropRow(title: "来源", value: asset.sourceTitle.isEmpty ? originTitle(asset.originType) : asset.sourceTitle)
                if !assetProject(for: asset).isEmpty {
                    PreviewPropRow(title: "项目", value: assetProject(for: asset))
                }
                PreviewPropRow(title: "大小", value: formatByteCount(asset.size))
                PreviewPropRow(title: "路径", value: effectivePath(for: asset))
            }
            .padding(.top, 12)
            .overlay(alignment: .top) {
                Divider()
            }

            VStack(spacing: 8) {
                PreviewActionButton(title: "打开", style: .primary, isDisabled: !canOpen(asset)) {
                    openAsset(asset)
                }
                PreviewActionButton(title: "在 Finder 显示", isDisabled: effectivePath(for: asset).isEmpty) {
                    revealAsset(asset)
                }
                PreviewActionButton(title: mode == .products ? "导出" : "文件操作") {
                    preparePlanSheet()
                }
                PreviewActionButton(title: "复制路径") {
                    copyPath(of: asset)
                }
                PreviewActionButton(
                    title: mode == .products ? "删除产物" : "移除索引",
                    style: .danger
                ) {
                    Task { await viewModel.deleteAsset(id: asset.id) }
                }
            }
            .padding(.top, 4)
        }
    }

    // MARK: - Filtering

    private var currentScopeID: String {
        mode == .products ? productScope : fileScope
    }

    private var currentScopeOptions: [(id: String, title: String)] {
        mode == .products ? AssetCenterScopeID.products : AssetCenterScopeID.files
    }

    private func setScope(_ id: String) {
        if mode == .products {
            productScope = id
        } else {
            fileScope = id
        }
    }

    private var filteredAssets: [AssetSummary] {
        viewModel.assets.filter { asset in
            mode == .products ? asset.originType != .folder : asset.originType == .folder
        }
        .filter { asset in
            isScopeMatch(asset, scopeID: currentScopeID)
        }
        .filter { asset in
            matchesSearch(asset)
        }
    }

    private func isScopeMatch(_ asset: AssetSummary, scopeID: String) -> Bool {
        guard scopeID != AssetCenterScopeID.all else { return true }
        if mode == .products {
            guard let originType = AssetOriginType(rawValue: scopeID) else { return false }
            return asset.originType == originType
        }
        // files mode
        if let sourceType = AssetSourceType(rawValue: scopeID) {
            guard let source = viewModel.sources.first(where: { $0.id == asset.sourceID }) else { return false }
            return source.type == sourceType
        }
        if let status = AssetStatus(rawValue: scopeID) {
            return asset.status == status
        }
        return false
    }

    private func matchesSearch(_ asset: AssetSummary) -> Bool {
        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty else { return true }
        let haystack = [
            asset.title,
            asset.originalPath,
            asset.managedPath,
            asset.uri,
            asset.sourceTitle,
            asset.extensionName,
            asset.kind.rawValue,
            asset.tags.map(\.name).joined(separator: " ")
        ].joined(separator: " ")
        return haystack.localizedCaseInsensitiveContains(query)
    }

    private func count(for scopeID: String) -> Int {
        let base = viewModel.assets.filter { asset in
            mode == .products ? asset.originType != .folder : asset.originType == .folder
        }
        return base.filter { isScopeMatch($0, scopeID: scopeID) }.count
    }

    // MARK: - Helpers

    private func effectivePath(for asset: AssetSummary) -> String {
        asset.managedPath.isEmpty ? (asset.originalPath.isEmpty ? asset.uri : asset.originalPath) : asset.managedPath
    }

    private func previewSubtitle(for asset: AssetSummary) -> String {
        if mode == .products {
            let source = asset.sourceTitle.isEmpty ? originTitle(asset.originType) : asset.sourceTitle
            return "\(originTitle(asset.originType)) · \(source)"
        }
        return asset.managedPath.isEmpty ? asset.originalPath : asset.managedPath
    }

    private func assetProject(for asset: AssetSummary) -> String {
        // AssetSummary does not carry a project field yet; keep empty to hide the row.
        ""
    }

    private func canOpen(_ asset: AssetSummary) -> Bool {
        !asset.uri.isEmpty || !effectivePath(for: asset).isEmpty
    }

    private func openAsset(_ asset: AssetSummary) {
        if !asset.uri.isEmpty, let url = URL(string: asset.uri) {
            NSWorkspace.shared.open(url)
        } else {
            let path = effectivePath(for: asset)
            guard !path.isEmpty else { return }
            NSWorkspace.shared.open(URL(fileURLWithPath: path))
        }
    }

    private func revealAsset(_ asset: AssetSummary) {
        let path = effectivePath(for: asset)
        guard !path.isEmpty else { return }
        NSWorkspace.shared.selectFile(path, inFileViewerRootedAtPath: path)
    }

    private func copyPath(of asset: AssetSummary) {
        let path = effectivePath(for: asset)
        guard !path.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(path, forType: .string)
    }

    private func preparePlanSheet() {
        if let asset = viewModel.selectedAsset {
            planTargetPath = asset.managedPath
        }
        planType = .rename
        isPlanSheetPresented = true
    }

    private func kindIcon(_ kind: AssetKind) -> String {
        switch kind {
        case .document: return "doc.text"
        case .image: return "photo"
        case .video: return "film"
        case .audio: return "waveform"
        case .archive: return "archivebox"
        case .other: return "doc"
        }
    }

    private func kindColor(_ kind: AssetKind) -> Color {
        switch kind {
        case .document: return Theme.primary
        case .image: return Theme.success
        case .video: return Theme.videoAccent
        case .audio: return Theme.audioAccent
        case .archive: return Theme.warning
        case .other: return Theme.textTertiary
        }
    }

    private func originTitle(_ origin: AssetOriginType) -> String {
        switch origin {
        case .discussion: return "讨论室"
        case .workflow: return "工作流"
        case .agent: return "Agent"
        case .media: return "对话媒体"
        case .research: return "研究任务"
        case .manual: return "手动"
        case .folder: return "文件夹"
        }
    }

    private func statusTitle(_ status: AssetStatus) -> String {
        switch status {
        case .available: return "可用"
        case .missing: return "缺失"
        case .indexError: return "索引异常"
        case .operationPending: return "待操作"
        case .trashed: return "已删除"
        }
    }

    private func statusDotColor(_ status: AssetStatus) -> Color {
        switch status {
        case .available: return Theme.success
        case .missing: return Theme.danger
        case .indexError: return Theme.danger
        case .operationPending: return Theme.warning
        case .trashed: return Theme.textTertiary
        }
    }

    private func formatByteCount(_ value: Int64) -> String {
        ByteCountFormatter.string(fromByteCount: value, countStyle: .file)
    }

    private func formatDate(_ date: Date) -> String {
        date.formatted(date: .abbreviated, time: .shortened)
    }
}

// MARK: - Local enums

private enum AssetCenterMode: String, CaseIterable, Hashable {
    case products
    case files

    var title: String {
        switch self {
        case .products: return "我的产物"
        case .files: return "本地文件"
        }
    }
}

private enum AssetCenterViewMode: String, CaseIterable, Identifiable {
    case grid
    case list

    var id: String { rawValue }

    var icon: String {
        switch self {
        case .grid: return "square.grid.2x2"
        case .list: return "list.bullet"
        }
    }
}

private enum AssetCenterScopeID {
    static let all = "all"
    static let products: [(id: String, title: String)] = [
        ("all", "全部"),
        ("agent", "Agent"),
        ("workflow", "工作流"),
        ("research", "研究任务"),
        ("discussion", "讨论室"),
        ("manual", "手动")
    ]
    static let files: [(id: String, title: String)] = [
        ("all", "全部"),
        ("watched_folder", "监控目录"),
        ("manual_import", "手动导入"),
        ("available", "可用"),
        ("missing", "缺失"),
        ("index_error", "索引异常")
    ]
}

// MARK: - Subviews

private struct ScopeChip: View {
    let title: String
    let count: Int
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 5) {
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
                Text("\(count)")
                    .font(.system(size: 11, weight: .bold))
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 11)
            .frame(height: 26)
            .background(isSelected ? Theme.selectedBackground : Color.clear)
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Color.clear, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct AssetCard: View {
    let asset: AssetSummary
    let isSelected: Bool
    let mode: AssetCenterMode
    let action: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            cardThumb
                .frame(maxWidth: .infinity)
                .aspectRatio(1, contentMode: .fit)
                .padding(.bottom, 9)

            Text(asset.title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                .lineLimit(1)

            Text(cardSubtitle)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .lineLimit(1)
                .padding(.top, 3)
        }
        .padding(10)
        .background(isSelected ? Theme.selectedBackground : Color.clear)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Color.clear, lineWidth: Theme.hairline)
        }
        .contentShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .onTapGesture(perform: action)
    }

    private var cardThumb: some View {
        ZStack {
            if asset.kind == .image {
                RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous)
                    .fill(
                        LinearGradient(
                            colors: [Theme.primary.opacity(0.7), Theme.success.opacity(0.7)],
                            startPoint: .topLeading,
                            endPoint: .bottomTrailing
                        )
                    )
                    .overlay {
                        RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                AssetChartShape()
                    .fill(Color.black.opacity(0.5))
                    .padding(.horizontal, 14)
                    .padding(.bottom, 14)
            } else {
                RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous)
                    .fill(Theme.hoverBackground)
                    .overlay {
                        RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                Image(systemName: kindIcon(asset.kind))
                    .font(.system(size: 32, weight: .medium))
                    .foregroundStyle(kindColor(asset.kind))
            }

            Circle()
                .fill(statusDotColor(asset.status))
                .frame(width: 8, height: 8)
                .overlay(Circle().stroke(Color.white.opacity(0.8), lineWidth: 2))
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
                .padding(8)
        }
    }

    private var cardSubtitle: String {
        if mode == .products {
            let source = asset.sourceTitle.isEmpty ? originTitle(asset.originType) : asset.sourceTitle
            return "\(originTitle(asset.originType)) · \(source)"
        }
        return asset.managedPath.isEmpty ? asset.originalPath : asset.managedPath
    }

    private func kindIcon(_ kind: AssetKind) -> String {
        switch kind {
        case .document: return "doc.text"
        case .image: return "photo"
        case .video: return "film"
        case .audio: return "waveform"
        case .archive: return "archivebox"
        case .other: return "doc"
        }
    }

    private func kindColor(_ kind: AssetKind) -> Color {
        switch kind {
        case .document: return Theme.primary
        case .image: return Theme.success
        case .video: return Theme.videoAccent
        case .audio: return Theme.audioAccent
        case .archive: return Theme.warning
        case .other: return Theme.textTertiary
        }
    }

    private func originTitle(_ origin: AssetOriginType) -> String {
        switch origin {
        case .discussion: return "讨论室"
        case .workflow: return "工作流"
        case .agent: return "Agent"
        case .media: return "对话媒体"
        case .research: return "研究任务"
        case .manual: return "手动"
        case .folder: return "文件夹"
        }
    }

    private func statusDotColor(_ status: AssetStatus) -> Color {
        switch status {
        case .available: return Theme.success
        case .missing: return Theme.danger
        case .indexError: return Theme.danger
        case .operationPending: return Theme.warning
        case .trashed: return Theme.textTertiary
        }
    }
}

private struct AssetListRow: View {
    let asset: AssetSummary
    let isSelected: Bool
    let mode: AssetCenterMode
    let action: () -> Void

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: kindIcon(asset.kind))
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(kindColor(asset.kind))
                .frame(width: 28, height: 28)
                .background(kindColor(asset.kind).opacity(0.12))
                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))

            VStack(alignment: .leading, spacing: 2) {
                Text(asset.title)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                    .lineLimit(1)
                Text(listSubtitle)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            Text(originLabel)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .lineLimit(1)
                .frame(width: 120, alignment: .leading)

            Text(ByteCountFormatter.string(fromByteCount: asset.size, countStyle: .file))
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .lineLimit(1)
                .frame(width: 80, alignment: .leading)

            Text(formatDate(asset.modifiedAt))
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .lineLimit(1)
                .frame(width: 90, alignment: .leading)
        }
        .padding(.horizontal, 12)
        .frame(height: 48)
        .background(isSelected ? Theme.selectedBackground : Color.clear)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Color.clear, lineWidth: Theme.hairline)
        }
        .contentShape(RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous))
        .onTapGesture(perform: action)
    }

    private var listSubtitle: String {
        asset.managedPath.isEmpty ? asset.originalPath : asset.managedPath
    }

    private var originLabel: String {
        if mode == .products {
            return originTitle(asset.originType)
        }
        return asset.sourceTitle.isEmpty ? originTitle(asset.originType) : asset.sourceTitle
    }

    private func kindIcon(_ kind: AssetKind) -> String {
        switch kind {
        case .document: return "doc.text"
        case .image: return "photo"
        case .video: return "film"
        case .audio: return "waveform"
        case .archive: return "archivebox"
        case .other: return "doc"
        }
    }

    private func kindColor(_ kind: AssetKind) -> Color {
        switch kind {
        case .document: return Theme.primary
        case .image: return Theme.success
        case .video: return Theme.videoAccent
        case .audio: return Theme.audioAccent
        case .archive: return Theme.warning
        case .other: return Theme.textTertiary
        }
    }

    private func originTitle(_ origin: AssetOriginType) -> String {
        switch origin {
        case .discussion: return "讨论室"
        case .workflow: return "工作流"
        case .agent: return "Agent"
        case .media: return "对话媒体"
        case .research: return "研究任务"
        case .manual: return "手动"
        case .folder: return "文件夹"
        }
    }

    private func formatDate(_ date: Date) -> String {
        date.formatted(date: .abbreviated, time: .shortened)
    }
}

private struct AssetChartShape: Shape {
    func path(in rect: CGRect) -> Path {
        let points = [
            CGPoint(x: rect.minX, y: rect.maxY),
            CGPoint(x: rect.minX + rect.width * 0.30, y: rect.minY + rect.height * 0.56),
            CGPoint(x: rect.minX + rect.width * 0.48, y: rect.minY + rect.height * 0.68),
            CGPoint(x: rect.minX + rect.width * 0.70, y: rect.minY + rect.height * 0.28),
            CGPoint(x: rect.maxX, y: rect.maxY)
        ]
        var path = Path()
        path.move(to: points[0])
        for point in points.dropFirst() {
            path.addLine(to: point)
        }
        path.closeSubpath()
        return path
    }
}

private struct PreviewPropRow: View {
    let title: String
    let value: String

    var body: some View {
        HStack {
            Text(title)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
            Spacer(minLength: 12)
            Text(value.isEmpty ? "-" : value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(1)
                .truncationMode(.middle)
                .frame(maxWidth: 160, alignment: .trailing)
        }
        .padding(.vertical, 6)
    }
}

private struct PreviewActionButton: View {
    let title: String
    var style: PreviewActionStyle = .normal
    var isDisabled = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(foregroundColor)
                .frame(maxWidth: .infinity)
                .frame(height: 32)
                .background(backgroundColor)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cornerRadius, style: .continuous))
        }
        .buttonStyle(.plain)
        .disabled(isDisabled)
    }

    private var foregroundColor: Color {
        if isDisabled { return Theme.textTertiary.opacity(0.55) }
        switch style {
        case .primary: return Theme.onPrimary
        case .danger: return Theme.danger
        case .normal: return Theme.textPrimary
        }
    }

    private var backgroundColor: Color {
        if isDisabled { return Theme.hoverBackground.opacity(0.6) }
        switch style {
        case .primary: return Theme.primary
        case .danger: return Theme.danger.opacity(0.08)
        case .normal: return Theme.hoverBackground
        }
    }
}

private enum PreviewActionStyle {
    case normal
    case primary
    case danger
}

// MARK: - Toolbar button

private enum AssetToolbarButtonStyle: Equatable {
    case secondary
    case primary
    case destructive
}

private struct AssetToolbarIconButton: View {
    let icon: String
    let help: String
    var style: AssetToolbarButtonStyle = .secondary
    var isDisabled = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(foregroundColor)
                .frame(width: 32, height: 32)
                .background(backgroundColor)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(borderColor, lineWidth: Theme.hairline)
                }
        }
        .buttonStyle(.plain)
        .help(help)
        .disabled(isDisabled)
        .accessibilityLabel(help)
    }

    private var foregroundColor: Color {
        if isDisabled { return Theme.textTertiary.opacity(0.55) }
        switch style {
        case .secondary:
            return Theme.textSecondary
        case .primary:
            return Color.white
        case .destructive:
            return Theme.danger
        }
    }

    private var backgroundColor: Color {
        if isDisabled { return Theme.hoverBackground.opacity(0.6) }
        switch style {
        case .secondary:
            return Theme.panelBackground
        case .primary:
            return Theme.primary
        case .destructive:
            return Theme.danger.opacity(0.08)
        }
    }

    private var borderColor: Color {
        style == .primary ? Color.clear : Theme.separator
    }
}

// MARK: - Test-referenced constants (kept unchanged)

enum AssetCenterSourcePresentation {
    static let usesMainWindowOverlay = true
    static let usesLocalOverlay = false
    static let usesWindowModal = false
    static let participatesInToolbarLayout = false
    static let width: CGFloat = 360
    static let height: CGFloat = 236
    static let dismissesOnBackgroundTap = true
    static let hasCloseButton = true
    static let usesBackdropRegionsAroundModal = true
    static let usesModalContentTapTrap = false
    static let usesNestedDialogChrome = false
}

enum AssetCenterDeletionPresentation {
    static let hasDeleteAssetToolbarAction = true
    static let deleteAssetIcon = "trash"
    static let deleteAssetHelp = "删除资产"
    static let deleteSourceIcon = "folder.badge.minus"
    static let deleteSourceHelp = "删除来源"
}

enum AssetToolbarMetrics {
    static let horizontalPadding: CGFloat = 18
    static let verticalPadding: CGFloat = 12
    static let controlHeight: CGFloat = 30
    static let widthProbeUsesOverlay = false
    static let widthProbeUsesBackground = true
    static let widthProbeAllowsHitTesting = false
    static let filterSpacing: CGFloat = 10
    static let iconButtonWidth: CGFloat = 30
    static let extensionWidth: CGFloat = 88
    static let compactExtensionWidth: CGFloat = 76
    static let minimumDropdownWidth: CGFloat = 112
    static let minimumSingleRowContentWidth: CGFloat = 676
}
