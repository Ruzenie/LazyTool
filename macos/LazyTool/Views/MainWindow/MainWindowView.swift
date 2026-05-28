import SwiftUI

public struct MainWindowView: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        HStack(spacing: 0) {
            NavigationSidebar(appState: appState)
            Divider()
            listColumn
            Divider()
            detailColumn
        }
        .background(Theme.background)
    }

    @ViewBuilder
    private var listColumn: some View {
        ListSidebar(isCollapsed: $appState.isListCollapsed) {
            switch appState.currentPage {
            case .devices:
                ScrollView {
                    LazyVStack(spacing: 4) {
                        ForEach(appState.deviceVM.devices) { device in
                            DeviceListItem(
                                device: device,
                                isSelected: appState.deviceVM.selectedDeviceID == device.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.deviceVM.selectedDeviceID = device.id
                            }
                        }
                    }
                    .padding(.vertical, 8)
                }
            default:
                Text(appState.currentPage.rawValue)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding()
            }
        }
    }

    @ViewBuilder
    private var detailColumn: some View {
        switch appState.currentPage {
        case .devices:
            if let device = appState.deviceVM.selectedDevice {
                DeviceDetailView(device: device)
            } else {
                Text("选择一个设备查看详情")
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        default:
            Text(appState.currentPage.rawValue)
                .foregroundStyle(Theme.textTertiary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}
