import Testing
import Foundation
@testable import LazyToolCore

/// WCAG relative-luminance contrast checks over the raw hex values of every
/// registered palette, so regressions in any theme's legibility fail fast
/// without UI introspection.
@Suite("Theme Palette Contrast Tests")
struct ThemePaletteContrastTests {
    private func relativeLuminance(_ hex: UInt) -> Double {
        func channel(_ value: UInt) -> Double {
            let c = Double(value & 0xFF) / 255
            return c <= 0.03928 ? c / 12.92 : pow((c + 0.055) / 1.055, 2.4)
        }
        return 0.2126 * channel(hex >> 16) + 0.7152 * channel(hex >> 8) + 0.0722 * channel(hex)
    }

    private func contrastRatio(_ a: UInt, _ b: UInt) -> Double {
        let la = relativeLuminance(a)
        let lb = relativeLuminance(b)
        return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
    }

    @Test("Primary text meets 7:1 on page and panel backgrounds", arguments: ThemePalette.registry)
    func primaryTextContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.textPrimaryHex, palette.backgroundHex) >= 7)
        #expect(contrastRatio(palette.textPrimaryHex, palette.panelBackgroundHex) >= 7)
        #expect(contrastRatio(palette.textPrimaryHex, palette.cardBackgroundHex) >= 7)
    }

    @Test("Secondary text meets 4.5:1 on panel background", arguments: ThemePalette.registry)
    func secondaryTextContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.textSecondaryHex, palette.panelBackgroundHex) >= 4.5)
    }

    @Test("Tertiary text meets 3:1 on panel background", arguments: ThemePalette.registry)
    func tertiaryTextContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.textTertiaryHex, palette.panelBackgroundHex) >= 3)
    }

    @Test("Text on primary buttons meets 4.5:1", arguments: ThemePalette.registry)
    func onPrimaryContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.onPrimaryHex, palette.primaryHex) >= 4.5)
    }

    @Test("Status colors meet 3:1 on panel background", arguments: ThemePalette.registry)
    func statusColorContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.successHex, palette.panelBackgroundHex) >= 3)
        #expect(contrastRatio(palette.warningHex, palette.panelBackgroundHex) >= 3)
        #expect(contrastRatio(palette.dangerHex, palette.panelBackgroundHex) >= 3)
    }

    @Test("Code foreground meets 7:1 on code background", arguments: ThemePalette.registry)
    func codeContrast(palette: ThemePalette) {
        #expect(contrastRatio(palette.codeForegroundHex, palette.codeBackgroundHex) >= 7)
    }

    @Test("Registry contains the four expected themes with unique IDs")
    func registryContents() {
        let ids = ThemePalette.registry.map(\.id)
        #expect(ids == ["feishu", "ink", "midnight", "paper"])
        #expect(Set(ids).count == ids.count)
    }

    @Test("Dark flag matches background lightness", arguments: ThemePalette.registry)
    func darkFlagMatchesBackground(palette: ThemePalette) {
        let isVisuallyDark = relativeLuminance(palette.backgroundHex) < 0.5
        #expect(palette.isDark == isVisuallyDark)
    }
}
