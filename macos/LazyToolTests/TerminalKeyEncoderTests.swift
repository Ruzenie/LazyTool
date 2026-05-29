import Testing
@testable import LazyToolCore

@Suite("TerminalKeyEncoder")
struct TerminalKeyEncoderTests {
    private func enc(
        _ keyCode: UInt16,
        control: Bool = false,
        shift: Bool = false,
        chars: String? = nil
    ) -> String? {
        TerminalKeyEncoder.encode(
            keyCode: keyCode,
            control: control,
            shift: shift,
            charsIgnoringModifiers: chars,
            characters: chars
        )
    }

    @Test("Arrow keys map to legacy xterm CSI sequences")
    func arrows() {
        #expect(enc(126) == "\u{1B}[A") // Up
        #expect(enc(125) == "\u{1B}[B") // Down
        #expect(enc(124) == "\u{1B}[C") // Right
        #expect(enc(123) == "\u{1B}[D") // Left
    }

    @Test("Enter, Tab, Shift-Tab, Escape, Backspace")
    func controlKeys() {
        #expect(enc(36) == "\r")           // Return
        #expect(enc(48) == "\t")           // Tab
        #expect(enc(48, shift: true) == "\u{1B}[Z") // Shift-Tab (back-tab)
        #expect(enc(53) == "\u{1B}")       // Escape
        #expect(enc(51) == "\u{7F}")       // Backspace -> DEL
    }

    @Test("Ctrl-C and Ctrl-A map to control bytes")
    func ctrlCombos() {
        #expect(enc(8, control: true, chars: "c") == "\u{03}")
        #expect(enc(0, control: true, chars: "a") == "\u{01}")
    }

    @Test("Plain printable characters pass through")
    func printable() {
        #expect(enc(1, chars: "s") == "s")
        #expect(enc(0, chars: "/") == "/")
    }

    @Test("Bare key with no characters is ignored")
    func ignored() {
        #expect(enc(999, chars: nil) == nil)
    }
}
