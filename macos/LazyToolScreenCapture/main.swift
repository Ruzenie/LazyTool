import Foundation
import CoreGraphics
import CoreImage
import ScreenCaptureKit
import Vision
import UniformTypeIdentifiers

struct Arguments {
    var callbackURL: String = ""
    var token: String = ""
    var previewID: String = ""
    var outputDir: String = ""
    var mode: String = "screen"
    var imagePath: String = ""
    var languages: [String] = ["zh-Hans", "en-US"]
}

struct CallbackPayload: Codable {
    let token: String
    let preview_id: String
    let result: OCRResult
}

struct OCRResult: Codable {
    let text: String
    let image_path: String
    let mime_type: String
}

enum ScreenCaptureError: Error, CustomStringConvertible {
    case missingArgument(String)
    case invalidURL(String)
    case captureFailed(String)
    case ocrFailed(String)
    case callbackFailed(String)
    case saveFailed(String)

    var description: String {
        switch self {
        case .missingArgument(let key): return "missing required argument: \(key)"
        case .invalidURL(let url): return "invalid callback URL: \(url)"
        case .captureFailed(let reason): return "screen capture failed: \(reason)"
        case .ocrFailed(let reason): return "OCR failed: \(reason)"
        case .callbackFailed(let reason): return "callback failed: \(reason)"
        case .saveFailed(let reason): return "save image failed: \(reason)"
        }
    }
}

@main
struct LazyToolScreenCapture {
    static func main() async {
        do {
            let args = try parseArguments()
            let result = try await captureAndRecognize(args: args)
            try await sendCallback(args: args, result: result)
        } catch {
            let message = (error as? ScreenCaptureError)?.description ?? error.localizedDescription
            FileHandle.standardError.write(Data("[lazy-tool-ocr] \(message)\n".utf8))
            exit(1)
        }
    }

    static func parseArguments() throws -> Arguments {
        var args = Arguments()
        let arguments = Array(CommandLine.arguments.dropFirst())
        var index = 0
        while index < arguments.count {
            let arg = arguments[index]
            switch arg {
            case "--callback-url":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--callback-url") }
                args.callbackURL = arguments[index]
            case "--token":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--token") }
                args.token = arguments[index]
            case "--preview-id":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--preview-id") }
                args.previewID = arguments[index]
            case "--output-dir":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--output-dir") }
                args.outputDir = arguments[index]
            case "--mode":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--mode") }
                args.mode = arguments[index]
            case "--image-path":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--image-path") }
                args.imagePath = arguments[index]
            case "--lang":
                index += 1
                guard index < arguments.count else { throw ScreenCaptureError.missingArgument("--lang") }
                let languages = arguments[index].split(separator: ",").map { String($0).trimmingCharacters(in: .whitespaces) }
                if !languages.isEmpty { args.languages = languages }
            default:
                break
            }
            index += 1
        }
        if args.callbackURL.isEmpty { throw ScreenCaptureError.missingArgument("--callback-url") }
        if args.token.isEmpty { throw ScreenCaptureError.missingArgument("--token") }
        if args.previewID.isEmpty { throw ScreenCaptureError.missingArgument("--preview-id") }
        if args.outputDir.isEmpty { throw ScreenCaptureError.missingArgument("--output-dir") }
        return args
    }

    static func captureAndRecognize(args: Arguments) async throws -> OCRResult {
        let image: CGImage
        if !args.imagePath.isEmpty {
            image = try loadImage(from: args.imagePath)
        } else {
            image = try await captureScreen(mode: args.mode)
        }
        let fileURL = try savePNG(image: image, to: args.outputDir)
        let text = try recognizeText(image: image, languages: args.languages)
        return OCRResult(text: text, image_path: fileURL.path, mime_type: "image/png")
    }

    static func loadImage(from path: String) throws -> CGImage {
        let url = URL(fileURLWithPath: path)
        guard FileManager.default.fileExists(atPath: path) else {
            throw ScreenCaptureError.captureFailed("image file not found: \(path)")
        }
        guard let source = CGImageSourceCreateWithURL(url as CFURL, nil),
              let cgImage = CGImageSourceCreateImageAtIndex(source, 0, nil) else {
            throw ScreenCaptureError.captureFailed("failed to load image: \(path)")
        }
        return cgImage
    }

    static func captureScreen(mode: String) async throws -> CGImage {
        let content = try await SCShareableContent.current
        guard let display = content.displays.first else {
            throw ScreenCaptureError.captureFailed("no shareable display found")
        }
        let filter = SCContentFilter(display: display, excludingApplications: [], exceptingWindows: [])
        let configuration = SCStreamConfiguration()
        configuration.width = display.width
        configuration.height = display.height
        configuration.showsCursor = false

        let sampleBuffer = try await SCScreenshotManager.captureSampleBuffer(
            contentFilter: filter,
            configuration: configuration
        )
        guard let imageBuffer = sampleBuffer.imageBuffer else {
            throw ScreenCaptureError.captureFailed("screenshot returned no image buffer")
        }
        let ciImage = CIImage(cvImageBuffer: imageBuffer)
        let context = CIContext(options: nil)
        guard let cgImage = context.createCGImage(ciImage, from: ciImage.extent) else {
            throw ScreenCaptureError.captureFailed("failed to convert screenshot to CGImage")
        }
        return cgImage
    }

    static func savePNG(image: CGImage, to directory: String) throws -> URL {
        let fileManager = FileManager.default
        try? fileManager.createDirectory(atPath: directory, withIntermediateDirectories: true)
        let filename = "ocr-\(UUID().uuidString).png"
        let fileURL = URL(fileURLWithPath: directory).appendingPathComponent(filename)

        guard let destination = CGImageDestinationCreateWithURL(
            fileURL as CFURL,
            UTType.png.identifier as CFString,
            1,
            nil
        ) else {
            throw ScreenCaptureError.saveFailed("cannot create image destination")
        }
        CGImageDestinationAddImage(destination, image, nil)
        if !CGImageDestinationFinalize(destination) {
            throw ScreenCaptureError.saveFailed("failed to write PNG")
        }
        return fileURL
    }

    static func recognizeText(image: CGImage, languages: [String]) throws -> String {
        let request = VNRecognizeTextRequest()
        request.recognitionLanguages = languages
        request.usesLanguageCorrection = true
        request.recognitionLevel = .accurate

        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        do {
            try handler.perform([request])
        } catch {
            throw ScreenCaptureError.ocrFailed(error.localizedDescription)
        }

        guard let observations = request.results else { return "" }
        let lines = observations.compactMap { observation -> String? in
            observation.topCandidates(1).first?.string
        }
        return lines.joined(separator: "\n")
    }

    static func sendCallback(args: Arguments, result: OCRResult) async throws {
        guard let url = URL(string: args.callbackURL) else {
            throw ScreenCaptureError.invalidURL(args.callbackURL)
        }
        let payload = CallbackPayload(token: args.token, preview_id: args.previewID, result: result)
        let data = try JSONEncoder().encode(payload)

        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = data

        do {
            let (_, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                throw ScreenCaptureError.callbackFailed("unexpected response \(response)")
            }
        } catch {
            throw ScreenCaptureError.callbackFailed(error.localizedDescription)
        }
    }
}
