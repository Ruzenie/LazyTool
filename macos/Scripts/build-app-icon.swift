import AppKit
import Foundation
import ImageIO
import UniformTypeIdentifiers

private func makeBitmapContext(size: Int) -> CGContext? {
    let colorSpace = CGColorSpaceCreateDeviceRGB()
    return CGContext(
        data: nil,
        width: size,
        height: size,
        bitsPerComponent: 8,
        bytesPerRow: size * 4,
        space: colorSpace,
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
    )
}

private func makeCleanedSourceImage(from sourceImage: NSImage, size: Int) -> CGImage? {
    guard let context = makeBitmapContext(size: size) else {
        return nil
    }

    let targetSize = NSSize(width: size, height: size)
    let graphicsContext = NSGraphicsContext(cgContext: context, flipped: false)
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = graphicsContext
    NSColor.clear.setFill()
    NSRect(origin: .zero, size: targetSize).fill()
    sourceImage.draw(
        in: NSRect(origin: .zero, size: targetSize),
        from: NSRect(origin: .zero, size: sourceImage.size),
        operation: .copy,
        fraction: 1.0
    )
    NSGraphicsContext.restoreGraphicsState()

    guard let pixelData = context.data?.assumingMemoryBound(to: UInt8.self) else {
        return nil
    }

    for y in 0..<size {
        for x in 0..<size {
            let index = (y * size + x) * 4
            let red = Int(pixelData[index])
            let green = Int(pixelData[index + 1])
            let blue = Int(pixelData[index + 2])
            let maxComponent = max(red, green, blue)
            let minComponent = min(red, green, blue)
            let colorSpread = maxComponent - minComponent
            let blueLead = blue - max(red, green)

            guard blue > 100, blueLead > 10, colorSpread > 22 else {
                pixelData[index] = 0
                pixelData[index + 1] = 0
                pixelData[index + 2] = 0
                pixelData[index + 3] = 0
                continue
            }

            pixelData[index + 3] = 255
        }
    }

    return context.makeImage()
}

private func opaqueBounds(in image: CGImage) -> CGRect? {
    let width = image.width
    let height = image.height
    guard let context = makeBitmapContext(size: width), width == height else {
        return nil
    }

    context.draw(image, in: CGRect(x: 0, y: 0, width: width, height: height))
    guard let pixelData = context.data?.assumingMemoryBound(to: UInt8.self) else {
        return nil
    }

    var minX = width
    var minY = height
    var maxX = 0
    var maxY = 0

    for y in 0..<height {
        for x in 0..<width {
            let alpha = pixelData[(y * width + x) * 4 + 3]
            if alpha > 8 {
                minX = min(minX, x)
                minY = min(minY, y)
                maxX = max(maxX, x)
                maxY = max(maxY, y)
            }
        }
    }

    guard minX <= maxX, minY <= maxY else {
        return nil
    }

    return CGRect(
        x: minX,
        y: minY,
        width: maxX - minX + 1,
        height: maxY - minY + 1
    )
}

private func cropToOpaqueBounds(_ image: CGImage) -> CGImage? {
    guard let bounds = opaqueBounds(in: image),
          let cropped = image.cropping(to: bounds) else {
        return image
    }
    return cropped
}

private func aspectFitRect(for image: CGImage, in rect: CGRect) -> CGRect {
    let imageRatio = CGFloat(image.width) / CGFloat(image.height)
    let rectRatio = rect.width / rect.height

    let fittedSize: CGSize
    if imageRatio > rectRatio {
        let width = rect.width
        fittedSize = CGSize(width: width, height: width / imageRatio)
    } else {
        let height = rect.height
        fittedSize = CGSize(width: height * imageRatio, height: height)
    }

    return CGRect(
        x: rect.midX - fittedSize.width / 2,
        y: rect.midY - fittedSize.height / 2,
        width: fittedSize.width,
        height: fittedSize.height
    )
}

private func makeAppMarkImage(from cleanedSourceImage: CGImage, size: Int) -> CGImage? {
    guard let context = makeBitmapContext(size: size) else {
        return nil
    }

    let bounds = CGRect(x: 0, y: 0, width: size, height: size)
    context.clear(bounds)
    context.interpolationQuality = .high

    let sourceBounds = opaqueBounds(in: cleanedSourceImage) ?? bounds
    guard let croppedImage = cropToOpaqueBounds(cleanedSourceImage) else { return nil }

    let padding = CGFloat(size) * 0.03
    let available = bounds.insetBy(dx: padding, dy: padding)
    let scale = min(available.width / sourceBounds.width, available.height / sourceBounds.height)
    let drawSize = CGSize(width: sourceBounds.width * scale, height: sourceBounds.height * scale)
    let drawRect = CGRect(
        x: (CGFloat(size) - drawSize.width) / 2,
        y: (CGFloat(size) - drawSize.height) / 2,
        width: drawSize.width,
        height: drawSize.height
    )
    context.draw(croppedImage, in: drawRect)

    return context.makeImage()
}

private func makeIconImage(from cleanedSourceImage: CGImage, size: Int) -> CGImage? {
    guard let context = makeBitmapContext(size: size) else {
        return nil
    }
    let iconSourceImage = cropToOpaqueBounds(cleanedSourceImage) ?? cleanedSourceImage

    let bounds = NSRect(origin: .zero, size: NSSize(width: size, height: size))
    let inset = CGFloat(size) * 0.11
    let iconRect = bounds.insetBy(dx: inset, dy: inset)
    let cornerRadius = iconRect.width * 0.22
    let backgroundPath = NSBezierPath(roundedRect: iconRect, xRadius: cornerRadius, yRadius: cornerRadius)
    let birdContainerRect = iconRect.insetBy(dx: iconRect.width * 0.03, dy: iconRect.height * 0.03)
    let fittedBirdRect = aspectFitRect(for: iconSourceImage, in: birdContainerRect)
    let birdScale: CGFloat = 0.90
    let birdDrawRect = CGRect(
        x: fittedBirdRect.midX - fittedBirdRect.width * birdScale / 2,
        y: fittedBirdRect.midY - fittedBirdRect.height * birdScale / 2,
        width: fittedBirdRect.width * birdScale,
        height: fittedBirdRect.height * birdScale
    )
    let graphicsContext = NSGraphicsContext(cgContext: context, flipped: false)

    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = graphicsContext
    context.interpolationQuality = .high

    NSColor.clear.setFill()
    bounds.fill()

    context.setShadow(
        offset: CGSize(width: 0, height: -CGFloat(size) * 0.012),
        blur: CGFloat(size) * 0.036,
        color: NSColor.black.withAlphaComponent(0.20).cgColor
    )
    NSColor(calibratedRed: 0.95, green: 0.97, blue: 1.0, alpha: 1).setFill()
    backgroundPath.fill()
    context.setShadow(offset: .zero, blur: 0)

    NSGraphicsContext.saveGraphicsState()
    backgroundPath.addClip()

    if let backgroundGradient = CGGradient(
        colorsSpace: CGColorSpaceCreateDeviceRGB(),
        colors: [
            NSColor(calibratedRed: 1.0, green: 1.0, blue: 1.0, alpha: 0.96).cgColor,
            NSColor(calibratedRed: 0.94, green: 0.97, blue: 1.0, alpha: 0.96).cgColor,
            NSColor(calibratedRed: 0.88, green: 0.93, blue: 1.0, alpha: 0.92).cgColor
        ] as CFArray,
        locations: [0.0, 0.66, 1.0]
    ) {
        context.drawLinearGradient(
            backgroundGradient,
            start: CGPoint(x: iconRect.minX, y: iconRect.maxY),
            end: CGPoint(x: iconRect.maxX, y: iconRect.minY),
            options: []
        )
    }

    if let highlightGradient = CGGradient(
        colorsSpace: CGColorSpaceCreateDeviceRGB(),
        colors: [
            NSColor.white.withAlphaComponent(0.32).cgColor,
            NSColor.white.withAlphaComponent(0.0).cgColor
        ] as CFArray,
        locations: [0.0, 1.0]
    ) {
        let highlightRect = iconRect.insetBy(dx: iconRect.width * 0.08, dy: iconRect.height * 0.08)
        context.drawRadialGradient(
            highlightGradient,
            startCenter: CGPoint(x: highlightRect.minX + highlightRect.width * 0.24, y: highlightRect.maxY - highlightRect.height * 0.20),
            startRadius: 0,
            endCenter: CGPoint(x: highlightRect.minX + highlightRect.width * 0.24, y: highlightRect.maxY - highlightRect.height * 0.20),
            endRadius: iconRect.width * 0.58,
            options: []
        )
    }

    if let birdGlow = CGGradient(
        colorsSpace: CGColorSpaceCreateDeviceRGB(),
        colors: [
            NSColor(calibratedRed: 0.12, green: 0.46, blue: 1.0, alpha: 0.15).cgColor,
            NSColor(calibratedRed: 0.24, green: 0.58, blue: 1.0, alpha: 0.06).cgColor,
            NSColor(calibratedRed: 0.24, green: 0.58, blue: 1.0, alpha: 0.0).cgColor
        ] as CFArray,
        locations: [0.0, 0.48, 1.0]
    ) {
        context.drawRadialGradient(
            birdGlow,
            startCenter: CGPoint(x: iconRect.midX + iconRect.width * 0.08, y: iconRect.midY),
            startRadius: 0,
            endCenter: CGPoint(x: iconRect.midX + iconRect.width * 0.08, y: iconRect.midY),
            endRadius: iconRect.width * 0.46,
            options: []
        )
    }

    context.setShadow(
        offset: CGSize(width: 0, height: 0),
        blur: CGFloat(size) * 0.018,
        color: NSColor(calibratedRed: 0.18, green: 0.50, blue: 1.0, alpha: 0.14).cgColor
    )
    context.draw(iconSourceImage, in: birdDrawRect)
    context.setShadow(offset: .zero, blur: 0)
    NSGraphicsContext.restoreGraphicsState()

    backgroundPath.lineWidth = max(2, CGFloat(size) * 0.012)
    NSColor(calibratedWhite: 0.10, alpha: 0.36).setStroke()
    backgroundPath.stroke()

    let blueBorderPath = NSBezierPath(
        roundedRect: iconRect.insetBy(dx: CGFloat(size) * 0.006, dy: CGFloat(size) * 0.006),
        xRadius: cornerRadius,
        yRadius: cornerRadius
    )
    blueBorderPath.lineWidth = max(1, CGFloat(size) * 0.005)
    NSColor(calibratedRed: 0.14, green: 0.42, blue: 1.0, alpha: 0.32).setStroke()
    blueBorderPath.stroke()

    let highlightBorderPath = NSBezierPath(
        roundedRect: iconRect.insetBy(dx: CGFloat(size) * 0.014, dy: CGFloat(size) * 0.014),
        xRadius: cornerRadius,
        yRadius: cornerRadius
    )
    highlightBorderPath.lineWidth = max(1, CGFloat(size) * 0.004)
    NSColor.white.withAlphaComponent(0.54).setStroke()
    highlightBorderPath.stroke()

    backgroundPath.lineWidth = max(1, CGFloat(size) * 0.004)
    NSColor.black.withAlphaComponent(0.16).setStroke()
    backgroundPath.stroke()

    let innerBorderPath = NSBezierPath(
        roundedRect: iconRect.insetBy(dx: CGFloat(size) * 0.002, dy: CGFloat(size) * 0.002),
        xRadius: cornerRadius,
        yRadius: cornerRadius
    )
    innerBorderPath.lineWidth = max(1, CGFloat(size) * 0.002)
    NSColor.black.withAlphaComponent(0.08).setStroke()
    innerBorderPath.stroke()

    NSGraphicsContext.restoreGraphicsState()

    return context.makeImage()
}

let arguments = CommandLine.arguments
guard arguments.count == 4 else {
    fputs("Usage: build-app-icon.swift <source-png> <output-icns> <output-mark-png>\n", stderr)
    exit(1)
}

let sourceURL = URL(fileURLWithPath: arguments[1])
let outputURL = URL(fileURLWithPath: arguments[2])
let markOutputURL = URL(fileURLWithPath: arguments[3])

guard let sourceImage = NSImage(contentsOf: sourceURL) else {
    fputs("Could not read source image at \(sourceURL.path)\n", stderr)
    exit(1)
}

let sizes = [16, 32, 64, 128, 256, 512, 1024]
guard let destination = CGImageDestinationCreateWithURL(
    outputURL as CFURL,
    UTType.icns.identifier as CFString,
    sizes.count,
    nil
) else {
    fputs("Could not create ICNS destination at \(outputURL.path)\n", stderr)
    exit(1)
}

for size in sizes {
    guard let cleanedSourceImage = makeCleanedSourceImage(from: sourceImage, size: size) else {
        fputs("Could not prepare source image for \(size)x\(size)\n", stderr)
        exit(1)
    }

    guard let cgImage = makeIconImage(from: cleanedSourceImage, size: size) else {
        fputs("Could not build CGImage for \(size)x\(size)\n", stderr)
        exit(1)
    }

    CGImageDestinationAddImage(destination, cgImage, nil)
}

guard CGImageDestinationFinalize(destination) else {
    fputs("Could not finalize ICNS file at \(outputURL.path)\n", stderr)
    exit(1)
}

guard let cleanedMarkSourceImage = makeCleanedSourceImage(from: sourceImage, size: 1024),
      let markImage = makeAppMarkImage(from: cleanedMarkSourceImage, size: 1024),
      let markDestination = CGImageDestinationCreateWithURL(
        markOutputURL as CFURL,
        UTType.png.identifier as CFString,
        1,
        nil
      ) else {
    fputs("Could not prepare app mark at \(markOutputURL.path)\n", stderr)
    exit(1)
}

CGImageDestinationAddImage(markDestination, markImage, nil)

guard CGImageDestinationFinalize(markDestination) else {
    fputs("Could not finalize app mark at \(markOutputURL.path)\n", stderr)
    exit(1)
}
