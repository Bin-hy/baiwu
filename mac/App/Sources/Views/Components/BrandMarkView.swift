import AppKit
import SwiftUI

struct BrandMarkView: View {
    let size: CGFloat
    var radius: CGFloat?
    var shadow: Bool = true

    var body: some View {
        Group {
            if let image = NSImage(named: "BrandMark") {
                Image(nsImage: image)
                    .resizable()
                    .interpolation(.high)
            } else {
                Image(systemName: "shield.lefthalf.filled")
                    .resizable()
                    .scaledToFit()
                    .padding(size * 0.2)
                    .foregroundStyle(.white)
            }
        }
        .frame(width: size, height: size)
        .background(Color.accentColor)
        .clipShape(RoundedRectangle(cornerRadius: radius ?? size * 0.24, style: .continuous))
        .shadow(color: shadow ? Color.black.opacity(0.18) : .clear, radius: size * 0.1, y: size * 0.04)
    }
}
