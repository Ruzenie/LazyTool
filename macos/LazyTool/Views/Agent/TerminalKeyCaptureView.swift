import AppKit
import SwiftUI

/// A focusable surface that captures physical key presses (arrows, Esc, Tab,
/// Ctrl combos, printable chars) and forwards their terminal byte encoding.
///
/// SwiftUI has no first-class key-event capture, so this bridges to an NSView
/// that becomes first responder and intercepts keyDown. It draws nothing itself;
/// callers overlay it on the terminal output and style focus around it.
struct TerminalKeyCaptureView: NSViewRepresentable {
    /// True while this surface should hold keyboard focus.
    var isFocused: Bool
    /// Called with the encoded bytes for each captured key press.
    var onKey: (String) -> Void
    /// Called when the view gains/loses first-responder status, so the parent
    /// can reflect focus state in the UI.
    var onFocusChange: (Bool) -> Void

    func makeNSView(context: Context) -> KeyCaptureNSView {
        let view = KeyCaptureNSView()
        view.onKey = onKey
        view.onFocusChange = onFocusChange
        return view
    }

    func updateNSView(_ nsView: KeyCaptureNSView, context: Context) {
        nsView.onKey = onKey
        nsView.onFocusChange = onFocusChange
        DispatchQueue.main.async {
            guard let window = nsView.window else { return }
            if isFocused {
                if window.firstResponder !== nsView {
                    window.makeFirstResponder(nsView)
                }
            } else if window.firstResponder === nsView {
                window.makeFirstResponder(nil)
            }
        }
    }
}

final class KeyCaptureNSView: NSView, NSTextInputClient {
    var onKey: ((String) -> Void)?
    var onFocusChange: ((Bool) -> Void)?

    // Tracks in-progress IME composition (e.g. pinyin before a character is
    // chosen). While non-empty, the candidate window is open.
    private var markedString = ""

    override var acceptsFirstResponder: Bool { true }

    // Transparent to the mouse: scrolling and text selection pass through to the
    // ScrollView beneath. Keyboard focus is granted programmatically (via the
    // SwiftUI focus toggle), and keyDown still reaches us as first responder.
    override func hitTest(_ point: NSPoint) -> NSView? { nil }

    override func becomeFirstResponder() -> Bool {
        let ok = super.becomeFirstResponder()
        if ok { onFocusChange?(true) }
        return ok
    }

    override func resignFirstResponder() -> Bool {
        let ok = super.resignFirstResponder()
        if ok { onFocusChange?(false) }
        return ok
    }

    override func keyDown(with event: NSEvent) {
        // While composing (IME candidate window open), let the input method have
        // every key so navigation/selection in the candidate list works.
        if !hasMarkedText(), let bytes = TerminalKeyEncoder.encodeControl(event) {
            onKey?(bytes)
            return
        }
        // Route through the input method: produces insertText (committed text,
        // including composed CJK) or setMarkedText (in-progress composition).
        interpretKeyEvents([event])
    }

    // Let Cmd-based shortcuts (copy, quit, etc.) pass through to the app.
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if event.modifierFlags.contains(.command) {
            return super.performKeyEquivalent(with: event)
        }
        return false
    }

    // MARK: - NSTextInputClient

    func insertText(_ string: Any, replacementRange: NSRange) {
        let text = (string as? NSAttributedString)?.string ?? (string as? String) ?? ""
        markedString = ""
        guard !text.isEmpty else { return }
        onKey?(text)
    }

    func setMarkedText(_ string: Any, selectedRange: NSRange, replacementRange: NSRange) {
        markedString = (string as? NSAttributedString)?.string ?? (string as? String) ?? ""
    }

    func unmarkText() { markedString = "" }

    func hasMarkedText() -> Bool { !markedString.isEmpty }

    func markedRange() -> NSRange {
        markedString.isEmpty ? NSRange(location: NSNotFound, length: 0)
                             : NSRange(location: 0, length: markedString.utf16.count)
    }

    func selectedRange() -> NSRange { NSRange(location: NSNotFound, length: 0) }

    func attributedSubstring(forProposedRange range: NSRange, actualRange: NSRangePointer?) -> NSAttributedString? {
        nil
    }

    func validAttributesForMarkedText() -> [NSAttributedString.Key] { [] }

    func characterIndex(for point: NSPoint) -> Int { NSNotFound }

    // Position the IME candidate window near the top-left of the terminal area.
    func firstRect(forCharacterRange range: NSRange, actualRange: NSRangePointer?) -> NSRect {
        guard let window = window else { return .zero }
        let viewRect = convert(bounds, to: nil)
        let screenRect = window.convertToScreen(viewRect)
        return NSRect(x: screenRect.minX + 20, y: screenRect.minY + 20, width: 1, height: 16)
    }

    override func doCommand(by selector: Selector) {
        // Swallow editor commands (insertNewline:, deleteBackward:, moveLeft:, …);
        // control keys are already handled in keyDown before reaching the IME.
    }
}
