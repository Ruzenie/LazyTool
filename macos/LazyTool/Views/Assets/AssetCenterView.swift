import SwiftUI

public struct AssetCenterView: View {
    @Bindable public var viewModel: AssetViewModel
    @State private var selectedTab: AssetCenterTab = .overview
    @State private var isPlanSheetPresented = false
    @State private var isSourceFormPresented = false
    @State private var planType: AssetOperationType = .rename
    @State private var planTargetPath = ""
    @State private var newSourceTitle = ""
    @State private var newSourcePath = ""
    @State private var newSourceType: AssetSourceType = .watchedFolder
    @State private var toolbarWidth: CGFloat = 0

    public init(viewModel: AssetViewModel) {
        self.viewModel = viewModel
    }

    public var body: some View {
        detailArea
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

    private var sourceCreateForm: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("添加文件来源")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)

            LTSegmentedControl(
                selection: $newSourceType,
                options: [
                    LTDropdownOption(.generated, title: "托管资产"),
                    LTDropdownOption(.manualImport, title: "手动导入"),
                    LTDropdownOption(.watchedFolder, title: "监控目录")
                ]
            )

            LTTextInput("名称", text: $newSourceTitle)

            LTTextInput("跨平台路径，例如 /home/me/Downloads 或 D:\\Work", text: $newSourcePath)

            Button {
                Task {
                    await viewModel.createSource(title: newSourceTitle, path: newSourcePath, type: newSourceType)
                    if viewModel.errorMessage == nil {
                        newSourceTitle = ""
                        newSourcePath = ""
                        isSourceFormPresented = false
                    }
                }
            } label: {
                Label("添加来源", systemImage: "plus")
                    .font(.system(size: 12, weight: .semibold))
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .tint(Theme.primary)
            .disabled(newSourceTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || newSourcePath.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding(12)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var detailArea: some View {
        VStack(spacing: 0) {
            toolbar
            Divider()
            if let asset = viewModel.selectedAsset {
                ScrollView {
                    VStack(alignment: .leading, spacing: 16) {
                        assetHeader(asset)
                        LTSegmentedControl(
                            selection: $selectedTab,
                            options: AssetCenterTab.allCases.map { LTDropdownOption($0, title: $0.title) },
                            width: 360
                        )

                        switch selectedTab {
                        case .overview:
                            overview(asset)
                        case .metadata:
                            metadataPanel
                        case .activity:
                            activityPanel
                        }

                        if let pendingPlan = viewModel.pendingPlan {
                            pendingPlanPanel(pendingPlan)
                        }
                    }
                    .padding(22)
                    .frame(maxWidth: .infinity, alignment: .topLeading)
                }
            } else {
                EmptyStateView(
                    icon: "shippingbox",
                    title: "还没有资产",
                    message: "添加来源或等待生成任务完成后，文档、图片、视频和其他文件会统一显示在这里。"
                )
            }
        }
    }

    private var toolbar: some View {
        let contentWidth = max(0, toolbarWidth - AssetToolbarMetrics.horizontalPadding * 2)
        let useSingleRow = contentWidth >= AssetToolbarMetrics.minimumSingleRowContentWidth

        return Group {
            if useSingleRow {
                toolbarSingleRow(contentWidth: contentWidth)
            } else {
                toolbarTwoRows(contentWidth: contentWidth)
            }
        }
        .padding(.horizontal, AssetToolbarMetrics.horizontalPadding)
        .padding(.vertical, AssetToolbarMetrics.verticalPadding)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground.opacity(0.8))
        .overlay {
            GeometryReader { proxy in
                Color.clear
                    .onAppear {
                        toolbarWidth = proxy.size.width
                    }
                    .onChange(of: proxy.size.width) { _, newWidth in
                        toolbarWidth = newWidth
                    }
            }
        }
        .zIndex(100)
    }

    private func toolbarSingleRow(contentWidth: CGFloat) -> some View {
        HStack(spacing: 12) {
            toolbarFilterControls(contentWidth: contentWidth, dropdownMaxWidth: 150)
            Spacer(minLength: 0)
            toolbarActionControls
        }
        .frame(maxWidth: .infinity, minHeight: AssetToolbarMetrics.controlHeight, alignment: .leading)
    }

    private func toolbarTwoRows(contentWidth: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Spacer(minLength: 0)
                toolbarActionControls
            }
            .frame(maxWidth: .infinity, minHeight: AssetToolbarMetrics.controlHeight, alignment: .trailing)

            toolbarFilterControls(contentWidth: contentWidth, dropdownMaxWidth: 132)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private var toolbarActionControls: some View {
        HStack(spacing: 8) {
            clearFiltersButton
            scanSourceButton
            deleteSourceButton
            refreshButton
            fileOperationButton
        }
        .fixedSize(horizontal: true, vertical: false)
    }

    private func toolbarFilterControls(contentWidth: CGFloat, dropdownMaxWidth: CGFloat) -> some View {
        let metrics = filterMetrics(contentWidth: contentWidth, dropdownMaxWidth: dropdownMaxWidth)

        return HStack(spacing: AssetToolbarMetrics.filterSpacing) {
            sourceFilter(width: metrics.dropdownWidth)
            originFilter(width: metrics.dropdownWidth)
            kindFilter(width: metrics.dropdownWidth)
            statusFilter(width: metrics.dropdownWidth)
            extensionFilter(width: metrics.extensionWidth)
            addSourceButton
        }
        .frame(height: AssetToolbarMetrics.controlHeight)
    }

    private func filterMetrics(contentWidth: CGFloat, dropdownMaxWidth: CGFloat) -> (dropdownWidth: CGFloat, extensionWidth: CGFloat) {
        let extensionWidth = contentWidth < 760 ? AssetToolbarMetrics.compactExtensionWidth : AssetToolbarMetrics.extensionWidth
        let occupiedWidth = extensionWidth + AssetToolbarMetrics.iconButtonWidth + AssetToolbarMetrics.filterSpacing * 5
        let dropdownWidth = (contentWidth - occupiedWidth) / 4

        return (
            max(AssetToolbarMetrics.minimumDropdownWidth, min(dropdownMaxWidth, dropdownWidth)),
            extensionWidth
        )
    }

    private func sourceFilter(width: CGFloat) -> some View {
        LTDropdown(
            "来源",
            selection: $viewModel.filters.sourceID,
            options: [LTDropdownOption("", title: "全部来源")] + viewModel.sources.map {
                LTDropdownOption($0.id, title: $0.title, subtitle: $0.path, icon: sourceIcon($0.type))
            },
            width: width
        ) {
            viewModel.selectFirstVisibleAssetIfNeeded()
        }
    }

    private func kindFilter(width: CGFloat) -> some View {
        LTDropdown(
            "类型",
            selection: $viewModel.filters.kind,
            options: [LTDropdownOption(Optional<AssetKind>.none, title: "全部类型")] + AssetKind.allCases.map {
                LTDropdownOption(Optional($0), title: kindTitle($0), icon: kindIcon($0))
            },
            width: width
        ) {
            viewModel.selectFirstVisibleAssetIfNeeded()
        }
    }

    private func originFilter(width: CGFloat) -> some View {
        LTDropdown(
            "产出来源",
            selection: $viewModel.filters.originType,
            options: [LTDropdownOption(Optional<AssetOriginType>.none, title: "全部产出")] + AssetOriginType.allCases.map {
                LTDropdownOption(Optional($0), title: originTitle($0), icon: originIcon($0))
            },
            width: width
        ) {
            viewModel.selectFirstVisibleAssetIfNeeded()
        }
    }

    private func statusFilter(width: CGFloat) -> some View {
        LTDropdown(
            "状态",
            selection: $viewModel.filters.status,
            options: [LTDropdownOption(Optional<AssetStatus>.none, title: "全部状态")] + AssetStatus.allCases.map {
                LTDropdownOption(Optional($0), title: statusTitle($0))
            },
            width: width
        ) {
            viewModel.selectFirstVisibleAssetIfNeeded()
        }
    }

    private func extensionFilter(width: CGFloat) -> some View {
        LTTextInput("扩展名", text: $viewModel.filters.extensionName, width: width) {
            viewModel.selectFirstVisibleAssetIfNeeded()
        }
    }

    private var clearFiltersButton: some View {
        AssetToolbarIconButton(icon: "line.3.horizontal.decrease.circle", help: "清除筛选") {
            viewModel.clearFilters()
        }
    }

    private var scanSourceButton: some View {
        AssetToolbarIconButton(icon: "arrow.triangle.2.circlepath", help: "扫描来源", isDisabled: selectedFilterSource == nil) {
            guard let source = selectedFilterSource else { return }
            Task { await viewModel.scanSource(id: source.id) }
        }
    }

    private var deleteSourceButton: some View {
        AssetToolbarIconButton(
            icon: "trash",
            help: "删除来源",
            style: .destructive,
            isDisabled: selectedFilterSource == nil
        ) {
            guard let source = selectedFilterSource else { return }
            Task { await viewModel.deleteSource(id: source.id) }
        }
    }

    private var addSourceButton: some View {
        AssetToolbarIconButton(icon: "plus", help: "添加来源") {
            isSourceFormPresented.toggle()
        }
        .ltPopover(isPresented: $isSourceFormPresented, alignment: .topLeading) {
            sourceCreateForm
                .frame(width: 300)
                .padding(12)
        }
    }

    private var refreshButton: some View {
        AssetToolbarIconButton(icon: "arrow.clockwise", help: "刷新") {
            Task {
                await viewModel.loadSources()
                await viewModel.loadAssets()
                await viewModel.loadSelectedAssetDetail()
            }
        }
    }

    private var fileOperationButton: some View {
        AssetToolbarIconButton(
            icon: "wand.and.stars",
            help: "文件操作",
            style: .primary,
            isDisabled: viewModel.selectedAsset == nil
        ) {
            preparePlanSheet()
        }
    }

    private var selectedFilterSource: AssetSource? {
        let sourceID = viewModel.filters.sourceID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !sourceID.isEmpty else { return nil }
        return viewModel.sources.first { $0.id == sourceID }
    }

    private func assetHeader(_ asset: AssetSummary) -> some View {
        HStack(alignment: .top, spacing: 14) {
            Image(systemName: kindIcon(asset.kind))
                .font(.system(size: 24, weight: .medium))
                .foregroundStyle(kindColor(asset.kind))
                .frame(width: 54, height: 54)
                .background(kindColor(asset.kind).opacity(0.1))
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))

            VStack(alignment: .leading, spacing: 8) {
                Text(asset.title)
                    .font(.system(size: 19, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(2)
                    .truncationMode(.middle)
                Text(asset.managedPath.isEmpty ? asset.originalPath : asset.managedPath)
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .textSelection(.enabled)
                HStack(spacing: 6) {
                    StatusPill(kindTitle(asset.kind), color: kindColor(asset.kind))
                    StatusPill(originTitle(asset.originType), color: Theme.textTertiary, icon: originIcon(asset.originType))
                    StatusPill(statusTitle(asset.status), color: statusColor(asset.status))
                    StatusPill(formatByteCount(asset.size), color: Theme.textTertiary)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(18)
        .feishuPanel()
    }

    private func overview(_ asset: AssetSummary) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 180), spacing: 12)], spacing: 12) {
                AssetMetricTile(title: "来源", value: asset.sourceTitle.isEmpty ? "未命名来源" : asset.sourceTitle, icon: "folder")
                AssetMetricTile(title: "扩展名", value: asset.extensionName.isEmpty ? "-" : asset.extensionName.uppercased(), icon: "doc")
                AssetMetricTile(title: "修改时间", value: formatDate(asset.modifiedAt), icon: "calendar")
                AssetMetricTile(title: "内容哈希", value: asset.contentHash.isEmpty ? "-" : asset.contentHash, icon: "number")
            }

            AssetInfoPanel(title: "路径") {
                AssetInfoRow(title: "原始路径", value: asset.originalPath)
                AssetInfoRow(title: "管理路径", value: asset.managedPath)
                AssetInfoRow(title: "URI", value: asset.uri)
                AssetInfoRow(title: "MIME", value: asset.mimeType)
            }

            AssetInfoPanel(title: "标签") {
                if asset.tags.isEmpty {
                    AssetEmptyInlineState(icon: "tag", title: "暂无标签")
                } else {
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 72), spacing: 6, alignment: .leading)], alignment: .leading, spacing: 6) {
                        ForEach(asset.tags) { tag in
                            StatusPill(tag.name, color: tagColor(tag))
                        }
                    }
                    .padding(12)
                }
            }
        }
    }

    private var metadataPanel: some View {
        AssetInfoPanel(title: "元数据") {
            if let detail = viewModel.selectedAssetDetail {
                if detail.metadata.isEmpty {
                    AssetEmptyInlineState(icon: "doc.text.magnifyingglass", title: "暂无元数据")
                } else {
                    ForEach(detail.metadata.keys.sorted(), id: \.self) { key in
                        AssetInfoRow(title: key, value: detail.metadata[key] ?? "")
                    }
                }
                if !detail.versions.isEmpty {
                    Divider()
                    ForEach(detail.versions) { version in
                        AssetInfoRow(title: formatDate(version.createdAt), value: version.path)
                    }
                }
            } else if viewModel.isLoadingDetail {
                AssetLoadingInlineState(title: "正在加载元数据")
            } else {
                AssetEmptyInlineState(icon: "doc.text.magnifyingglass", title: "选择资产后加载元数据")
            }
        }
    }

    private var activityPanel: some View {
        AssetInfoPanel(title: "操作记录") {
            if let detail = viewModel.selectedAssetDetail, !detail.audit.isEmpty {
                ForEach(detail.audit) { entry in
                    HStack(alignment: .top, spacing: 10) {
                        Image(systemName: "clock.arrow.circlepath")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 26, height: 26)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                        VStack(alignment: .leading, spacing: 4) {
                            Text(entry.message)
                                .font(.system(size: 12, weight: .medium))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(2)
                            Text("\(entry.type.rawValue) · \(entry.status.isEmpty ? "recorded" : entry.status) · \(formatDate(entry.createdAt))")
                                .font(Theme.metadataFont())
                                .foregroundStyle(Theme.textTertiary)
                                .lineLimit(1)
                        }
                        Spacer(minLength: 0)
                    }
                    .padding(12)
                    if entry.id != detail.audit.last?.id {
                        Divider()
                    }
                }
            } else if viewModel.isLoadingDetail {
                AssetLoadingInlineState(title: "正在加载操作记录")
            } else {
                AssetEmptyInlineState(icon: "clock.arrow.circlepath", title: "暂无操作记录")
            }
        }
    }

    private func pendingPlanPanel(_ plan: AssetOperationPlan) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("待处理操作计划")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text(plan.summary)
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                }
                Spacer()
                StatusPill(statusTitle(plan.status), color: planRiskColor(plan.risk))
            }

            VStack(spacing: 0) {
                ForEach(Array(plan.items.enumerated()), id: \.offset) { index, item in
                    AssetInfoRow(title: item.action.isEmpty ? item.operationType : item.action, value: item.to.isEmpty ? item.from : item.to)
                    if index != plan.items.count - 1 {
                        Divider()
                    }
                }
            }
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            HStack {
                Button {
                    viewModel.clearPendingPlan()
                } label: {
                    Label("关闭", systemImage: "xmark")
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                Spacer()
                Button {
                    Task { await viewModel.confirmPendingPlan() }
                } label: {
                    Label("确认", systemImage: "checkmark.circle")
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(plan.status != .draft && plan.status != .ready)
                Button {
                    Task { await viewModel.executePendingPlan() }
                } label: {
                    Label("执行", systemImage: "play.fill")
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .tint(Theme.primary)
                .disabled(plan.status != .confirmed || viewModel.isExecutingOperation)
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private func preparePlanSheet() {
        if let asset = viewModel.selectedAsset {
            planTargetPath = asset.managedPath
        }
        planType = .rename
        isPlanSheetPresented = true
    }

    private func sourceIcon(_ type: AssetSourceType) -> String {
        switch type {
        case .generated: return "sparkles"
        case .manualImport: return "tray.and.arrow.down"
        case .watchedFolder: return "folder"
        }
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

    private func kindTitle(_ kind: AssetKind) -> String {
        switch kind {
        case .document: return "文档"
        case .image: return "图片"
        case .video: return "视频"
        case .audio: return "音频"
        case .archive: return "归档"
        case .other: return "其他"
        }
    }

    private func kindColor(_ kind: AssetKind) -> Color {
        switch kind {
        case .document: return Theme.primary
        case .image: return Theme.success
        case .video: return Color(hex: 0x7C3AED)
        case .audio: return Color(hex: 0x0EA5E9)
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
        case .research: return "研究"
        case .manual: return "手动"
        case .folder: return "文件夹"
        }
    }

    private func originIcon(_ origin: AssetOriginType) -> String {
        switch origin {
        case .discussion: return "bubble.left.and.bubble.right"
        case .workflow: return "point.3.connected.trianglepath.dotted"
        case .agent: return "person.crop.circle.badge.checkmark"
        case .media: return "photo.on.rectangle"
        case .research: return "magnifyingglass"
        case .manual: return "hand.point.up.left"
        case .folder: return "folder"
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

    private func statusTitle(_ status: AssetOperationPlanStatus) -> String {
        switch status {
        case .draft: return "草稿"
        case .ready: return "待确认"
        case .confirmed: return "已确认"
        case .executing, .running: return "执行中"
        case .completed: return "已完成"
        case .failed: return "失败"
        case .cancelled: return "已取消"
        }
    }

    private func statusColor(_ status: AssetStatus) -> Color {
        switch status {
        case .available: return Theme.success
        case .missing: return Theme.warning
        case .indexError: return Theme.danger
        case .operationPending: return Theme.primary
        case .trashed: return Theme.textTertiary
        }
    }

    private func planRiskColor(_ risk: AssetOperationRisk) -> Color {
        switch risk {
        case .low: return Theme.success
        case .medium: return Theme.warning
        case .high: return Theme.danger
        }
    }

    private func tagColor(_ tag: AssetTag) -> Color {
        let value = tag.color.trimmingCharacters(in: .whitespacesAndNewlines)
        if value.hasPrefix("#"), let hex = UInt(value.dropFirst(), radix: 16) {
            return Color(hex: hex)
        }
        return Theme.primary
    }

    private func formatByteCount(_ value: Int64) -> String {
        ByteCountFormatter.string(fromByteCount: value, countStyle: .file)
    }

    private func formatDate(_ date: Date) -> String {
        date.formatted(date: .abbreviated, time: .shortened)
    }
}

private enum AssetCenterTab: String, CaseIterable, Identifiable {
    case overview
    case metadata
    case activity

    var id: String { rawValue }

    var title: String {
        switch self {
        case .overview: return "概览"
        case .metadata: return "元数据"
        case .activity: return "记录"
        }
    }
}

private enum AssetToolbarMetrics {
    static let horizontalPadding: CGFloat = 18
    static let verticalPadding: CGFloat = 12
    static let controlHeight: CGFloat = 30
    static let filterSpacing: CGFloat = 10
    static let iconButtonWidth: CGFloat = 30
    static let extensionWidth: CGFloat = 88
    static let compactExtensionWidth: CGFloat = 76
    static let minimumDropdownWidth: CGFloat = 112
    static let minimumSingleRowContentWidth: CGFloat = 676
}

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
                .frame(width: 30, height: 30)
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

private struct AssetMetricTile: View {
    let title: String
    let value: String
    let icon: String

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.primary)
                .frame(width: 28, height: 28)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                    .textCase(.uppercase)
                Text(value)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
            Spacer(minLength: 0)
        }
        .padding(12)
        .frame(minHeight: 72, alignment: .topLeading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct AssetInfoPanel<Content: View>: View {
    let title: String
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
                .padding(.horizontal, 2)
            VStack(alignment: .leading, spacing: 0) {
                content()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }
}

private struct AssetInfoRow: View {
    let title: String
    let value: String

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
                .frame(width: 96, alignment: .leading)
            Text(value.isEmpty ? "-" : value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(3)
                .truncationMode(.middle)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }
}

private struct AssetStatusMessage: View {
    let message: String
    let color: Color
    let icon: String

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
            Text(message)
                .font(.system(size: 12))
                .lineLimit(3)
            Spacer(minLength: 0)
        }
        .foregroundStyle(color)
        .padding(10)
        .background(color.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }
}

private struct AssetEmptyInlineState: View {
    let icon: String
    let title: String

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
            Text(title)
            Spacer(minLength: 0)
        }
        .font(.system(size: 12))
        .foregroundStyle(Theme.textTertiary)
        .padding(14)
    }
}

private struct AssetLoadingInlineState: View {
    let title: String

    var body: some View {
        HStack(spacing: 8) {
            ProgressView()
                .controlSize(.small)
            Text(title)
            Spacer(minLength: 0)
        }
        .font(.system(size: 12))
        .foregroundStyle(Theme.textTertiary)
        .padding(14)
    }
}
