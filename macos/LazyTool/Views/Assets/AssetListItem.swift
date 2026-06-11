import SwiftUI

public struct AssetListItem: View {
    public let asset: AssetSummary
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(asset: AssetSummary, isSelected: Bool, isCollapsed: Bool) {
        self.asset = asset
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
    }

    public var body: some View {
        if isCollapsed {
            Image(systemName: kindIcon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(kindColor)
                .frame(width: 38, height: 38)
                .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
                }
                .help(asset.title)
        } else {
            HStack(spacing: 10) {
                Image(systemName: kindIcon)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(kindColor)
                    .frame(width: 30, height: 30)
                    .background(kindColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                VStack(alignment: .leading, spacing: 4) {
                    Text(asset.title)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    HStack(spacing: 6) {
                        StatusPill(kindLabel, color: kindColor)
                        Text(asset.sourceTitle.isEmpty ? asset.extensionName.uppercased() : asset.sourceTitle)
                            .font(Theme.metadataFont())
                            .foregroundStyle(Theme.textTertiary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)

                if asset.status != .available {
                    Image(systemName: statusIcon)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(statusColor)
                        .help(statusLabel)
                }
            }
            .padding(.horizontal, 10)
            .frame(height: 58)
            .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private var kindIcon: String {
        switch asset.kind {
        case .document: return "doc.text"
        case .image: return "photo"
        case .video: return "film"
        case .audio: return "waveform"
        case .archive: return "archivebox"
        case .other: return "doc"
        }
    }

    private var kindLabel: String {
        switch asset.kind {
        case .document: return "文档"
        case .image: return "图片"
        case .video: return "视频"
        case .audio: return "音频"
        case .archive: return "归档"
        case .other: return "其他"
        }
    }

    private var kindColor: Color {
        switch asset.kind {
        case .document: return Theme.primary
        case .image: return Theme.success
        case .video: return Color(hex: 0x7C3AED)
        case .audio: return Color(hex: 0x0EA5E9)
        case .archive: return Theme.warning
        case .other: return Theme.textTertiary
        }
    }

    private var statusIcon: String {
        switch asset.status {
        case .available: return "checkmark.circle"
        case .missing: return "questionmark.circle"
        case .indexError: return "exclamationmark.triangle"
        case .operationPending: return "clock"
        case .trashed: return "trash"
        }
    }

    private var statusLabel: String {
        switch asset.status {
        case .available: return "可用"
        case .missing: return "缺失"
        case .indexError: return "索引异常"
        case .operationPending: return "操作待处理"
        case .trashed: return "已移入回收站"
        }
    }

    private var statusColor: Color {
        switch asset.status {
        case .available: return Theme.success
        case .missing: return Theme.warning
        case .indexError: return Theme.danger
        case .operationPending: return Theme.primary
        case .trashed: return Theme.textTertiary
        }
    }
}
