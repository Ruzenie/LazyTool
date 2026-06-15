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
        #expect(!AssetCenterSourcePresentation.usesNestedDialogChrome)
    }

    @Test("Asset center exposes separate delete actions for sources and assets")
    func assetCenterExposesSeparateDeleteActions() {
        #expect(AssetCenterDeletionPresentation.hasDeleteAssetToolbarAction)
        #expect(AssetCenterDeletionPresentation.deleteAssetHelp == "删除资产")
        #expect(AssetCenterDeletionPresentation.deleteSourceHelp == "删除来源")
        #expect(AssetCenterDeletionPresentation.deleteAssetIcon != AssetCenterDeletionPresentation.deleteSourceIcon)
    }

    @Test("Toolbar width probe does not intercept clicks")
    func toolbarWidthProbeDoesNotInterceptClicks() {
        #expect(!AssetToolbarMetrics.widthProbeUsesOverlay)
        #expect(AssetToolbarMetrics.widthProbeUsesBackground)
        #expect(!AssetToolbarMetrics.widthProbeAllowsHitTesting)
    }

    @Test("Main window persistent chrome does not intercept asset center clicks")
    func mainWindowPersistentChromeDoesNotInterceptAssetCenterClicks() {
        #expect(MainWindowPersistentChromeHitTesting.usesAlignedOverlayChrome)
        #expect(!MainWindowPersistentChromeHitTesting.disablesChromeContainerHitTesting)
        #expect(MainWindowPersistentChromeHitTesting.interactiveContentAllowsHitTesting)
        #expect(!MainWindowPersistentChromeHitTesting.windowWidthProbeAllowsHitTesting)
    }
}
