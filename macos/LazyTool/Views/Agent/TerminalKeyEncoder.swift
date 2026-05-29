import AppKit
import SwiftUI

/// Encodes macOS key events into the byte sequences a terminal (PTY) expects.
///
/// The hosted agent CLIs (codex/claude) attempt to negotiate the kitty keyboard
/// protocol on startup, but our renderer does not answer the device query, so
/// they fall back to legacy xterm encoding. That means arrow keys are the
/// classic CSI sequences (ESC [ A/B/C/D) and we do not need kitty/modifyOtherKeys
/// encoding here.
enum TerminalKeyEncoder {
    static let esc = "\u{1B}"

    /// Encodes only keys the terminal must handle directly and that the input
    /// method should NOT consume: arrows, Esc, Tab, Enter, Backspace, Ctrl combos.
    /// Returns nil for anything that should instead go through the IME / text
    /// input path (printable characters, CJK composition, etc.).
    static func encodeControl(_ event: NSEvent) -> String? {
        let flags = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
        let hasControl = flags.contains(.control)
        let hasShift = flags.contains(.shift)
        let hasOption = flags.contains(.option)
        let hasCommand = flags.contains(.command)

        // Never intercept Command shortcuts here.
        if hasCommand { return nil }

        // Special keys identified by keyCode (layout-independent).
        if let special = specialKey(keyCode: event.keyCode, shift: hasShift) {
            return special
        }

        // Control combinations (Ctrl-C, Ctrl-A, …). Option is left to the IME so
        // composed characters and Option-glyphs keep working.
        if hasControl, !hasOption,
           let scalar = event.charactersIgnoringModifiers?.unicodeScalars.first,
           let ctrl = controlByte(for: scalar) {
            return ctrl
        }

        return nil
    }

    /// Returns the bytes to send for a key event, or nil if the event should be
    /// ignored (e.g. a bare modifier press).
    static func encode(_ event: NSEvent) -> String? {
        let flags = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
        return encode(
            keyCode: event.keyCode,
            control: flags.contains(.control),
            shift: flags.contains(.shift),
            charsIgnoringModifiers: event.charactersIgnoringModifiers,
            characters: event.characters
        )
    }

    /// Pure encoding core (no AppKit event), so it can be unit-tested.
    static func encode(
        keyCode: UInt16,
        control: Bool,
        shift: Bool,
        charsIgnoringModifiers: String?,
        characters: String?
    ) -> String? {
        // Special keys identified by keyCode (layout-independent).
        if let special = specialKey(keyCode: keyCode, shift: shift) {
            return special
        }

        guard let chars = charsIgnoringModifiers, !chars.isEmpty else {
            return nil
        }

        // Control combinations: Ctrl-A..Ctrl-Z -> 0x01..0x1A, plus a few others.
        if control, let scalar = chars.unicodeScalars.first {
            if let ctrl = controlByte(for: scalar) {
                return ctrl
            }
        }

        // Plain printable characters (use the modified characters so Shift etc.
        // produce the right glyph).
        return characters
    }

    private static func specialKey(keyCode: UInt16, shift: Bool) -> String? {
        switch keyCode {
        case 126: return "\(esc)[A"            // Up
        case 125: return "\(esc)[B"            // Down
        case 124: return "\(esc)[C"            // Right
        case 123: return "\(esc)[D"            // Left
        case 36, 76: return "\r"               // Return / keypad Enter
        case 48: return shift ? "\(esc)[Z" : "\t" // Tab / Shift-Tab (back-tab)
        case 53: return esc                    // Escape
        case 51: return "\u{7F}"               // Delete (Backspace -> DEL)
        case 117: return "\(esc)[3~"           // Forward Delete
        case 115: return "\(esc)[H"            // Home
        case 119: return "\(esc)[F"            // End
        case 116: return "\(esc)[5~"           // Page Up
        case 121: return "\(esc)[6~"           // Page Down
        default: return nil
        }
    }

    private static func controlByte(for scalar: UnicodeScalar) -> String? {
        let value = scalar.value
        // Ctrl-A..Ctrl-Z
        if value >= 0x61 && value <= 0x7A { // a-z
            return String(UnicodeScalar(value - 0x60)!)
        }
        if value >= 0x41 && value <= 0x5A { // A-Z
            return String(UnicodeScalar(value - 0x40)!)
        }
        switch scalar {
        case "@", " ": return "\u{00}"   // Ctrl-@ / Ctrl-Space -> NUL
        case "[": return "\u{1B}"        // Ctrl-[ -> ESC
        case "\\": return "\u{1C}"
        case "]": return "\u{1D}"
        case "^": return "\u{1E}"
        case "_": return "\u{1F}"
        default: return nil
        }
    }
}
