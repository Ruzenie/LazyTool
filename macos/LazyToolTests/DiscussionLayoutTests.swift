import Testing
import Foundation
@testable import LazyToolCore

@Suite("Discussion Layout Tests")
struct DiscussionLayoutTests {
    @Test("Narrow widths resolve to single column")
    func singleColumnBelowBreakpoint() {
        #expect(DiscussionLayout.resolve(availableWidth: 320) == .single)
        #expect(DiscussionLayout.resolve(availableWidth: 719) == .single)
    }

    @Test("Mid widths resolve to dual column with clamped artifact width")
    func dualColumnRange() {
        guard case .dual(let atLowerBound) = DiscussionLayout.resolve(availableWidth: 720) else {
            Issue.record("720 should be dual")
            return
        }
        // 720 * 0.36 = 259.2 → clamped up to 300
        #expect(atLowerBound == 300)

        guard case .dual(let atUpperBound) = DiscussionLayout.resolve(availableWidth: 1139) else {
            Issue.record("1139 should be dual")
            return
        }
        // 1139 * 0.36 = 410 → clamped down to 400
        #expect(atUpperBound == 400)
    }

    @Test("Wide widths resolve to triple column with clamped columns")
    func tripleColumnRange() {
        guard case .triple(let participant, let artifact) = DiscussionLayout.resolve(availableWidth: 1140) else {
            Issue.record("1140 should be triple")
            return
        }
        #expect(participant == 228) // 1140 * 0.20
        #expect(artifact == 364.8)  // 1140 * 0.32

        guard case .triple(let participantWide, let artifactWide) = DiscussionLayout.resolve(availableWidth: 2000) else {
            Issue.record("2000 should be triple")
            return
        }
        #expect(participantWide == 280) // clamped
        #expect(artifactWide == 420)    // clamped
    }

    @Test("Chat column never goes below a usable width in dual and triple modes")
    func chatColumnRemainsUsable() {
        for width in stride(from: 720.0, through: 2200.0, by: 20.0) {
            let mode = DiscussionLayout.resolve(availableWidth: width)
            let chatWidth: Double
            switch mode {
            case .single:
                Issue.record("width \(width) unexpectedly single")
                return
            case .dual(let artifact):
                chatWidth = width - artifact - DiscussionLayout.participantRailWidth - 24 - 24
            case .triple(let participant, let artifact):
                chatWidth = width - artifact - participant - 24 - 24
            }
            #expect(chatWidth >= 300, "chat width \(chatWidth) too small at window \(width)")
        }
    }

    @Test("Window width class breakpoints")
    func windowWidthClassBreakpoints() {
        #expect(WindowWidthClass.resolve(width: 900) == .compact)
        #expect(WindowWidthClass.resolve(width: 1079) == .compact)
        #expect(WindowWidthClass.resolve(width: 1080) == .regular)
        #expect(WindowWidthClass.resolve(width: 1439) == .regular)
        #expect(WindowWidthClass.resolve(width: 1440) == .wide)
    }
}
