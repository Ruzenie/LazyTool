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

final class KeyCaptureNSView: NSView {
    var onKey: ((String) -> Void)?
    var onFocusChange: ((Bool) -> Void)?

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
        if let bytes = TerminalKeyEncoder.encode(event) {
            onKey?(bytes)
        }
        // Fully consume the key so it does not beep or trigger other handlers
        // while the terminal holds focus.
    }

    // Let Cmd-based shortcuts (copy, quit, etc.) pass through to the app.
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        if event.modifierFlags.contains(.command) {
            return super.performKeyEquivalent(with: event)
        }
        return false
    }
}
