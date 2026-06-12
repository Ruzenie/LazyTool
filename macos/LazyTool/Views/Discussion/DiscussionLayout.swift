import Foundation

/// Pure width-resolution logic for the discussion room's responsive layout,
/// kept free of SwiftUI so the breakpoints and clamps are unit-testable.
public enum DiscussionLayoutMode: Equatable {
    /// One full-width pane with a chat/artifact switch and an avatar strip.
    case single
    /// Avatar-only participant rail + flexible chat + artifact panel.
    case dual(artifactWidth: CGFloat)
    /// Full participant column + flexible chat + artifact panel.
    case triple(participantWidth: CGFloat, artifactWidth: CGFloat)
}

public enum DiscussionLayout {
    public static let singleMaxWidth: CGFloat = 720
    public static let dualMaxWidth: CGFloat = 1140
    public static let participantRailWidth: CGFloat = 64

    public static func resolve(availableWidth: CGFloat) -> DiscussionLayoutMode {
        if availableWidth < singleMaxWidth {
            return .single
        }
        if availableWidth < dualMaxWidth {
            let artifact = min(max(availableWidth * 0.36, 300), 400)
            return .dual(artifactWidth: artifact)
        }
        let participant = min(max(availableWidth * 0.20, 220), 280)
        let artifact = min(max(availableWidth * 0.32, 340), 420)
        return .triple(participantWidth: participant, artifactWidth: artifact)
    }
}
