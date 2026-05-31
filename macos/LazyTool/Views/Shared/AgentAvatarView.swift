import SwiftUI
import AppKit

public struct AgentAvatarView: View {
    private let id: String
    private let name: String
    private let size: CGFloat
    private let showsRing: Bool
    private let symbolOverride: String?
    private let accentOverride: String?
    private let backgroundOverride: String?
    private let imageDataURL: String?

    public init(
        id: String,
        name: String,
        size: CGFloat = 32,
        showsRing: Bool = false,
        symbol: String? = nil,
        accentHex: String? = nil,
        backgroundHex: String? = nil,
        imageDataURL: String? = nil
    ) {
        self.id = id
        self.name = name
        self.size = size
        self.showsRing = showsRing
        symbolOverride = symbol
        accentOverride = accentHex
        backgroundOverride = backgroundHex
        self.imageDataURL = imageDataURL
    }

    public init(participant: Discussion.Participant, size: CGFloat = 32, showsRing: Bool = false) {
        self.init(
            id: participant.id,
            name: participant.name,
            size: size,
            showsRing: showsRing,
            symbol: participant.avatarSymbol,
            accentHex: participant.avatarAccent,
            backgroundHex: participant.avatarBackground,
            imageDataURL: participant.avatarImage
        )
    }

    public var body: some View {
        let style = AgentAvatarCatalog.style(
            for: id,
            name: name,
            symbol: symbolOverride,
            accentHex: accentOverride,
            backgroundHex: backgroundOverride
        )
        ZStack {
            RoundedRectangle(cornerRadius: max(8, size * 0.28), style: .continuous)
                .fill(style.background)
            if let image = AgentAvatarImage.image(from: imageDataURL) ?? AgentAvatarImage.bundledImage(for: id) {
                Image(nsImage: image)
                    .resizable()
                    .scaledToFill()
                    .frame(width: size, height: size)
                    .clipShape(RoundedRectangle(cornerRadius: max(8, size * 0.28), style: .continuous))
            } else {
                Image(systemName: style.symbol)
                    .font(.system(size: max(11, size * 0.43), weight: .semibold))
                    .foregroundStyle(style.foreground)
            }
        }
        .frame(width: size, height: size)
        .overlay {
            RoundedRectangle(cornerRadius: max(8, size * 0.28), style: .continuous)
                .stroke(showsRing ? style.foreground.opacity(0.36) : Color.white.opacity(0.58), lineWidth: Theme.hairline)
        }
        .help(name)
    }
}

private enum AgentAvatarImage {
    static func image(from dataURL: String?) -> NSImage? {
        guard let dataURL = dataURL?.trimmingCharacters(in: .whitespacesAndNewlines),
              !dataURL.isEmpty,
              let comma = dataURL.firstIndex(of: ",") else {
            return nil
        }
        let base64 = String(dataURL[dataURL.index(after: comma)...])
        guard let data = Data(base64Encoded: base64) else {
            return nil
        }
        return NSImage(data: data)
    }

    static func bundledImage(for id: String) -> NSImage? {
        guard bundledAvatarIDs.contains(id),
              let url = Bundle.main.url(
                forResource: id,
                withExtension: "png",
                subdirectory: "AgentAvatars"
              ) else {
            return nil
        }
        return NSImage(contentsOf: url)
    }

    private static let bundledAvatarIDs: Set<String> = [
        "requirements_analyst",
        "product_analyst",
        "architecture_engineer",
        "implementation_planner",
        "risk_assessor",
        "test_engineer",
        "frontend_engineer",
        "backend_engineer",
        "data_modeling_engineer",
        "security_engineer",
        "performance_engineer",
        "operations_engineer",
        "solution_writer",
        "plan_decomposer",
        "task_dispatcher",
        "code_reviewer"
    ]
}

public enum AgentAvatarCatalog {
    public struct Style {
        public let symbol: String
        public let foreground: Color
        public let background: Color
    }

    public static func style(
        for id: String,
        name: String,
        symbol: String? = nil,
        accentHex: String? = nil,
        backgroundHex: String? = nil
    ) -> Style {
        if let symbol = symbol?.trimmingCharacters(in: .whitespacesAndNewlines),
           !symbol.isEmpty {
            let fallback = fallbackStyle(seed: id.isEmpty ? name : id)
            return style(
                symbol: symbol,
                accent: color(hexString: accentHex, fallback: fallback.foreground),
                background: color(hexString: backgroundHex, fallback: fallback.background)
            )
        }

        switch id {
        case "requirements_analyst":
            return style(symbol: "magnifyingglass", accent: Color(hex: 0x3370FF), background: Color(hex: 0xE8F0FF))
        case "product_analyst":
            return style(symbol: "chart.bar.fill", accent: Color(hex: 0x0F9F8F), background: Color(hex: 0xE4F7F4))
        case "architecture_engineer":
            return style(symbol: "square.stack.3d.up.fill", accent: Color(hex: 0x6D5BD0), background: Color(hex: 0xEFECFF))
        case "implementation_planner":
            return style(symbol: "list.bullet.rectangle", accent: Color(hex: 0x2F80ED), background: Color(hex: 0xE7F0FE))
        case "risk_assessor":
            return style(symbol: "exclamationmark.triangle.fill", accent: Color(hex: 0xD65A31), background: Color(hex: 0xFFF0E8))
        case "test_engineer":
            return style(symbol: "checkmark.seal.fill", accent: Color(hex: 0x2FA66A), background: Color(hex: 0xE7F7EE))
        case "frontend_engineer":
            return style(symbol: "macwindow", accent: Color(hex: 0x2D7FF9), background: Color(hex: 0xEAF2FF))
        case "backend_engineer":
            return style(symbol: "terminal.fill", accent: Color(hex: 0x47606F), background: Color(hex: 0xEAF0F3))
        case "data_modeling_engineer":
            return style(symbol: "cylinder.fill", accent: Color(hex: 0x9061C2), background: Color(hex: 0xF2EAF8))
        case "security_engineer":
            return style(symbol: "lock.shield.fill", accent: Color(hex: 0xC73E4A), background: Color(hex: 0xFDEBED))
        case "performance_engineer":
            return style(symbol: "speedometer", accent: Color(hex: 0xC57D00), background: Color(hex: 0xFFF4D8))
        case "operations_engineer":
            return style(symbol: "gearshape.2.fill", accent: Color(hex: 0x3E7C59), background: Color(hex: 0xE8F4ED))
        case "solution_writer":
            return style(symbol: "doc.text.fill", accent: Color(hex: 0x5C6BC0), background: Color(hex: 0xECEFFD))
        case "plan_decomposer":
            return style(symbol: "list.number", accent: Color(hex: 0x0077B6), background: Color(hex: 0xE4F3FB))
        case "task_dispatcher":
            return style(symbol: "paperplane.fill", accent: Color(hex: 0xB56B20), background: Color(hex: 0xFFF1E2))
        case "code_reviewer":
            return style(symbol: "checkmark.circle.fill", accent: Color(hex: 0x5470C6), background: Color(hex: 0xEDF1FF))
        case Discussion.humanParticipantID:
            return style(symbol: "person.fill", accent: Theme.primary, background: Theme.primarySoft)
        default:
            return fallbackStyle(seed: id.isEmpty ? name : id)
        }
    }

    private static func style(symbol: String, accent: Color, background: Color) -> Style {
        Style(symbol: symbol, foreground: accent, background: background)
    }

    private static func fallbackStyle(seed: String) -> Style {
        let palettes: [(symbol: String, accent: UInt, background: UInt)] = [
            ("sparkles", 0x3370FF, 0xE8F0FF),
            ("wand.and.stars", 0x0F9F8F, 0xE4F7F4),
            ("hammer.fill", 0x6D5BD0, 0xEFECFF),
            ("bolt.fill", 0xC57D00, 0xFFF4D8),
            ("bubble.left.and.text.bubble.right.fill", 0x5470C6, 0xEDF1FF)
        ]
        let indexSeed = seed.unicodeScalars.reduce(0) { partial, scalar in
            (partial &* 31 &+ Int(scalar.value)) & 0x7fffffff
        }
        let index = indexSeed % palettes.count
        let palette = palettes[index]
        return style(
            symbol: palette.symbol,
            accent: Color(hex: palette.accent),
            background: Color(hex: palette.background)
        )
    }

    private static func color(hexString: String?, fallback: Color) -> Color {
        guard var value = hexString?.trimmingCharacters(in: .whitespacesAndNewlines),
              !value.isEmpty else {
            return fallback
        }
        if value.hasPrefix("#") {
            value.removeFirst()
        }
        guard value.count == 6, let hex = UInt(value, radix: 16) else {
            return fallback
        }
        return Color(hex: hex)
    }
}
