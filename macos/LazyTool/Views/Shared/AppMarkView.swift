import AppKit
import SwiftUI

public struct AppMarkView: View {
    public let size: CGFloat

    public init(size: CGFloat = 48) {
        self.size = size
    }

    public var body: some View {
        content
            .frame(width: size, height: size)
    }

    @ViewBuilder
    private var content: some View {
        if let image = Self.appMarkImage {
            Image(nsImage: image)
                .renderingMode(.original)
                .resizable()
                .scaledToFit()
        } else {
            Image(systemName: "sparkles")
                .font(.system(size: size * 0.58, weight: .semibold))
                .foregroundStyle(Theme.primary)
        }
    }

    private static let appMarkImage: NSImage? = {
        guard let url = Bundle.main.url(forResource: "AppMark", withExtension: "png") else {
            return nil
        }
        return NSImage(contentsOf: url)
    }()
}
