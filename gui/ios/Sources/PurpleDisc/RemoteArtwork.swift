import ImageIO
import SwiftUI
import UIKit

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

/// Process-wide cache for cover art fetched through `Engine.fetch` (the Go engine performs the
/// request, through its pictures cache and its offline rule). Bounded by the decoded bytes (each
/// cover at the size it shows), evicted under memory pressure, purged on a memory warning.
actor ImageCache {
    static let shared = ImageCache()

    private let cache: NSCache<NSString, UIImage> = {
        let cache = NSCache<NSString, UIImage>()
        cache.totalCostLimit = 48 << 20
        return cache
    }()

    init() {
        NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil, queue: nil
        ) { _ in
            Task { await ImageCache.shared.removeAll() }
        }
    }

    func image(for key: String) -> UIImage? { cache.object(forKey: key as NSString) }
    func set(_ image: UIImage, for key: String) {
        let px = image.size.width * image.scale * image.size.height * image.scale
        cache.setObject(image, forKey: key as NSString, cost: Int(px) * 4)
    }
    private func removeAll() { cache.removeAllObjects() }

    // At most six covers fetched at once; a second request for one cover joins the first. The
    // newest request waiting is served first (the rows on screen now, not those scrolled past),
    // and a cover no row waits for any more is dropped.
    private var running: [String: Task<UIImage?, Never>] = [:]
    private var waiters: [String: Int] = [:]
    private var slots = 6
    private var waiting: [CheckedContinuation<Void, Never>] = []

    private func acquire() async {
        if slots > 0 { slots -= 1; return }
        await withCheckedContinuation { waiting.append($0) }
    }

    private func release() {
        if waiting.isEmpty { slots += 1 } else { waiting.removeLast().resume() }
    }

    private func load(_ key: String, _ make: @escaping @Sendable () async -> UIImage?) async -> UIImage? {
        if let hit = image(for: key) { return hit }
        let t: Task<UIImage?, Never>
        if let r = running[key] {
            t = r
        } else {
            t = Task<UIImage?, Never> {
                await acquire()
                // No row waits for it any more: nothing fetched.
                let img = Task.isCancelled ? nil : (await make())
                release()
                if let img { set(img, for: key) }
                if !Task.isCancelled { running[key] = nil } // a canceled one was cleared (leave), maybe replaced since
                return img
            }
            running[key] = t
        }
        waiters[key, default: 0] += 1
        let img = await withTaskCancellationHandler { await t.value } onCancel: {
            Task { await self.leave(key) }
        }
        if !Task.isCancelled { leaveDone(key) }
        return img
    }

    /// A requester gave up: the last one cancels the fetch.
    private func leave(_ key: String) {
        guard let n = waiters[key] else { return }
        if n <= 1 {
            waiters[key] = nil
            running[key]?.cancel()
            running[key] = nil
        } else {
            waiters[key] = n - 1
        }
    }

    private func leaveDone(_ key: String) {
        guard let n = waiters[key] else { return }
        waiters[key] = n <= 1 ? nil : n - 1
    }

    /// url's cover at about px across: the CDN's size for it, fetched by the engine and decoded at
    /// that size off the main thread; kept.
    static func cover(_ url: String, px: CGFloat) async -> UIImage? {
        guard !url.isEmpty, px > 0 else { return nil }
        let sized = CoverSize.sized(url, px: px)
        return await shared.load("\(sized)@\(Int(px))") {
            guard let data = await Engine.fetch(sized) else { return nil }
            let cg = await Task.detached(priority: .utility) { CoverSize.thumbnail(data, px: px) }.value
            return cg.map { UIImage(cgImage: $0) }
        }
    }
}

/// Square artwork view backed by `PdmobileFetch`, with a placeholder while
/// loading/missing. Drop-in replacement for `AsyncImage` since the engine
/// (not URLSession) must perform the request. The cover is asked for at the size it shows.
struct RemoteArtwork: View {
    let url: String
    var cornerRadius: CGFloat = 6

    @State private var image: UIImage?
    @State private var displayedURL: String?
    @State private var side: CGFloat = 0
    @Environment(\.displayScale) private var scale

    var body: some View {
        ZStack {
            if let image {
                Image(uiImage: image)
                    .resizable()
                    .aspectRatio(contentMode: .fill)
            } else {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(LinearGradient(colors: [Color.gray.opacity(0.35), Color.gray.opacity(0.2)], startPoint: .topLeading, endPoint: .bottomTrailing))
                    .overlay {
                        Image(systemName: "music.note")
                            .foregroundStyle(.white.opacity(0.6))
                    }
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
        .accessibilityHidden(true)
        .onGeometryChange(for: CGFloat.self) { max($0.size.width, $0.size.height) } action: { side = $0 }
        .task(id: "\(url)\u{1}\(CoverSize.side(forPixels: side * scale))") { await load() }
    }

    private func load() async {
        // A RemoteArtwork often survives while its URL changes (the mini
        // player is the common case). Clear the previous cover immediately so
        // it is never displayed for the newly selected track.
        if displayedURL != url {
            displayedURL = url
            image = nil
        }
        guard !url.isEmpty, side > 0 else { return }
        let want = url
        guard let img = await ImageCache.cover(want, px: side * scale) else { return }
        guard !Task.isCancelled, displayedURL == want else { return }
        image = img
    }
}
