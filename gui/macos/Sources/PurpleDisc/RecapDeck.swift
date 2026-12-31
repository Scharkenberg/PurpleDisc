import AVFoundation
import SwiftUI

// My Deezer Year and My Deezer Month, drawn from the engine's slides (RecapYearJSON,
// RecapMonthJSON) in seven layouts: text, hero, mosaic, list, figures, chips, calendar. The year is
// a deck that moves on by itself (Pause, Mute; Next and Previous by tap, swipe or the arrow keys)
// with each slide's music as its 30-second preview; the month is one scrolling page of sections.

/// An item a slide or a row opens in the app.
struct LinkedItem: Hashable, Identifiable {
    let kind: String
    let id: String
    var title = ""   // what the card showed, so the page is named at once
    var picture = ""
}

/// The engine's calls the recap views make; the ones that read the network off the main thread.
private enum RecapEngine {
    static func recapYearJSON() async -> String { await Task.detached { Core.recapYearJSON() }.value }
    static func recapMonthJSON(year: Int, month: Int) async -> String { await Task.detached { Core.recapMonthJSON(year: year, month: month) }.value }
    static func recapSound(_ content: String) async -> URL? {
        let s = await Task.detached { Core.recapSound(content) }.value
        return s.isEmpty ? nil : URL(string: s)
    }
    static func recapMuted() -> Bool { Core.recapMuted() }
    static func setRecapMuted(_ on: Bool) { Core.setRecapMuted(on) }
    static func text(_ key: String) -> String { Core.text(key) }
    static func recapYear() -> Int { Core.recapYear }
    static func recapOpened() { Task.detached { Core.recapOpened() } }
    static func recapClosed() { Task.detached { Core.recapClosed() } }
    static func channelJSON(_ page: String) async -> String { await Task.detached { Core.channelJSON(page) }.value }
}

struct RecapShare: Decodable, Hashable { let message: String?; let link: String? }
struct RecapOpen: Decodable, Hashable { let label: String?; let link: String?; let kind: String?; let id: String? }

struct RecapRow: Decodable, Hashable {
    let rank: Int?, picture: String?, round: Bool?, title: String?, subtitle: String?, value: String?
    let items: [String]?, place: Int?, of: Int?, fraction: Double?, kind: String?, id: String?, track: Track?
}

struct RecapSlide: Decodable, Hashable {
    let layout: String, chapter: Bool?, heading: String?, surtitle: String?, title: String?, subtitle: String?, caption: String?
    let lines: [String]?, picture: String?, round: Bool?, pictures: [String]?, rows: [RecapRow]?, chips: [String]?
    let months: [String]?, days: [Int]?, sound: String?, share: RecapShare?, open: RecapOpen?, tracks: [Track]?

    /// The picture the deck washes its background with; none for a text slide.
    var wash: String {
        if layout == "text" { return "" }
        return [picture ?? ""].first { !$0.isEmpty } ?? pictures?.first ?? rows?.first { !($0.picture ?? "").isEmpty }?.picture ?? ""
    }
    var spoken: String { ([surtitle, title, subtitle].compactMap { $0 } + (lines ?? [])).filter { !$0.isEmpty }.joined(separator: ". ") }
}

struct RecapReply: Decodable {
    let year: Int?, month: Int?, slides: [RecapSlide]?, sections: [RecapSlide]?, web: String?, error: String?, kind: String?
}

private func decodeRecap(_ json: String) -> RecapReply? { try? JSONDecoder().decode(RecapReply.self, from: Data(json.utf8)) }

/// One slide or section, laid out by its layout; large for the deck.
struct RecapSlideView: View {
    let slide: RecapSlide
    let large: Bool
    /// A narrow or short window: the type a step down and smaller pictures. Nothing is scaled; a
    /// slide taller than its room scrolls.
    var compact = false
    var onRow: ((RecapRow) -> Void)?

    var body: some View {
        let big: Font = !large ? .title2.bold() : compact ? .title.bold() : .largeTitle.bold()
        VStack(alignment: .leading, spacing: 12) {
            switch slide.layout {
            case "text":
                let lines = slide.lines ?? []
                ForEach(Array(lines.enumerated()), id: \.offset) { i, l in Text(l).font(i == lines.count - 1 ? big : .title3) }
            case "hero":
                picture(slide.picture ?? "", !large ? 160 : compact ? 120 : 220, slide.round ?? false)
                head(big)
            case "mosaic":
                head(big)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 80), spacing: 8)], spacing: 8) {
                    ForEach(slide.pictures ?? [], id: \.self) { picture($0, 80, false) }
                }
            case "list":
                head(big)
                ForEach(Array((slide.rows ?? []).enumerated()), id: \.offset) { _, r in row(r) }
            case "figures":
                if large, let p = slide.picture, !p.isEmpty { picture(p, compact ? 88 : 132, slide.round ?? false) }
                head(big)
                ForEach(Array((slide.rows ?? []).enumerated()), id: \.offset) { _, r in figure(r) }
            case "chips":
                head(big)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 110), spacing: 8)], alignment: .leading, spacing: 8) {
                    ForEach(slide.chips ?? [], id: \.self) { Text($0).font(.inter(.callout)).padding(.horizontal, 12).padding(.vertical, 6).background(.thinMaterial, in: Capsule()) }
                }
            case "calendar":
                head(big)
                RecapCalendar(slide: slide)
            default:
                EmptyView()
            }
            if let c = slide.caption, !c.isEmpty, slide.layout != "text" {
                Text(c).font(.inter(.callout)).padding(.horizontal, 12).padding(.vertical, 6).background(.thinMaterial, in: Capsule())
            }
        }
        .frame(maxWidth: 640, alignment: .leading)
    }

    @ViewBuilder private func head(_ big: Font) -> some View {
        if let s = slide.surtitle, !s.isEmpty { Text(s).font(.inter(.subheadline)).foregroundStyle(.secondary) }
        if let t = slide.title, !t.isEmpty { Text(t).font(big) }
        if let s = slide.subtitle, !s.isEmpty { Text(s).font(.inter(.headline)) }
    }

    private func picture(_ url: String, _ side: CGFloat, _ round: Bool) -> some View {
        AsyncImage(url: URL(string: url)) { $0.resizable().scaledToFill() } placeholder: { Color.secondary.opacity(0.2) }.kept()
            .frame(width: side, height: side)
            .clipShape(round ? AnyShape(Circle()) : AnyShape(RoundedRectangle(cornerRadius: 8)))
            .accessibilityHidden(true)
    }

    @ViewBuilder private func row(_ r: RecapRow) -> some View {
        let title = (r.rank ?? 0) > 0 ? "\(r.rank!). \(r.title ?? "")" : (r.title ?? "")
        let line = HStack(spacing: 12) {
            if let p = r.picture, !p.isEmpty { picture(p, 44, r.round ?? false) }
            VStack(alignment: .leading) {
                Text(title).lineLimit(2)
                if let s = r.subtitle, !s.isEmpty { Text(s).font(.inter(.subheadline)).foregroundStyle(.secondary).lineLimit(1) }
            }
            Spacer()
            if let v = r.value, !v.isEmpty { Text(v).font(.inter(.callout)).padding(.horizontal, 10).padding(.vertical, 4).background(.thinMaterial, in: Capsule()) }
        }
        .accessibilityElement(children: .combine)
        if let onRow, !(r.kind ?? "").isEmpty {
            Button { onRow(r) } label: { line }.buttonStyle(.plain)
        } else {
            line
        }
    }

    private func figure(_ r: RecapRow) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            if let p = r.picture, !p.isEmpty { picture(p, 56, r.round ?? false) }
            Text(r.title ?? "").font(.inter(.caption)).foregroundStyle(.secondary)
            if let v = r.value, !v.isEmpty { Text(v).font(.inter(.title3).bold()) }
            ForEach(r.items ?? [], id: \.self) { Text($0) }
            if let of = r.of, of > 0 { placeRow(r.place ?? 0, of) }
            if let f = r.fraction, f > 0 { ProgressView(value: f) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(.thinMaterial, in: RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .combine)
    }

    /// The days from Monday, or the months, the place marked.
    private func placeRow(_ place: Int, _ of: Int) -> some View {
        let f = DateFormatter()
        let names = of == 7 ? (0..<7).map { f.shortWeekdaySymbols[($0 + 1) % 7] } : Array(f.shortMonthSymbols.prefix(12))
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4) {
                ForEach(Array(names.enumerated()), id: \.offset) { i, n in
                    Text(n).font(.inter(.caption)).padding(.horizontal, 8).padding(.vertical, 3)
                        .foregroundStyle(i + 1 == place ? Color.white : Color.primary)
                        .background(i + 1 == place ? Color.accentColor : Color.secondary.opacity(0.15), in: Capsule())
                }
            }
        }
    }
}

/// One grid of dots per month, weeks as columns; listened days filled, the peak in the accent.
private struct RecapCalendar: View {
    let slide: RecapSlide

    var body: some View {
        let year = RecapEngine.recapYear(), days = slide.days ?? [], months = slide.months ?? []
        let cal = Calendar(identifier: .gregorian)
        var start = 0
        let blocks: [(String, Int, [Int])] = months.prefix(12).enumerated().map { m, name in
            let first = cal.date(from: DateComponents(year: year, month: m + 1, day: 1)) ?? Date()
            let length = cal.range(of: .day, in: .month, for: first)?.count ?? 30
            let lead = (cal.component(.weekday, from: first) + 5) % 7
            let values = (0..<length).map { start + $0 < days.count ? days[start + $0] : 0 }
            start += length
            return (name, lead, values)
        }
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 64), spacing: 12)], alignment: .leading, spacing: 12) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { _, b in
                VStack(alignment: .leading, spacing: 2) {
                    Text(b.0).font(.inter(.caption2))
                    Grid(horizontalSpacing: 2, verticalSpacing: 2) {
                        ForEach(0..<7, id: \.self) { r in
                            GridRow {
                                ForEach(0..<6, id: \.self) { c in
                                    let d = c * 7 + r - b.1
                                    let v = d >= 0 && d < b.2.count ? b.2[d] : -1
                                    Circle().fill(v == 2 ? Color.accentColor : v == 1 ? Color.secondary : v == 0 ? Color.secondary.opacity(0.2) : .clear)
                                        .frame(width: 6, height: 6)
                                }
                            }
                        }
                    }
                }
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([slide.title, slide.caption].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ", "))
    }
}

/// A recap that could not be read: the engine's sentence, Retry where it can help, and deezer.com.
private struct RecapFailed: View {
    let reply: RecapReply?
    let retry: () -> Void
    @Environment(\.openURL) private var openURL

    var body: some View {
        VStack(spacing: 12) {
            Image(systemName: "sparkles").font(.inter(.largeTitle)).foregroundStyle(.tint)
            Text(message).font(.inter(.headline)).multilineTextAlignment(.center)
            if reply?.kind == "network" || reply?.kind == "server" { Button(L("Retry"), action: retry) }
            Button(RecapEngine.text("recapOpenWeb")) { if let u = URL(string: reply?.web ?? "https://www.deezer.com/") { openURL(u) } }
        }
        .padding()
    }

    /// Why: the engine's sentence for the error's kind, else Deezer's own words, else "not available".
    private var message: String {
        if let k = reply?.kind, !k.isEmpty, case let t = RecapEngine.text("error" + k), !t.isEmpty { return t }
        if let e = reply?.error, !e.isEmpty { return e }
        return RecapEngine.text("errornone")
    }
}

/// My Deezer Year: one slide at a time on the wash of its picture.

struct RecapYearDeck: View {
    let onClose: () -> Void
    let onItem: (LinkedItem) -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.openURL) private var openURL
    @Environment(\.layoutDirection) private var direction
    @State private var reply: RecapReply?
    @State private var loaded = false
    @State private var attempt = 0
    @State private var index = 0
    // The slide's clock: the time run before runFrom, and since when it runs (nil while stopped).
    // It changes on a start, a stop and a slide, never per frame: the bars read it in a timeline.
    @State private var done = 0.0
    @State private var runFrom: Date?
    @State private var paused = false
    @State private var held = false
    @State private var muted = RecapEngine.recapMuted()
    @State private var music = RecapMusic()

    private var slides: [RecapSlide] { reply?.slides ?? [] }

    var body: some View {
        ZStack {
            Color(nsColor: .windowBackgroundColor).ignoresSafeArea()
            if !loaded {
                ProgressView()
            } else if slides.isEmpty {
                VStack { HStack { Spacer(); Button(RecapEngine.text("recapClose"), systemImage: "xmark", action: onClose).labelStyle(.iconOnly) }.padding(); Spacer(); RecapFailed(reply: reply) { attempt += 1 }; Spacer() }
            } else {
                deck
            }
        }
        .task(id: attempt) {
            loaded = false
            reply = decodeRecap(await RecapEngine.recapYearJSON())
            loaded = true
            // Under VoiceOver the deck waits for the reader: no slide moves on by itself.
            paused = reduceMotion || NSWorkspace.shared.isVoiceOverEnabled
        }
        .task(id: loaded) {
            guard loaded, !slides.isEmpty else { return }
            done = 0
            runFrom = running ? .now : nil
            RecapEngine.recapOpened()
        }
        // The slide moves on when its time is up; a stop or another slide starts this again.
        .task(id: "\(index)|\(runFrom?.timeIntervalSinceReferenceDate ?? -1)") {
            guard let from = runFrom, !slides.isEmpty, index < slides.count - 1 else { return }
            let left = length(slides[index]) - done - Date.now.timeIntervalSince(from)
            try? await Task.sleep(for: .seconds(max(0, left)))
            if !Task.isCancelled { go(index + 1) }
        }
        .onChanged(of: running) { _, on in
            if on { runFrom = .now } else if let from = runFrom { done += Date.now.timeIntervalSince(from); runFrom = nil }
        }
        .onDisappear { music.stop(); RecapEngine.recapClosed() }
    }

    private var running: Bool { !paused && !held }

    /// The time the shown slide has run by date.
    private func elapsed(at date: Date) -> Double { done + (runFrom.map { date.timeIntervalSince($0) } ?? 0) }

    private func length(_ s: RecapSlide) -> Double { s.layout == "text" ? 3 : 6 }

    private func go(_ to: Int) {
        guard slides.indices.contains(to) else { return }
        index = to
        done = 0 // a manual change restarts the slide's time; a paused deck stays paused
        runFrom = running ? .now : nil
        music.play(slides[to].sound ?? "", muted: muted)
    }

    private var chapters: [Int] { slides.indices.filter { $0 == 0 || slides[$0].chapter == true } }

    private var deck: some View {
        let s = slides[min(index, slides.count - 1)]
        return ZStack {
            if !s.wash.isEmpty {
                AsyncImage(url: URL(string: s.wash)) { $0.resizable().scaledToFill() } placeholder: { Color.clear }.kept()
                    .blur(radius: 60).ignoresSafeArea()
                Color(nsColor: .windowBackgroundColor).opacity(0.72).ignoresSafeArea()
            }
            VStack(spacing: 16) {
                HStack(spacing: 6) {
                    // Only the bars follow the clock, in their own timeline; the deck stays as it is.
                    TimelineView(.animation(paused: runFrom == nil)) { ctx in
                        let t = elapsed(at: ctx.date)
                        HStack(spacing: 6) {
                            ForEach(Array(chapters.enumerated()), id: \.offset) { c, start in
                                let end = c + 1 < chapters.count ? chapters[c + 1] : slides.count
                                let v = index >= end ? 1 : index < start ? 0 : (Double(index - start) + min(1, t / length(s))) / Double(end - start)
                                ProgressView(value: v)
                            }
                        }
                        // One element: which slide of how many.
                        .accessibilityElement(children: .ignore)
                        .accessibilityLabel(Text(verbatim: "\(index + 1) / \(slides.count)"))
                    }
                    Button(RecapEngine.text(paused ? "recapPlay" : "recapPause"), systemImage: paused ? "play.fill" : "pause.fill") { paused.toggle() }
                    Button(RecapEngine.text(muted ? "recapUnmute" : "recapMute"), systemImage: muted ? "speaker.slash.fill" : "speaker.wave.2.fill") {
                        muted.toggle(); RecapEngine.setRecapMuted(muted); music.mute(muted)
                    }
                    Button(RecapEngine.text("recapClose"), systemImage: "xmark", action: onClose)
                }
                .labelStyle(.iconOnly)
                // A tap on the right half goes on, on the left half back; a swipe the same; a held
                // press pauses until it lets go.
                GeometryReader { geo in
                    ScrollView { RecapSlideView(slide: s, large: true, compact: geo.size.width < 420 || geo.size.height < 460).frame(maxWidth: .infinity, alignment: .leading) }
                        .contentShape(Rectangle())
                        .accessibilityElement(children: .contain)
                        .accessibilityLabel(s.spoken)
                        .onTapGesture { location in step(location.x >= geo.size.width / 2 ? 1 : -1) }
                        .onLongPressGesture(minimumDuration: 0.3, perform: {}, onPressingChanged: { held = $0 })
                        .gesture(DragGesture(minimumDistance: 40).onEnded { v in step(v.translation.width < 0 ? 1 : -1) })
                }
                bottom(s)
            }
            .padding()
        }
        .accessibilityAction(named: Text(RecapEngine.text("recapNext"))) { step(1) }
        .accessibilityAction(named: Text(RecapEngine.text("recapPrevious"))) { step(-1) }
        .focusable()
        .onKey(.rightArrow) { step(1) }
        .onKey(.leftArrow) { step(-1) }
        .onKey(.space) { paused.toggle() }
        .onAppear { music.play(s.sound ?? "", muted: muted) }
    }

    /// One step on (by 1) or back, mirrored right to left.
    private func step(_ by: Int) { go(index + (direction == .rightToLeft ? -by : by)) }

    @ViewBuilder private func bottom(_ s: RecapSlide) -> some View {
        if let share = s.share, let message = share.message, !message.isEmpty {
            ShareLink(item: [message, share.link ?? ""].filter { !$0.isEmpty }.joined(separator: " ")) {
                Label(RecapEngine.text("recapShare"), systemImage: "square.and.arrow.up")
            }.buttonStyle(.bordered)
        } else if let open = s.open, let link = open.link, !link.isEmpty {
            Button((open.label ?? "").isEmpty ? RecapEngine.text("recapOpenWeb") : open.label!) {
                if let k = open.kind, !k.isEmpty, let id = open.id { onItem(LinkedItem(kind: k, id: id)) } else if let u = URL(string: link) { openURL(u) }
            }.buttonStyle(.borderedProminent)
        }
    }
}

/// A slide's music: its track's preview, looping, the same track kept across slides, at half
/// volume as Deezer's story plays it.
@MainActor final class RecapMusic {
    private var player: AVQueuePlayer?
    private var looper: AVPlayerLooper?
    private var sound = ""

    func play(_ sound: String, muted: Bool) {
        guard sound != self.sound else { return }
        stop()
        self.sound = sound
        guard !sound.isEmpty else { return }
        Task {
            guard let url = await RecapEngine.recapSound(sound), self.sound == sound else { return }
            let p = AVQueuePlayer()
            looper = AVPlayerLooper(player: p, templateItem: AVPlayerItem(url: url))
            p.volume = 0.5
            p.isMuted = muted
            p.play()
            player = p
        }
    }

    func mute(_ on: Bool) { player?.isMuted = on }

    func stop() {
        sound = ""
        player?.pause()
        player = nil
        looper = nil
    }
}

/// A month of My Deezer Month: its sections on one page; tracks play, artists open.
struct RecapMonthPage: View {
    let item: String
    let onClose: () -> Void
    let onItem: (LinkedItem) -> Void
    @EnvironmentObject private var app: AppState
    @State private var reply: RecapReply?
    @State private var loaded = false
    @State private var attempt = 0

    var body: some View {
        NavigationStack {
            Group {
                if !loaded {
                    ProgressView()
                } else if let sections = reply?.sections, !sections.isEmpty {
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 32) {
                            ForEach(Array(sections.enumerated()), id: \.offset) { _, s in section(s) }
                        }
                        .padding()
                    }
                } else {
                    RecapFailed(reply: reply) { attempt += 1 }
                }
            }
            .navigationTitle(title)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(RecapEngine.text("recapClose"), action: onClose) } }
        }
        .task(id: attempt) {
            loaded = false
            let ym = item.split(separator: "-").compactMap { Int($0) }
            reply = ym.count == 2 ? decodeRecap(await RecapEngine.recapMonthJSON(year: ym[0], month: ym[1])) : nil
            loaded = true
        }
    }

    private var title: String {
        let ym = item.split(separator: "-").compactMap { Int($0) }
        guard ym.count == 2 else { return "" }
        // The month and year in the app's language's order ("November 2026", "2026年11月").
        let f = DateFormatter()
        f.setLocalizedDateFormatFromTemplate("MMMMy")
        return Calendar(identifier: .gregorian).date(from: DateComponents(year: ym[0], month: ym[1], day: 1)).map(f.string(from:)) ?? ""
    }

    private func section(_ s: RecapSlide) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if let h = s.heading, !h.isEmpty { Text(h).font(.inter(.title2).bold()) }
            RecapSlideView(slide: (s.heading ?? "").isEmpty ? RecapSlide(layout: s.layout, chapter: nil, heading: nil, surtitle: s.surtitle, title: nil, subtitle: s.subtitle,
                caption: s.caption, lines: s.lines, picture: s.picture, round: s.round, pictures: s.pictures, rows: s.rows, chips: s.chips, months: s.months,
                days: s.days, sound: nil, share: nil, open: nil, tracks: nil) : s, large: false) { r in
                if r.kind == "artist", let id = r.id { onItem(LinkedItem(kind: "artist", id: id)); return }
                let tracks = (s.rows ?? []).compactMap(\.track)
                if let at = tracks.firstIndex(where: { $0.id == r.id }) { app.play(tracks[at], in: tracks, at: at) }
            }
            if let tracks = s.tracks, !tracks.isEmpty {
                Button(RecapEngine.text("recapPlay"), systemImage: "play.fill") { app.play(tracks[0], in: tracks, at: 0) }.buttonStyle(.borderedProminent)
            }
        }
    }
}


// MARK: - One of Deezer's channels

struct ChannelItemData: Decodable, Hashable { let kind: String?; let id: String?; let title: String?; let subtitle: String?; let picture: String?; let round: Bool?; let color: String?; let link: String? }
struct ChannelSectionData: Decodable, Hashable { let title: String?; let subtitle: String?; let layout: String?; let more: String?; let items: [ChannelItemData]? }
struct ChannelData: Decodable { let title: String?; let sections: [ChannelSectionData]?; let kind: String?; let error: String? }

/// One of Deezer's channels: its title over its sections, each a row of cards (a grid where Deezer
/// lays it out so), Show all where it has more; a card opens its item here, a link the browser.
struct ChannelPage: View {
    let page: String
    let onItem: (LinkedItem) -> Void
    @Environment(\.openURL) private var openURL
    @State private var data: ChannelData?
    @State private var loaded = false
    @State private var attempt = 0
    @State private var more: String?

    var body: some View {
        Group {
            if !loaded {
                ProgressView()
            } else if let sections = data?.sections, !sections.isEmpty {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 28) {
                        ForEach(Array(sections.enumerated()), id: \.offset) { _, s in section(s) }
                    }
                    .padding(.vertical)
                }
            } else {
                RecapFailed(reply: RecapReply(year: nil, month: nil, slides: nil, sections: nil, web: "https://www.deezer.com/" + page, error: data?.error, kind: data?.kind)) { attempt += 1 }
            }
        }
        .navigationTitle(data?.title ?? "")
        .task(id: attempt) {
            loaded = false
            data = try? JSONDecoder().decode(ChannelData.self, from: Data(await RecapEngine.channelJSON(page).utf8))
            loaded = true
        }
        .sheet(item: Binding(get: { more.map { LinkedItem(kind: "channel", id: $0) } }, set: { more = $0?.id })) { item in
            NavigationStack { ChannelPage(page: item.id, onItem: onItem) }
        }
    }

    private func open(_ it: ChannelItemData) {
        let kind = it.kind ?? "", id = it.id ?? ""
        switch kind {
        case "channel": more = id
        // A track or a live station plays (AppState.openLinked), named as on its card.
        case "album", "artist", "playlist", "podcast", "story", "track", "live":
            onItem(LinkedItem(kind: kind, id: id, title: it.title ?? "", picture: it.picture ?? ""))
        default: if let u = URL(string: it.link ?? "") { openURL(u) }
        }
    }

    private func section(_ s: ChannelSectionData) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 2) {
                    if let t = s.title, !t.isEmpty { Text(t).font(.inter(.title2).bold()) }
                    if let t = s.subtitle, !t.isEmpty { Text(t).font(.inter(.subheadline)).foregroundStyle(.secondary) }
                }
                Spacer()
                if let m = s.more, !m.isEmpty { Button(RecapEngine.text("recapShowAll")) { more = m } }
            }
            .padding(.horizontal)
            let items = s.items ?? []
            if s.layout == "grid" {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 12)], alignment: .leading, spacing: 16) {
                    ForEach(Array(items.enumerated()), id: \.offset) { _, it in card(it) }
                }
                .padding(.horizontal)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: 12) {
                        ForEach(Array(items.enumerated()), id: \.offset) { _, it in card(it) }
                    }
                    .padding(.horizontal)
                }
            }
        }
    }

    private func card(_ it: ChannelItemData) -> some View {
        Button { open(it) } label: {
            VStack(alignment: .leading, spacing: 4) {
                AsyncImage(url: URL(string: it.picture ?? "")) { $0.resizable().scaledToFill() } placeholder: { Color.secondary.opacity(0.2) }.kept()
                    .frame(width: 140, height: 140)
                    .clipShape(it.round == true ? AnyShape(Circle()) : AnyShape(RoundedRectangle(cornerRadius: 8)))
                Text(it.title ?? "").font(.inter(.subheadline).weight(.semibold)).lineLimit(2)
                if let s = it.subtitle, !s.isEmpty { Text(s).font(.inter(.caption)).foregroundStyle(.secondary).lineLimit(1) }
            }
            .frame(width: 140, alignment: .leading)
        }
        .buttonStyle(.plain)
        .accessibilityLabel([it.title, it.subtitle].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ", "))
    }
}