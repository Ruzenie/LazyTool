import Testing
@testable import LazyToolCore

@Suite("Asset Center Layout Tests")
struct AssetCenterLayoutTests {
    @Test("Add source form uses main window overlay instead of toolbar popover")
    func addSourceFormUsesMainWindowOverlay() {
        #expect(AssetCenterSourcePresentation.usesMainWindowOverlay)
        #expect(!AssetCenterSourcePresentation.usesLocalOverlay)
        #expect(!AssetCenterSourcePresentation.usesWindowModal)
        #expect(!AssetCenterSourcePresentation.participatesInToolbarLayout)
        #expect(AssetCenterSourcePresentation.width == 360)
        #expect(AssetCenterSourcePresentation.height == 236)
        #expect(AssetCenterSourcePresentation.dismissesOnBackgroundTap)
        #expect(AssetCenterSourcePresentation.hasCloseButton)
        #expect(AssetCenterSourcePresentation.usesBackdropRegionsAroundModal)
        #expect(!AssetCenterSourcePresentation.usesModalContentTapTrap)
    }
}
