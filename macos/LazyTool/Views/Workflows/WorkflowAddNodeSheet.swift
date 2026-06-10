import SwiftUI

/// Searchable quick-add panel for inserting workflow nodes, replacing the old
/// pull-down menu so the growing catalog stays navigable.
public struct WorkflowAddNodeSheet: View {
    public let onSelect: (WorkflowNodeTemplate) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var query = ""

    public init(onSelect: @escaping (WorkflowNodeTemplate) -> Void) {
        self.onSelect = onSelect
    }

    private var groupedResults: [(category: WorkflowNodeCategory, templates: [WorkflowNodeTemplate])] {
        let matches = WorkflowNodeCatalog.search(query)
        let matchIDs = Set(matches.map(\.id))
        return WorkflowNodeCatalog.categories.compactMap { category in
            let templates = category.templates.filter { matchIDs.contains($0.id) }
            return templates.isEmpty ? nil : (category, templates)
        }
    }

    public var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            if groupedResults.isEmpty {
                emptyState
            } else {
                results
            }
        }
        .frame(width: 460, height: 520)
        .background(Theme.panelBackground)
    }

    private var header: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass")
                .foregroundStyle(Theme.textTertiary)
            TextField("搜索节点（名称、功能、分类）", text: $query)
                .textFieldStyle(.plain)
                .font(.system(size: 13))
            if !query.isEmpty {
                Button {
                    query = ""
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(Theme.textTertiary)
                }
                .buttonStyle(.borderless)
            }
            Button("关闭") { dismiss() }
                .buttonStyle(.borderless)
                .controlSize(.small)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    private var results: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                ForEach(groupedResults, id: \.category.id) { group in
                    VStack(alignment: .leading, spacing: 8) {
                        Text(group.category.title)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                        ForEach(group.templates) { template in
                            templateRow(template)
                        }
                    }
                }
            }
            .padding(14)
        }
    }

    private func templateRow(_ template: WorkflowNodeTemplate) -> some View {
        Button {
            onSelect(template)
        } label: {
            HStack(spacing: 10) {
                Image(systemName: template.icon)
                    .font(.system(size: 14))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 26, height: 26)
                    .background(Theme.primary.opacity(0.12))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                VStack(alignment: .leading, spacing: 2) {
                    Text(template.title)
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Text(template.summary)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer(minLength: 0)
                Image(systemName: "plus.circle.fill")
                    .foregroundStyle(Theme.primary.opacity(0.7))
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.workspace.opacity(0.6))
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private var emptyState: some View {
        VStack(spacing: 8) {
            Spacer()
            Image(systemName: "magnifyingglass")
                .font(.system(size: 28))
                .foregroundStyle(Theme.textTertiary)
            Text("没有匹配的节点")
                .font(.system(size: 13))
                .foregroundStyle(Theme.textSecondary)
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }
}
