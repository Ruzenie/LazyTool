import Testing
import Foundation
@testable import LazyToolCore

@Suite("Theme Manager Tests")
struct ThemeManagerTests {
    private func makeDefaults() -> UserDefaults {
        let suiteName = "ThemeManagerTests-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defaults.removePersistentDomain(forName: suiteName)
        return defaults
    }

    @Test("Defaults to the feishu palette when nothing is stored")
    func defaultsToFeishu() {
        let manager = ThemeManager(defaults: makeDefaults())
        #expect(manager.themeID == ThemePalette.feishu.id)
        #expect(manager.palette == .feishu)
    }

    @Test("Selecting a theme persists it and a new manager restores it")
    func persistenceRoundtrip() {
        let defaults = makeDefaults()
        let manager = ThemeManager(defaults: defaults)
        guard let target = ThemePalette.registry.last else {
            Issue.record("registry is empty")
            return
        }
        manager.themeID = target.id
        #expect(manager.palette == target)
        #expect(defaults.string(forKey: ThemeManager.defaultsKey) == target.id)

        let restored = ThemeManager(defaults: defaults)
        #expect(restored.themeID == target.id)
        #expect(restored.palette == target)
    }

    @Test("Unknown stored theme ID falls back to feishu")
    func unknownStoredIDFallsBack() {
        let defaults = makeDefaults()
        defaults.set("does-not-exist", forKey: ThemeManager.defaultsKey)
        let manager = ThemeManager(defaults: defaults)
        #expect(manager.themeID == ThemePalette.feishu.id)
    }

    @Test("Assigning an unknown theme ID is rejected and keeps the current palette")
    func unknownAssignmentRejected() {
        let manager = ThemeManager(defaults: makeDefaults())
        manager.themeID = "does-not-exist"
        #expect(manager.themeID == ThemePalette.feishu.id)
        #expect(manager.palette == .feishu)
    }

    @Test("Registry IDs are unique and resolvable")
    func registryIDsUnique() {
        let ids = ThemePalette.registry.map(\.id)
        #expect(Set(ids).count == ids.count)
        for id in ids {
            #expect(ThemePalette.palette(forID: id) != nil)
        }
    }
}
