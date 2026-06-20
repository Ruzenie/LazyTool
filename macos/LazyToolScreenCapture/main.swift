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
    var emitStdout: Bool = false
}

struct CallbackPayload: Codable {
    let token: String
    let preview_id: String
    let result: ScreenCaptureResult
}

struct ScreenCaptureResult: Codable {
    let text: String
    let tags: [String]
    let scenes: [String]
    let barcodes: [String]
    let rectangles: Int
    let faces: Int
    let ocr_blocks: [OCRBlock]
    let image_path: String
    let mime_type: String
}

struct OCRBlock: Codable {
    let text: String
    let confidence: Float
    let x: Double
    let y: Double
    let width: Double
    let height: Double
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
            if args.emitStdout {
                try writeCallbackPayload(args: args, result: result)
            } else {
                try await sendCallback(args: args, result: result)
            }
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
            case "--stdout":
                args.emitStdout = true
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
        if args.callbackURL.isEmpty && !args.emitStdout { throw ScreenCaptureError.missingArgument("--callback-url") }
        if args.token.isEmpty { throw ScreenCaptureError.missingArgument("--token") }
        if args.previewID.isEmpty { throw ScreenCaptureError.missingArgument("--preview-id") }
        if args.outputDir.isEmpty { throw ScreenCaptureError.missingArgument("--output-dir") }
        return args
    }

    static func captureAndRecognize(args: Arguments) async throws -> ScreenCaptureResult {
        let image: CGImage
        if !args.imagePath.isEmpty {
            image = try loadImage(from: args.imagePath)
        } else {
            image = try await captureScreen(mode: args.mode)
        }
        let fileURL = try savePNG(image: image, to: args.outputDir)
        let preprocessed = preprocessImage(image)
        let blocks = try recognizeTextRobust(image: preprocessed, languages: args.languages)
        let text = blocks.map { $0.text }.joined(separator: "\n")
        if args.mode == "understand" {
            return try understandImage(image: image, imagePath: fileURL.path, languages: args.languages, blocks: blocks)
        }
        return ScreenCaptureResult(text: text, tags: [], scenes: [], barcodes: [], rectangles: 0, faces: 0, ocr_blocks: blocks, image_path: fileURL.path, mime_type: "image/png")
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

    static func understandImage(image: CGImage, imagePath: String, languages: [String], blocks: [OCRBlock]) throws -> ScreenCaptureResult {
        let text = blocks.map { $0.text }.joined(separator: "\n")
        let tags = (try? classifyImage(image: image)) ?? []
        let scenes = (try? classifyScenes(image: image)) ?? []
        let barcodes = (try? detectBarcodes(image: image)) ?? []
        let rectangles = (try? detectRectangles(image: image)) ?? 0
        let faces = (try? detectFaces(image: image)) ?? 0
        return ScreenCaptureResult(
            text: text,
            tags: tags,
            scenes: scenes,
            barcodes: barcodes,
            rectangles: rectangles,
            faces: faces,
            ocr_blocks: blocks,
            image_path: imagePath,
            mime_type: "image/png"
        )
    }

    static func recognizeTextRobust(image: CGImage, languages: [String]) throws -> [OCRBlock] {
        let base = try recognizeTextBlocks(image: image, languages: languages)
        if isGoodOCRResult(base) {
            return base
        }
        // Fallback: try rotating the image and pick the best result.
        var best = base
        for degrees in [90, 180, 270] {
            guard let rotated = rotateImage(image, byDegrees: degrees) else { continue }
            if let blocks = try? recognizeTextBlocks(image: rotated, languages: languages),
               ocrScore(blocks) > ocrScore(best) {
                best = blocks
            }
        }
        if best.isEmpty, let fast = try? recognizeTextBlocks(image: image, languages: languages, level: .fast) {
            best = fast
        }
        return best
    }

    static func isGoodOCRResult(_ blocks: [OCRBlock]) -> Bool {
        if blocks.isEmpty { return false }
        let avg = blocks.map { Double($0.confidence) }.reduce(0, +) / Double(blocks.count)
        return avg > 0.6
    }

    static func ocrScore(_ blocks: [OCRBlock]) -> Double {
        if blocks.isEmpty { return 0 }
        let confidenceScore = blocks.map { Double($0.confidence) }.reduce(0, +) / Double(blocks.count)
        let countScore = min(Double(blocks.count) * 0.05, 1.0)
        return confidenceScore * 0.7 + countScore * 0.3
    }

    static func recognizeTextBlocks(image: CGImage, languages: [String], level: VNRequestTextRecognitionLevel = .accurate) throws -> [OCRBlock] {
        let request = VNRecognizeTextRequest()
        request.recognitionLanguages = languages
        request.usesLanguageCorrection = true
        request.recognitionLevel = level

        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        do {
            try handler.perform([request])
        } catch {
            throw ScreenCaptureError.ocrFailed(error.localizedDescription)
        }

        guard let observations = request.results else { return [] }
        var blocks: [OCRBlock] = []
        for observation in observations {
            guard let candidate = observation.topCandidates(1).first else { continue }
            let box = observation.boundingBox
            blocks.append(OCRBlock(
                text: candidate.string,
                confidence: candidate.confidence,
                x: Double(box.origin.x),
                y: Double(box.origin.y),
                width: Double(box.size.width),
                height: Double(box.size.height)
            ))
        }
        // Vision's boundingBox origin is bottom-left. Sort top-to-bottom, left-to-right.
        return blocks.sorted {
            let yGap = abs($0.y - $1.y)
            if yGap > 0.02 { return $0.y > $1.y }
            return $0.x < $1.x
        }
    }

    static func preprocessImage(_ image: CGImage) -> CGImage {
        let ciImage = CIImage(cgImage: image)
        guard let filter = CIFilter(name: "CIColorControls") else { return image }
        filter.setValue(ciImage, forKey: kCIInputImageKey)
        filter.setValue(1.15, forKey: kCIInputContrastKey)
        filter.setValue(0.05, forKey: kCIInputBrightnessKey)
        guard let output = filter.outputImage,
              let cgImage = CIContext().createCGImage(output, from: output.extent) else {
            return image
        }
        return cgImage
    }

    static func rotateImage(_ image: CGImage, byDegrees degrees: Int) -> CGImage? {
        let radians = CGFloat(degrees) * .pi / 180
        let width = CGFloat(image.width)
        let height = CGFloat(image.height)
        let newWidth = (degrees == 90 || degrees == 270) ? height : width
        let newHeight = (degrees == 90 || degrees == 270) ? width : height
        guard let colorSpace = image.colorSpace else { return nil }
        guard let context = CGContext(
            data: nil,
            width: Int(newWidth),
            height: Int(newHeight),
            bitsPerComponent: image.bitsPerComponent,
            bytesPerRow: 0,
            space: colorSpace,
            bitmapInfo: image.bitmapInfo.rawValue
        ) else { return nil }

        context.translateBy(x: newWidth / 2, y: newHeight / 2)
        context.rotate(by: radians)
        context.translateBy(x: -width / 2, y: -height / 2)
        context.draw(image, in: CGRect(x: 0, y: 0, width: width, height: height))
        return context.makeImage()
    }

    static func classifyImage(image: CGImage) throws -> [String] {
        let request = VNClassifyImageRequest()
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        guard let observations = request.results else { return [] }
        return observations
            .filter { $0.confidence > 0.5 }
            .prefix(5)
            .map { $0.identifier }
    }

    static func classifyScenes(image: CGImage) throws -> [String] {
        // VNClassifyImageRequest already covers scene categories; this helper
        // keeps the output field separate for downstream formatting.
        let request = VNClassifyImageRequest()
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        guard let observations = request.results else { return [] }
        let sceneKeywords = ["indoor", "outdoor", "nature", "urban", "landscape", "portrait", "screenshot", "text", "document"]
        return observations
            .filter { $0.confidence > 0.4 }
            .filter { observation in
                let id = observation.identifier.lowercased()
                return sceneKeywords.contains { id.contains($0) }
            }
            .prefix(3)
            .map { $0.identifier }
    }

    static func detectBarcodes(image: CGImage) throws -> [String] {
        let request = VNDetectBarcodesRequest()
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        guard let observations = request.results else { return [] }
        return observations.compactMap { $0.payloadStringValue }
    }

    static func detectRectangles(image: CGImage) throws -> Int {
        let request = VNDetectRectanglesRequest()
        request.maximumObservations = 20
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        return request.results?.count ?? 0
    }

    static func detectFaces(image: CGImage) throws -> Int {
        let request = VNDetectFaceRectanglesRequest()
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        return request.results?.count ?? 0
    }

    static func sendCallback(args: Arguments, result: ScreenCaptureResult) async throws {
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

    static func writeCallbackPayload(args: Arguments, result: ScreenCaptureResult) throws {
        let payload = CallbackPayload(token: args.token, preview_id: args.previewID, result: result)
        let data = try JSONEncoder().encode(payload)
        FileHandle.standardOutput.write(data)
    }
}
