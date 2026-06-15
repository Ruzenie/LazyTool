import Foundation
import ScreenCaptureKit

/// Requests Screen Recording permission proactively on app launch.
///
/// Accessing `SCShareableContent.current` is the standard way to trigger the
/// system permission prompt. The result is cached by macOS; subsequent calls
/// return immediately once the user has made a decision.
public enum ScreenCapturePermissionService {
    public static func requestIfNeeded() async {
        do {
            _ = try await SCShareableContent.current
        } catch {
            // The user may have denied permission. The OCR helper will surface
            // a descriptive error when an actual capture is attempted.
            Logger.shared.log("Screen recording permission not granted: \(error.localizedDescription)")
        }
    }
}

/// Minimal shared logger for non-UI diagnostics.
private final class Logger {
    static let shared = Logger()
    private let dateFormatter: DateFormatter

    private init() {
        dateFormatter = DateFormatter()
        dateFormatter.dateFormat = "yyyy-MM-dd HH:mm:ss"
    }

    func log(_ message: String) {
        let timestamp = dateFormatter.string(from: Date())
        let line = "[\(timestamp)] [ScreenCapturePermission] \(message)\n"
        if let data = line.data(using: .utf8) {
            FileHandle.standardError.write(data)
        }
    }
}
