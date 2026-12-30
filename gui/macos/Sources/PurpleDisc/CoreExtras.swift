import Foundation
import CDeezerCore

// The engine's calls for the account's library, search history, pins, downloads, offline music,
// the account's other players and its settings (corelib), beside Bridge.swift's.
extension Core {
    /// The Family plan's members this sign-in may enter; empty without a Family plan.
    static func profiles() -> [FamilyProfile] {
        decode([FamilyProfile].self, takeJSON(DZProfilesJSON())) ?? []
    }
    /// Signs in again as the member `userId` and keeps the choice; false when that failed (the
    /// session before it is back).
    static func switchProfile(_ userId: String) -> Bool { withC(userId) { DZSwitchProfile($0) } == 1 }

    // MARK: lists and pins

    /// Favorite albums, artists or podcasts (kind "album", "artist", "podcast"), newest first; nil when unread.
    static func library(_ kind: String) -> LibraryReply? {
        guard let r = decode(LibraryReply.self, takeJSON(withC(kind) { DZLibraryJSON($0) })), r.error?.isEmpty != false else { return nil }
        return r
    }
    /// The places of the texts that match query, as every list's filter matches them.
    static func filterTexts(_ query: String, _ texts: [String]) -> [Int] {
        let js = String(decoding: try! JSONSerialization.data(withJSONObject: texts), as: UTF8.self) // strings
        return decode([Int].self, takeJSON(withC2(query, js) { DZFilterTextsJSON($0, $1) })) ?? []
    }
    /// What the account pinned to Home, in its order; nil when the reply failed.
    static func pinned() -> [SearchItem]? {
        struct Reply: Decodable { let items: [SearchItem]? }
        return decode(Reply.self, takeJSON(DZPinnedJSON()))?.items
    }
    /// 1 done, 2 Home holds no more, 0 failed.
    static func setPinned(_ type: String, _ id: String, _ on: Bool) -> Int {
        Int(withC2(type, id) { DZSetPinned($0, $1, on ? 1 : 0) })
    }
    static func setRecommendationBan(_ kind: String, _ id: String, _ on: Bool) -> Bool {
        withC2(kind, id) { DZSetRecommendationBan($0, $1, on ? 1 : 0) } == 1
    }

    // MARK: search history

    static func searchHistory(_ n: Int) -> [SearchItem] {
        decode([SearchItem].self, takeJSON(DZSearchHistoryJSON(Int32(n)))) ?? []
    }
    static func addSearchHistory(_ type: String, _ id: String) { Task.detached { _ = withC2(type, id) { DZAddSearchHistory($0, $1) } } }
    static func clearSearchHistory() -> Bool { DZClearSearchHistory() == 1 }
    static func searchQueries(_ n: Int) -> [String] {
        struct Q: Decodable { let q: String }
        return (decode([Q].self, takeJSON(DZSearchQueriesJSON(Int32(n)))) ?? []).map(\.q)
    }
    static func addSearchQuery(_ q: String) {
        guard !q.trimmingCharacters(in: .whitespaces).isEmpty else { return }
        Task.detached { _ = withC(q) { DZAddSearchQuery($0) } }
    }
    static func removeSearchQuery(_ q: String) -> Bool { withC(q) { DZRemoveSearchQuery($0) } == 1 }

    // MARK: own playlists, track details, episodes

    static func playlistDetails(_ id: String) -> PlaylistInfo? {
        decode(PlaylistInfo.self, takeJSON(withC(id) { DZPlaylistDetailsJSON($0) }))
    }
    static func updatePlaylist(_ id: String, _ info: PlaylistInfo) -> Bool {
        let js = String(decoding: try! JSONEncoder().encode(info), as: UTF8.self) // plain values
        return withC2(id, js) { DZUpdatePlaylist($0, $1) } == 1
    }
    static func reorderPlaylist(_ id: String, _ ids: [String]) -> Bool {
        let js = String(decoding: try! JSONSerialization.data(withJSONObject: ids), as: UTF8.self) // strings
        return withC2(id, js) { DZReorderPlaylist($0, $1) } == 1
    }
    static func trackInfo(_ id: String) -> TrackInfo? {
        decode(TrackInfo.self, takeJSON(withC(id) { DZTrackInfoJSON($0) })).flatMap { $0.id.isEmpty ? nil : $0 }
    }
    /// Where each episode was left (seconds) and whether it was heard, by episode id.
    static func bookmarks() -> [String: Bookmark] {
        guard let data = takeJSON(DZEpisodeBookmarksJSON()),
              let o = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return [:] }
        var out: [String: Bookmark] = [:]
        for (k, v) in o {
            guard let b = v as? [String: Any] else { continue } // "error" is a string
            out[k] = Bookmark(offsetSec: (b["offset"] as? NSNumber)?.int64Value ?? 0, heard: b["heard"] as? Bool ?? false)
        }
        return out
    }
    static func markEpisodePlayed(_ id: String, _ played: Bool) -> Bool { withC(id) { DZMarkEpisodePlayed($0, played ? 1 : 0) } == 1 }

    // MARK: downloads

    static func downloadStart(_ kind: String, _ id: String, title: String) -> Int64 {
        withC2(kind, id) { k, i in withC(title) { Int64(DZDownloadStart(k, i, $0)) } }
    }
    static func downloadJobs() -> [DownloadJob] { decode([DownloadJob].self, takeJSON(DZDownloadJobsJSON())) ?? [] }
    static func downloadCancel(_ id: Int64) -> Bool { DZDownloadCancel(id) == 1 }

    // MARK: offline music

    static func offlineCollections() -> [OfflineCollection]? {
        struct Reply: Decodable { let collections: [OfflineCollection]?; let error: String? }
        guard let r = decode(Reply.self, takeJSON(DZOfflineCollectionsJSON())), r.error?.isEmpty != false else { return nil }
        return r.collections ?? []
    }
    static func offlineTracks(_ kind: String, _ id: String) -> [Track]? {
        decode(TracksResponse.self, takeJSON(withC2(kind, id) { DZOfflineTracksJSON($0, $1) }))?.tracks
    }
    static func offlineProgress() -> [OfflineJob] {
        struct Reply: Decodable { let jobs: [OfflineJob]? }
        return decode(Reply.self, takeJSON(DZOfflineProgressJSON()))?.jobs ?? []
    }
    static var offlineMode: Bool {
        get { DZOfflineMode() == 1 }
        set { DZSetOfflineMode(newValue ? 1 : 0) }
    }

    // MARK: the account's other players

    static func elsewhere() -> Elsewhere? {
        decode(Elsewhere.self, takeJSON(DZElsewhereJSON())).flatMap { $0.untilMs > 0 ? $0 : nil }
    }
    static func takeOver(_ trackID: String) -> TakeOver? {
        decode(TakeOver.self, takeJSON(withC(trackID) { DZTakeOverJSON($0) }))
    }

    // MARK: account settings, cache

    static func explicit() -> ExplicitSetting? { decode(ExplicitSetting.self, takeJSON(DZExplicitJSON())) }
    static func setExplicitLevel(_ level: String) -> Bool { withC(level) { DZSetExplicitLevel($0) } == 1 }
    static var singleDevice: Bool {
        get { DZSingleDevice() == 1 }
        set { DZSetSingleDevice(newValue ? 1 : 0) }
    }
    static func mediaCacheMaxAgeDays() -> Int { Int(DZMediaCacheMaxAgeDays()) }
    @discardableResult
    static func setMediaCacheMaxAgeDays(_ days: Int) -> Bool { DZSetMediaCacheMaxAgeDays(Int32(days)) == 1 }
    /// Clears the stream cache, keeping the offline copies.
    static func clearMediaCache() -> Bool { DZClearMediaCache(0) == 1 }
    /// The cache's folder (the one chosen; "" the default).
    static var mediaCacheDir: String {
        struct Stats: Decodable { let dir: String? }
        return decode(Stats.self, takeJSON(DZMediaCacheStatsJSON()))?.dir ?? ""
    }
    /// Moves the cache to dir ("" the default): "" when done, else the reason.
    static func setMediaCacheDir(_ dir: String) -> String {
        struct Reply: Decodable { let error: String? }
        return decode(Reply.self, takeJSON(withC(dir) { DZSetMediaCacheDir($0) }))?.error ?? ""
    }
    /// A month's banner closed for the account (kept across runs); dismissMonthBanner closes it.
    static func monthBannerClosed(_ m: MonthRecap) -> Bool { DZMonthBannerClosed(Int32(m.year), Int32(m.month)) == 1 }
    static func dismissMonthBanner(_ m: MonthRecap) { DZDismissMonthBanner(Int32(m.year), Int32(m.month)) }
}
