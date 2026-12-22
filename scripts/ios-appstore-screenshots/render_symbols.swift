import AppKit
import Foundation

guard CommandLine.arguments.count >= 2 else {
    fputs("usage: render_symbols.swift <output-dir>\n", stderr)
    exit(1)
}

let outDir = CommandLine.arguments[1]
try FileManager.default.createDirectory(atPath: outDir, withIntermediateDirectories: true)

let specs: [(String, String, CGFloat, NSFont.Weight)] = [
    ("plus", "plus", 44, .medium),
    ("power", "power", 40, .medium),
    ("airplane", "airplane", 56, .semibold),
    ("airdrop", "airplayaudio", 48, .medium),
    ("wifi", "wifi", 56, .semibold),
    ("antenna", "antenna.radiowaves.left.and.right", 52, .semibold),
    ("music", "music.note", 52, .medium),
    ("backward", "backward.fill", 42, .medium),
    ("play", "play.fill", 50, .medium),
    ("forward", "forward.fill", 42, .medium),
    ("lock_rot", "lock.rotation", 56, .medium),
    ("mirror", "rectangle.on.rectangle", 52, .medium),
    ("moon", "moon.fill", 48, .semibold),
    ("sun", "sun.max.fill", 56, .medium),
    ("speaker", "speaker.wave.2.fill", 52, .medium),
    ("flashlight", "flashlight.off.fill", 56, .medium),
    ("timer", "timer", 56, .medium),
    ("calc", "plus.forwardslash.minus", 52, .medium),
    ("camera", "camera.fill", 54, .medium),
    ("clipboard", "doc.on.clipboard", 64, .semibold),
    ("checkmark", "checkmark", 68, .bold),
    ("heart", "heart.fill", 26, .medium),
    ("home", "house.fill", 26, .medium),
]

for (file, name, pt, weight) in specs {
    let cfg = NSImage.SymbolConfiguration(pointSize: pt, weight: weight)
        .applying(.init(paletteColors: [.white]))
    guard let img = NSImage(systemSymbolName: name, accessibilityDescription: nil)?.withSymbolConfiguration(cfg) else {
        fputs("missing SF Symbol: \(name)\n", stderr)
        exit(1)
    }
    let pad: CGFloat = 16
    let sz = NSSize(width: ceil(img.size.width + pad * 2), height: ceil(img.size.height + pad * 2))
    let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil,
        pixelsWide: Int(sz.width * 2),
        pixelsHigh: Int(sz.height * 2),
        bitsPerSample: 8,
        samplesPerPixel: 4,
        hasAlpha: true,
        isPlanar: false,
        colorSpaceName: .deviceRGB,
        bytesPerRow: 0,
        bitsPerPixel: 0
    )!
    rep.size = sz
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    img.draw(in: NSRect(x: pad, y: pad, width: img.size.width, height: img.size.height))
    NSGraphicsContext.restoreGraphicsState()
    let data = rep.representation(using: .png, properties: [:])!
    try data.write(to: URL(fileURLWithPath: "\(outDir)/\(file).png"))
}
