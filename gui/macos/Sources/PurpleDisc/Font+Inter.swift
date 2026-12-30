import SwiftUI

extension Font {
    /// Inter at a text style's size; the headline keeps its bold.
    static func inter(_ style: Font.TextStyle) -> Font {
        let f = Font.custom("Inter PD", size: interSize(style), relativeTo: style)
        return style == .headline ? f.weight(.bold) : f
    }

    /// The titles every app shares, at the macOS body of 13: a page's title (large title, 26) and
    /// a section's or a panel's (title 3, 15), both semibold.
    static let pageTitle = inter(size: 26, weight: .semibold)
    static let sectionTitle = inter(size: 15, weight: .semibold)

    /// Inter at a fixed size.
    static func inter(size: CGFloat, weight: Font.Weight = .regular) -> Font {
        .custom("Inter PD", size: size).weight(weight)
    }

    // The text styles' sizes on macOS.
    private static func interSize(_ style: Font.TextStyle) -> CGFloat {
        switch style {
        case .largeTitle: 26
        case .title: 22
        case .title2: 17
        case .title3: 15
        case .headline, .body: 13
        case .callout: 12
        case .subheadline: 11
        case .footnote, .caption, .caption2: 10
        @unknown default: 13
        }
    }
}
