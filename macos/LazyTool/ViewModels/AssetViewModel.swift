import Foundation

@Observable
public final class AssetViewModel {
    public var assets: [AssetSummary] = []
    public var sources: [AssetSource] = []
    public var selectedAssetID: String?
    public var selectedAssetDetail: AssetDetail?
    public var filters = AssetFilters()
    public var pendingPlan: AssetOperationPlan?
    public var isLoadingAssets = false
    public var isLoadingSources = false
    public var isLoadingDetail = false
    public var isPlanningOperation = false
    public var isExecutingOperation = false
    public var isScanningSource = false
    public var errorMessage: String?

    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedAsset: AssetSummary? {
        guard let selectedAssetID else { return nil }
        return assets.first { $0.id == selectedAssetID }
    }

    public var selectedSource: AssetSource? {
        guard let sourceID = selectedAsset?.sourceID else { return nil }
        return sources.first { $0.id == sourceID }
    }

    public var filteredAssets: [AssetSummary] {
        assets.filter { asset in
            if !matchesQuery(asset) { return false }
            if let kind = filters.kind, asset.kind != kind { return false }
            if !filters.sourceID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
               asset.sourceID != filters.sourceID {
                return false
            }
            if let originType = filters.originType, asset.originType != originType { return false }
            if let status = filters.status, asset.status != status { return false }
            if !filters.extensionName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
               asset.extensionName.localizedCaseInsensitiveCompare(filters.extensionName.trimmingCharacters(in: .whitespacesAndNewlines)) != .orderedSame {
                return false
            }
            let tagID = filters.tagID.trimmingCharacters(in: .whitespacesAndNewlines)
            if !tagID.isEmpty,
               !asset.tags.contains(where: { $0.id == tagID || $0.name.localizedCaseInsensitiveCompare(tagID) == .orderedSame }) {
                return false
            }
            return true
        }
    }

    @MainActor
    public func loadAssets() async {
        guard !isLoadingAssets else { return }
        isLoadingAssets = true
        defer { isLoadingAssets = false }
        do {
            let response = try await apiClient.fetchAssets(filters: filters)
            assets = response.assets
            if selectedAssetID == nil || !assets.contains(where: { $0.id == selectedAssetID }) {
                selectedAssetID = assets.first?.id
                selectedAssetDetail = nil
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func loadSources() async {
        guard !isLoadingSources else { return }
        isLoadingSources = true
        defer { isLoadingSources = false }
        do {
            sources = try await apiClient.fetchAssetSources()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func loadSelectedAssetDetail() async {
        guard let selectedAssetID else {
            selectedAssetDetail = nil
            return
        }
        await loadAssetDetail(id: selectedAssetID)
    }

    @MainActor
    public func loadAssetDetail(id: String) async {
        guard !isLoadingDetail else { return }
        isLoadingDetail = true
        defer { isLoadingDetail = false }
        do {
            selectedAssetDetail = try await apiClient.fetchAsset(id: id)
            selectedAssetID = id
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    public func selectAsset(_ id: String?) {
        selectedAssetID = id
        if selectedAssetDetail?.asset.id != id {
            selectedAssetDetail = nil
        }
    }

    public func clearFilters() {
        filters = AssetFilters()
        selectFirstVisibleAssetIfNeeded()
    }

    public func clearPendingPlan() {
        pendingPlan = nil
    }

    public func selectFirstVisibleAssetIfNeeded() {
        let visibleAssets = filteredAssets
        if selectedAssetID == nil || !visibleAssets.contains(where: { $0.id == selectedAssetID }) {
            selectedAssetID = visibleAssets.first?.id
            selectedAssetDetail = nil
        }
    }

    @MainActor
    public func createSource(
        title: String,
        path: String,
        type: AssetSourceType = .watchedFolder,
        enabled: Bool = true
    ) async {
        let trimmedTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTitle.isEmpty, !trimmedPath.isEmpty else { return }
        do {
            let now = Date()
            let source = AssetSource(
                id: "",
                type: type,
                title: trimmedTitle,
                path: trimmedPath,
                enabled: enabled,
                lastScannedAt: nil,
                status: .idle,
                error: "",
                createdAt: now,
                updatedAt: now
            )
            let created = try await apiClient.createAssetSource(source)
            upsertSource(created)
            await loadSources()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func deleteSource(id: String) async {
        do {
            try await apiClient.deleteAssetSource(id: id)
            let shouldClearSelection = selectedAsset?.sourceID == id
            sources.removeAll { $0.id == id }
            if filters.sourceID == id {
                filters.sourceID = ""
            }
            assets.removeAll { $0.sourceID == id }
            if shouldClearSelection {
                selectedAssetID = assets.first?.id
                selectedAssetDetail = nil
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func deleteAsset(id: String) async {
        do {
            try await apiClient.deleteAsset(id: id)
            assets.removeAll { $0.id == id }
            if selectedAssetID == id {
                selectedAssetID = assets.first?.id
                selectedAssetDetail = nil
            }
            await loadAssets()
            await loadSelectedAssetDetail()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func scanSource(id: String) async {
        guard !isScanningSource else { return }
        isScanningSource = true
        defer { isScanningSource = false }
        do {
            _ = try await apiClient.scanAssetSource(id: id)
            await loadSources()
            await loadAssets()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func createOperationPlan(
        assetIDs: [String]? = nil,
        type: AssetOperationType,
        targetPath: String = "",
        createdBy: String = "user"
    ) async {
        guard !isPlanningOperation else { return }
        let ids = assetIDs ?? selectedAssetID.map { [$0] } ?? []
        guard !ids.isEmpty else { return }
        isPlanningOperation = true
        defer { isPlanningOperation = false }
        do {
            pendingPlan = try await apiClient.createAssetOperationPlan(AssetOperationPlanRequest(
                createdBy: createdBy,
                items: ids.map { AssetOperationPlanRequestItem(assetID: $0, operationType: type, targetPath: targetPath) }
            ))
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func confirmPendingPlan() async {
        guard let planID = pendingPlan?.id, !isExecutingOperation else { return }
        isExecutingOperation = true
        defer { isExecutingOperation = false }
        do {
            pendingPlan = try await apiClient.confirmAssetOperationPlan(id: planID)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func executePendingPlan() async {
        guard let planID = pendingPlan?.id, !isExecutingOperation else { return }
        isExecutingOperation = true
        defer { isExecutingOperation = false }
        do {
            pendingPlan = try await apiClient.executeAssetOperationPlan(id: planID)
            await refreshAssetsPreservingCurrentError()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func upsertSource(_ source: AssetSource) {
        if let index = sources.firstIndex(where: { $0.id == source.id }) {
            sources[index] = source
        } else {
            sources.insert(source, at: 0)
        }
    }

    @MainActor
    private func refreshAssetsPreservingCurrentError() async {
        guard let response = try? await apiClient.fetchAssets(filters: filters) else { return }
        assets = response.assets
        if selectedAssetID == nil || !assets.contains(where: { $0.id == selectedAssetID }) {
            selectedAssetID = assets.first?.id
            selectedAssetDetail = nil
        }
    }

    private func matchesQuery(_ asset: AssetSummary) -> Bool {
        let query = filters.query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !query.isEmpty else { return true }
        let searchable = [
            asset.title,
            asset.originalPath,
            asset.managedPath,
            asset.sourceTitle,
            asset.extensionName,
            asset.mimeType,
            asset.tags.map(\.name).joined(separator: " ")
        ].joined(separator: " ").lowercased()
        return searchable.contains(query)
    }
}
