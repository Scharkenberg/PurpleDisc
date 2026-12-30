import AppIntents
import SwiftUI
import UIKit
import WidgetKit

// The home-screen and lock-screen player. One entry, drawn when the app reloads it after the
// track, play/pause, the heart, shuffle or repeat changed (timeline policy .never). It shows nothing that moves:
// a progress bar, a clock or an animation would need entries again and again.

/// The text's size, as the Android widget's settings offer it.
enum WidgetTextSize: String, AppEnum {
    case small, standard, large, largest

    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Text size"
    static let caseDisplayRepresentations: [WidgetTextSize: DisplayRepresentation] = [
        .small: "Small", .standard: "Default", .large: "Large", .largest: "Largest",
    ]

    /// The title's and the artist's sizes (pt): the one-row and square sizes, or the larger ones
    /// of the widgets with two rows (as on Android).
    func sizes(twoRow: Bool) -> (title: CGFloat, artist: CGFloat) {
        let i = WidgetTextSize.allCases.firstIndex(of: self) ?? 1
        return twoRow ? ([15, 17, 19, 22][i], [12, 14, 16, 18][i]) : ([13, 15, 17, 19][i], [11, 13, 14, 16][i])
    }
}

/// A placed widget's settings (Edit Widget): the text's size and what it shows, the same choices
/// as the Android widget's settings page, with its defaults: the cover, the artist, the cover's
/// color, the heart, Previous and Next; shuffle, repeat, Don't recommend and the song's radio
/// until chosen. Whatever is left out, the rest takes its room; Play/Pause and the title stay.
struct WidgetSettingsIntent: WidgetConfigurationIntent {
    static let title: LocalizedStringResource = "Widget"
    static let description = IntentDescription("What is playing, with its controls")

    @Parameter(title: "Text size", default: .standard) var textSize: WidgetTextSize
    @Parameter(title: "Cover", default: true) var cover: Bool
    @Parameter(title: "Artist", default: true) var artist: Bool
    @Parameter(title: "Cover color", default: true) var wash: Bool
    @Parameter(title: "Like", default: true) var heart: Bool
    @Parameter(title: "Previous and next", default: true) var steps: Bool
    @Parameter(title: "Shuffle", default: false) var shuffle: Bool
    @Parameter(title: "Repeat", default: false) var repeatMode: Bool
    @Parameter(title: "Don't recommend", default: false) var ban: Bool
    @Parameter(title: "Song radio", default: false) var radio: Bool
}

struct PlayerEntry: TimelineEntry {
    let date: Date
    let shown: WidgetShown
    let cover: UIImage?
    let settings: WidgetSettingsIntent
}

struct PlayerProvider: AppIntentTimelineProvider {
    func placeholder(in context: Context) -> PlayerEntry {
        PlayerEntry(date: .now, shown: WidgetShown(signedIn: true, title: "Purple Disc", artist: " "), cover: nil, settings: WidgetSettingsIntent())
    }

    func snapshot(for configuration: WidgetSettingsIntent, in context: Context) async -> PlayerEntry {
        entry(configuration)
    }

    func timeline(for configuration: WidgetSettingsIntent, in context: Context) async -> Timeline<PlayerEntry> {
        Timeline(entries: [entry(configuration)], policy: .never)
    }

    // From the app group's file alone: the app's process is not needed to draw.
    private func entry(_ settings: WidgetSettingsIntent) -> PlayerEntry {
        let shown = WidgetStore.read() ?? WidgetShown(signedIn: false)
        let cover = shown.hasTrack ? WidgetStore.coverURL.flatMap { UIImage(contentsOfFile: $0.path) } : nil
        return PlayerEntry(date: .now, shown: shown, cover: cover, settings: settings)
    }
}

private enum Look {
    static func rgb(_ v: UInt32) -> Color {
        Color(.sRGB, red: Double((v >> 16) & 0xFF) / 255, green: Double((v >> 8) & 0xFF) / 255, blue: Double(v & 0xFF) / 255)
    }
    static let surfaceDark = rgb(WidgetPalette.surfaceDark), surfaceLight = rgb(WidgetPalette.surfaceLight)
    static let textDark = rgb(WidgetPalette.textDark), textLight = rgb(WidgetPalette.textLight)
    static let text2Dark = rgb(WidgetPalette.text2Dark), text2Light = rgb(WidgetPalette.text2Light)
    static let purple = rgb(WidgetPalette.purple)

    static func color(_ argb: UInt32) -> Color {
        Color(.sRGB, red: Double((argb >> 16) & 0xFF) / 255, green: Double((argb >> 8) & 0xFF) / 255,
              blue: Double(argb & 0xFF) / 255, opacity: Double(argb >> 24) / 255)
    }
}
struct PlayerWidgetView: View {
    let entry: PlayerEntry
    @Environment(\.widgetFamily) private var family
    @Environment(\.colorScheme) private var scheme

    private var dark: Bool { scheme == .dark }
    private var shown: WidgetShown { entry.shown }
    private var options: WidgetSettingsIntent { entry.settings }
    private var text: Color { dark ? Look.textDark : Look.textLight }
    private var text2: Color { dark ? Look.text2Dark : Look.text2Light }
    private var twoRow: Bool { family == .systemMedium || family == .systemLarge }
    private var sizes: (title: CGFloat, artist: CGFloat) { options.textSize.sizes(twoRow: twoRow) }

    private var title: String {
        if !shown.signedIn { return String(localized: "Sign in") }
        return shown.title.isEmpty ? "Flow" : shown.title
    }

    var body: some View {
        content
            .containerBackground(for: .widget) { background }
            .widgetURL(URL(string: shown.hasTrack ? "purpledisc://now-playing" : "purpledisc://open"))
    }

    @ViewBuilder private var content: some View {
        switch family {
        case .accessoryRectangular: small
        case .systemMedium: wide.padding(12)
        case .systemLarge: large.padding(14)
        default: square.padding(12)
        }
    }

    // The surface, washed with the cover's color from the cover's side; the square is all cover.
    @ViewBuilder private var background: some View {
        if family == .systemSmall && options.cover {
            ZStack(alignment: .bottom) {
                coverImage
                LinearGradient(colors: [.clear, .black.opacity(0.7)], startPoint: .top, endPoint: .bottom)
                    .frame(height: 80)
            }
        } else if family == .accessoryRectangular {
            Color.clear
        } else {
            let wash = Look.color(dark ? shown.washDark : shown.washLight)
            ZStack {
                dark ? Look.surfaceDark : Look.surfaceLight
                if options.wash && family != .systemSmall {
                    LinearGradient(colors: [wash, wash.opacity(0)], startPoint: .leading, endPoint: .trailing)
                }
            }
        }
    }

    @ViewBuilder private var coverImage: some View {
        if let cover = entry.cover {
            Image(uiImage: cover).resizable().aspectRatio(contentMode: .fill)
        } else {
            ZStack {
                Look.purple
                Image("WidgetMark").resizable().aspectRatio(contentMode: .fit).padding(18)
            }
        }
    }

    // The cover as a square as tall as it is given, with the system's corners.
    private var coverSquare: some View {
        coverImage
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    private func titleAndArtist(color: Color, secondary: Color) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).font(.custom("Inter PD", size: sizes.title).weight(.semibold)).foregroundStyle(color).lineLimit(1)
            if options.artist && !shown.artist.isEmpty {
                Text(shown.artist).font(.custom("Inter PD", size: sizes.artist)).foregroundStyle(secondary).lineLimit(1)
            }
        }
    }

    // Lock screen: the title and Play/Pause, in the system's lock-screen tint.
    private var small: some View {
        HStack(spacing: 8) {
            Text(title).font(.custom("Inter PD", size: 15).weight(.semibold)).lineLimit(1)
            Spacer(minLength: 0)
            playButton(size: 28, filled: false)
        }
    }

    // systemSmall: the cover edge to edge with the title and artist on its scrim, Play/Pause at
    // the lower trailing corner; without the cover, on the card's own surface.
    private var square: some View {
        VStack(spacing: 0) {
            Spacer(minLength: 0)
            HStack(alignment: .bottom, spacing: 6) {
                titleAndArtist(color: options.cover ? .white : text, secondary: options.cover ? .white.opacity(0.9) : text2)
                Spacer(minLength: 0)
                playButton(size: 40, filled: true)
            }
        }
    }

    // systemMedium, as Android's two-row widget: the cover, title, artist and heart on top;
    // shuffle, Previous, Play/Pause, Next and repeat below.
    private var wide: some View {
        VStack(spacing: 4) {
            HStack(spacing: 12) {
                if options.cover { coverSquare }
                titleAndArtist(color: text, secondary: text2)
                Spacer(minLength: 0)
                if options.heart { heartButton }
            }
            .frame(maxHeight: .infinity)
            controls
        }
    }

    // systemLarge: the cover as tall as the space above the controls, with the title, artist, the
    // heart, Don't recommend and the song's radio beside it; the controls below.
    private var large: some View {
        VStack(spacing: 8) {
            HStack(alignment: .center, spacing: 14) {
                if options.cover { coverSquare }
                VStack(alignment: .leading, spacing: 8) {
                    titleAndArtist(color: text, secondary: text2)
                    HStack(spacing: 0) {
                        if options.heart { heartButton }
                        if options.ban && shown.hasTrack && shown.canBan {
                            glyph("hand.thumbsdown", label: Text("Don't recommend"), intent: WidgetBanIntent())
                        }
                        if options.radio && shown.hasTrack && shown.canRadio {
                            glyph("dot.radiowaves.left.and.right", label: Text("Song radio"), intent: WidgetRadioIntent())
                        }
                    }
                    .environment(\.layoutDirection, .leftToRight)
                }
                Spacer(minLength: 0)
            }
            .frame(maxHeight: .infinity)
            controls
        }
    }

    // Shuffle, Previous, Play/Pause, Next and repeat in even cells; each only where shown, and
    // the rest only with a track. Their order stays right to left too.
    private var controls: some View {
        HStack(spacing: 0) {
            if options.shuffle && shown.hasTrack {
                cell { glyph("shuffle", label: Text("Shuffle"), intent: WidgetShuffleIntent(), on: shown.shuffle) }
            }
            if options.steps && shown.hasTrack {
                cell { glyph("backward.fill", label: Text("Previous"), intent: WidgetPreviousIntent()) }
            }
            cell { playButton(size: 52, filled: true) }
            if options.steps && shown.hasTrack {
                cell { glyph("forward.fill", label: Text("Next track"), intent: WidgetNextIntent()) }
            }
            if options.repeatMode && shown.hasTrack {
                cell {
                    glyph(shown.repeatMode == 2 ? "repeat.1" : "repeat", label: Text("Repeat"), intent: WidgetRepeatIntent(), on: shown.repeatMode != 0)
                }
            }
        }
        .environment(\.layoutDirection, .leftToRight)
    }

    private func cell<V: View>(@ViewBuilder _ v: () -> V) -> some View {
        v().frame(maxWidth: .infinity)
    }

    @ViewBuilder private var heartButton: some View {
        if let liked = shown.liked, shown.hasTrack {
            glyph(liked ? "heart.fill" : "heart", label: liked ? Text("Unlike") : Text("Like"), intent: WidgetLikeIntent())
        }
    }

    // A glyph in a 44 pt target, purple while its mode is on.
    private func glyph<I: AppIntent>(_ name: String, label: Text, intent: I, on: Bool = false) -> some View {
        Button(intent: intent) {
            Image(systemName: name).font(.system(size: 20)).frame(width: 44, height: 44)
        }
        .buttonStyle(.plain)
        .foregroundStyle(on ? Look.purple : text)
        .accessibilityLabel(label)
    }

    // Play/Pause: the purple circle with a white glyph; signed out it opens the app instead.
    @ViewBuilder private func playButton(size: CGFloat, filled: Bool) -> some View {
        let glyph = Image(systemName: shown.playing ? "pause.fill" : "play.fill").font(.system(size: size * 0.4, weight: .semibold))
        let label = Group {
            if filled {
                glyph.foregroundStyle(.white).frame(width: size, height: size).background(Circle().fill(Look.purple))
            } else {
                glyph.frame(width: size, height: size)
            }
        }
        .frame(minWidth: 44, minHeight: 44)
        if shown.signedIn {
            Button(intent: WidgetPlayPauseIntent()) { label }
                .buttonStyle(.plain)
                .accessibilityLabel(shown.playing ? Text("Pause") : Text("Play"))
        } else {
            Link(destination: URL(string: "purpledisc://open")!) { label }
        }
    }
}

struct PurpleDiscPlayerWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: WidgetStore.kind, intent: WidgetSettingsIntent.self, provider: PlayerProvider()) { entry in
            PlayerWidgetView(entry: entry)
        }
        .configurationDisplayName("Purple Disc")
        .description("What is playing, with its controls")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge, .accessoryRectangular])
        .contentMarginsDisabled()
    }
}

@main
struct PurpleDiscWidgets: WidgetBundle {
    var body: some Widget {
        PurpleDiscPlayerWidget()
    }
}