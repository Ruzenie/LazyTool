import Testing
import AppKit
import SwiftUI
@testable import LazyToolCore

@Suite("LT Window Overlay Tests")
struct LTWindowOverlayTests {
    @Test("Window overlay is clipped by the parent window shape")
    func windowOverlayUsesParentWindowShape() {
        #expect(LTWindowOverlayPlacement.mountsInsideParentWindowFrameView)
        #expect(!LTWindowOverlayPlacement.usesSeparateOverlayWindow)
        #expect(!LTWindowOverlayPlacement.usesTitledChildWindow)
        #expect(LTWindowOverlayPlacement.fillsTitlebarSafeArea)
        #expect(!LTWindowOverlayPlacement.forwardsOverlayDragToParentWindow)
        #expect(LTWindowOverlayPlacement.consumesBackgroundScrollAndGestures)
        #expect(LTWindowOverlayPlacement.consumesBackgroundDragEvents)
    }

    @MainActor
    @Test("Window overlay captures transparent hit testing area")
    func windowOverlayCapturesTransparentHitTestingArea() {
        let host = LTWindowOverlayHostingView(rootView: AnyView(Color.clear))
        host.frame = NSRect(x: 0, y: 0, width: 200, height: 120)

        #expect(host.hitTest(NSPoint(x: 40, y: 40)) === host)
        #expect(host.hitTest(NSPoint(x: 220, y: 40)) == nil)
    }
}
