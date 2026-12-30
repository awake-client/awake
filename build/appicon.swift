// Draws the application icon, appicon.png, on the grid of macOS: a 824 pixel
// square with continuous corners, centered in 1024 pixels. macOS 26 shrinks
// any other shape onto a gray tile.
//
//   swift build/appicon.swift build/appicon.png
import SwiftUI

let side = 1024.0
let tile = 824.0

func color(_ hex: Int) -> Color {
  Color(
    .sRGB, red: Double(hex >> 16 & 255) / 255, green: Double(hex >> 8 & 255) / 255,
    blue: Double(hex & 255) / 255)
}

func vertical(_ top: Int, _ bottom: Int) -> LinearGradient {
  LinearGradient(colors: [color(top), color(bottom)], startPoint: .top, endPoint: .bottom)
}

struct Sun: Shape {
  func path(in bounds: CGRect) -> Path {
    var path = Path()
    path.addArc(
      center: CGPoint(x: bounds.midX, y: bounds.maxY), radius: bounds.height,
      startAngle: .degrees(180), endAngle: .degrees(0), clockwise: false)
    path.closeSubpath()
    return path
  }
}

struct Icon: View {
  var body: some View {
    ZStack {
      RoundedRectangle(cornerRadius: 185.4, style: .continuous)
        .fill(vertical(0x16161D, 0x0B0B11)).frame(width: tile, height: tile)
      Sun().fill(vertical(0xFBBB36, 0xFD6435)).frame(width: 456, height: 228).position(x: 512, y: 457)
      bar(width: 650, height: 23, y: 592, 0xFC9B30, 0xF98533)
      bar(width: 322, height: 23, y: 648, 0xFC8530, 0xFB702E)
      bar(width: 194, height: 20, y: 697, 0xFA6F30, 0xFC5C2D)
    }.frame(width: side, height: side)
  }

  func bar(width: Double, height: Double, y: Double, _ top: Int, _ bottom: Int) -> some View {
    Capsule().fill(vertical(top, bottom)).frame(width: width, height: height).position(x: 512, y: y)
  }
}

@MainActor func draw() {
  let renderer = ImageRenderer(content: Icon())
  let image = NSBitmapImageRep(cgImage: renderer.cgImage!)
  try! image.representation(using: .png, properties: [:])!
    .write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
}
MainActor.assumeIsolated { draw() }
