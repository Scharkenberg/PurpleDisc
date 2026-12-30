import AppKit
import ImageIO

/// Deezer's CDN serves a cover at any of these sizes ("/250x250-" in the URL): the smallest that
/// covers the pixels shown is asked for, as the other apps do.
enum CoverSize {
    static let sides = [56, 250, 500, 1000]

    static func side(forPixels px: CGFloat) -> Int { sides.first { CGFloat($0) >= px } ?? sides[sides.count - 1] }

    static func sized(_ url: String, px: CGFloat) -> String {
        guard url.contains("dzcdn.net/images/"), let r = url.range(of: #"/\d+x\d+-"#, options: .regularExpression) else { return url }
        let s = side(forPixels: px)
        return url.replacingCharacters(in: r, with: "/\(s)x\(s)-")
    }

    /// The picture in data decoded at no more than px across (a thumbnail, not the whole image).
    static func thumbnail(_ data: Data, px: CGFloat) -> CGImage? {
        guard let src = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let opts: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceShouldCacheImmediately: true,
            kCGImageSourceThumbnailMaxPixelSize: max(1, Int(px.rounded(.up))),
        ]
        return CGImageSourceCreateThumbnailAtIndex(src, 0, opts as CFDictionary)
    }
}

/// Covers through the engine (DZFetch: its pictures cache and its offline rule), at the CDN size
/// that covers the size shown, decoded at that size off the main thread, kept in memory bounded
/// by their decoded bytes.
@MainActor
enum Covers {
    private static let cache: NSCache<NSString, NSImage> = {
        let c = NSCache<NSString, NSImage>()
        c.totalCostLimit = 64 << 20
        return c
    }()

    // At most six covers fetched at once; a second request for one cover joins the first.
    private static var running: [NSString: Task<NSImage?, Never>] = [:]
    private static var slots = 6
    private static var waiting: [CheckedContinuation<Void, Never>] = []

    private static func acquire() async {
        if slots > 0 { slots -= 1; return }
        await withCheckedContinuation { waiting.append($0) }
    }

    private static func release() {
        if waiting.isEmpty { slots += 1 } else { waiting.removeFirst().resume() }
    }

    private static func key(_ url: String, px: CGFloat) -> NSString { "\(CoverSize.sized(url, px: px))@\(Int(px))" as NSString }

    /// The cover when it is already decoded: a view starts from it, with no placeholder in between.
    static func cached(_ url: String, px: CGFloat) -> NSImage? {
        guard !url.isEmpty, px > 0 else { return nil }
        return cache.object(forKey: key(url, px: px))
    }

    static func image(_ url: String, px: CGFloat) async -> NSImage? {
        guard !url.isEmpty, px > 0 else { return nil }
        let sized = CoverSize.sized(url, px: px)
        let key = key(url, px: px)
        if let hit = cache.object(forKey: key) { return hit }
        if let t = running[key] { return await t.value }
        let t = Task<NSImage?, Never> {
            await acquire()
            let cg = await Task.detached(priority: .utility) { () -> CGImage? in
                guard let data = Core.fetch(sized) else { return nil }
                return CoverSize.thumbnail(data, px: px)
            }.value
            release()
            running[key] = nil
            guard let cg else { return nil }
            let img = NSImage(cgImage: cg, size: .zero)
            cache.setObject(img, forKey: key, cost: cg.width * cg.height * 4)
            return img
        }
        running[key] = t
        return await t.value
    }
}
