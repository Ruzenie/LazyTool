import SwiftUI

/// Coarse window width classes used for responsive layout decisions.
/// Injected once at the main window root; views read it via
/// `@Environment(\.windowWidthClass)` instead of adding per-view GeometryReaders.
public enum WindowWidthClass: Comparable, Sendable {
    case compact
    case regular
    case wide

    public static func resolve(width: CGFloat) -> WindowWidthClass {
        switch width {
        case ..<1080: return .compact
        case ..<1440: return .regular
        default: return .wide
        }
    }
}

private struct WindowWidthClassKey: EnvironmentKey {
    static let defaultValue: WindowWidthClass = .regular
}

private struct WindowWidthKey: EnvironmentKey {
    static let defaultValue: CGFloat = 1100
}

public extension EnvironmentValues {
    var windowWidthClass: WindowWidthClass {
        get { self[WindowWidthClassKey.self] }
        set { self[WindowWidthClassKey.self] = newValue }
    }

    var windowWidth: CGFloat {
        get { self[WindowWidthKey.self] }
        set { self[WindowWidthKey.self] = newValue }
    }
}
