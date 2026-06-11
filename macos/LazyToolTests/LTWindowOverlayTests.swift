import Testing
@testable import LazyToolCore

@Suite("LT Window Overlay Tests")
struct LTWindowOverlayTests {
    @Test("Window overlay is clipped by the parent window shape")
    func windowOverlayUsesParentWindowShape() {
        #expect(LTWindowOverlayPlacement.mountsInsideParentWindowFrameView)
        #expect(!LTWindowOverlayPlacement.usesSeparateOverlayWindow)
        #expect(!LTWindowOverlayPlacement.usesTitledChildWindow)
        #expect(LTWindowOverlayPlacement.fillsTitlebarSafeArea)
    }
}
