import Testing
@testable import LazyToolCore

@Suite("Agent Input Bar Layout Tests")
struct AgentInputBarLayoutTests {
    @Test("Empty composer reserves one line")
    func emptyComposerReservesOneLine() {
        #expect(AgentInputBarLayout.minimumTextLines == 1)
        #expect(AgentInputBarLayout.maximumTextLines >= AgentInputBarLayout.minimumTextLines)
    }

    @Test("Composer sits lower than bottom anchor")
    func composerSitsLowerThanBottomAnchor() {
        #expect(AgentInputBarLayout.verticalOffset > 0)
    }
}
