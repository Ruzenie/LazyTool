import SwiftUI

public struct AssetCenterView: View {
    @Bindable public var viewModel: AssetViewModel
    @State private var selectedTab: AssetCenterTab = .overview
    @State private var isPlanSheetPresented = false
    @State private var planType: AssetOperationType = .rename
    @State private var planTargetPath = ""
    @State private var newSourceTitle = ""
    @State private var newSourcePath = ""
    @State private var newSourceType: AssetSourceType = .watchedFolder

    public init(viewModel: AssetViewModel) {
        self.viewModel = viewModel
    }

    public var body: some View {
        HStack(spacing: 0) {
            sourceSidebar
                .frame(width: 252)
            Divider()
            detailArea
        }
        .background(Theme.workspace)
        .task {
            await viewModel.loadSources()
            await viewModel.loadAssets()
            await viewModel.loadSelectedAssetDetail()
        }
        .onChange(of: viewModel.selectedAssetID) { _, _ in
            Task { await viewModel.loadSelectedAssetDetail() }
        }
        .sheet(isPresented: $isPlanSheetPresented) {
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

    private var sourceSidebar: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("来源")
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                StatusPill("\(viewModel.sources.count)", color: Theme.textTertiary)
                Spacer()
                UtilityIconButton(icon: "arrow.clockwise", help: "刷新来源") {
                    Task {
                        await viewModel.loadSources()
                        await viewModel.loadAssets()
                    }
                }
            }

            sourceFilterRows

            Divider()

            sourceCreateForm

            if let errorMessage = viewModel.errorMessage, !errorMessage.isEmpty {
                AssetStatusMessage(message: errorMessage, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }

            Spacer(minLength: 0)
        }
        .padding(.top, 18)
        .padding(.horizontal, 16)
        .padding(.bottom, 16)
        .background(Theme.panelBackground)
    }

    private var sourceFilterRows: some View {
        VStack(spacing: 6) {
            AssetSourceFilterRow(
                title: "全部资产",
                detail: "\(viewModel.assets.count) 个文件",
                icon: "shippingbox",
                isSelected: viewModel.filters.sourceID.isEmpty
            ) {
                viewModel.filters.sourceID = ""
                viewModel.selectFirstVisibleAssetIfNeeded()
            }

            ForEach(viewModel.sources) { source in
                AssetSourceFilterRow(
                    title: source.title,
                    detail: source.path,
                    icon: sourceIcon(source.type),
                    isSelected: viewModel.filters.sourceID == source.id,
                    statusColor: source.status == .error ? Theme.danger : (source.status == .scanning ? Theme.primary : Theme.textTertiary)
                ) {
                    viewModel.filters.sourceID = source.id
                    viewModel.selectFirstVisibleAssetIfNeeded()
                }
                .contextMenu {
                    Button {
                        Task { await viewModel.scanSource(id: source.id) }
                    } label: {
                        Label("扫描来源", systemImage: "arrow.clockwise")
                    }
                    Button(role: .destructive) {
                        Task { await viewModel.deleteSource(id: source.id) }
                    } label: {
                        Label("删除来源", systemImage: "trash")
                    }
                }
            }
        }
    }

    private var sourceCreateForm: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("添加文件来源")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)

            Picker("类型", selection: $newSourceType) {
                Text("托管资产").tag(AssetSourceType.generated)
                Text("手动导入").tag(AssetSourceType.manualImport)
                Text("监控目录").tag(AssetSourceType.watchedFolder)
            }
            .pickerStyle(.segmented)
            .labelsHidden()

            TextField("名称", text: $newSourceTitle)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }

            TextField("跨平台路径，例如 /home/me/Downloads 或 D:\\Work", text: $newSourcePath)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }

            Button {
                Task {
                    await viewModel.createSource(title: newSourceTitle, path: newSourcePath, type: newSourceType)
                    if viewModel.errorMessage == nil {
                        newSourceTitle = ""
                        newSourcePath = ""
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
                        Picker("视图", selection: $selectedTab) {
                            ForEach(AssetCenterTab.allCases) { tab in
                                Text(tab.title).tag(tab)
                            }
                        }
                        .pickerStyle(.segmented)
                        .frame(width: 360)
                        .labelsHidden()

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
        HStack(spacing: 10) {
            Picker("类型", selection: $viewModel.filters.kind) {
                Text("全部类型").tag(Optional<AssetKind>.none)
                ForEach(AssetKind.allCases, id: \.self) { kind in
                    Text(kindTitle(kind)).tag(Optional(kind))
                }
            }
            .frame(width: 150)
            .onChange(of: viewModel.filters.kind) { _, _ in
                viewModel.selectFirstVisibleAssetIfNeeded()
            }

            Picker("状态", selection: $viewModel.filters.status) {
                Text("全部状态").tag(Optional<AssetStatus>.none)
                ForEach(AssetStatus.allCases, id: \.self) { status in
                    Text(statusTitle(status)).tag(Optional(status))
                }
            }
            .frame(width: 150)
            .onChange(of: viewModel.filters.status) { _, _ in
                viewModel.selectFirstVisibleAssetIfNeeded()
            }

            TextField("扩展名", text: $viewModel.filters.extensionName)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 10)
                .frame(width: 96, height: 30)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
                .onSubmit {
                    viewModel.selectFirstVisibleAssetIfNeeded()
                }

            Button {
                viewModel.clearFilters()
            } label: {
                Label("清除", systemImage: "line.3.horizontal.decrease.circle")
            }
            .buttonStyle(.bordered)
            .controlSize(.small)

            Spacer(minLength: 0)

            Button {
                Task {
                    await viewModel.loadAssets()
                    await viewModel.loadSelectedAssetDetail()
                }
            } label: {
                Label("刷新", systemImage: "arrow.clockwise")
            }
            .buttonStyle(.bordered)
            .controlSize(.small)

            Button {
                preparePlanSheet()
            } label: {
                Label("文件操作", systemImage: "wand.and.stars")
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .tint(Theme.primary)
            .disabled(viewModel.selectedAsset == nil)
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 12)
        .background(Theme.raisedBackground.opacity(0.8))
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

private struct AssetSourceFilterRow: View {
    let title: String
    let detail: String
    let icon: String
    let isSelected: Bool
    var statusColor: Color = Theme.textTertiary
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 9) {
                Image(systemName: icon)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(isSelected ? Theme.primary : statusColor)
                    .frame(width: 28, height: 28)
                    .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.7))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                VStack(alignment: .leading, spacing: 3) {
                    Text(title)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    Text(detail)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 10)
            .frame(height: 52)
            .background(isSelected ? Theme.selectedBackground : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(detail)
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
