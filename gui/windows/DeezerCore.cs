// P/Invoke declarations for libdeezercore.dll: cdecl, UTF-8 strings. Every char* result
// is freed with DZFree (TakeJson); the QR PNG with DZFreeBytes.

using System;
using System.Linq;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text.Json.Serialization.Metadata;

namespace PurpleDisc;

internal static partial class DeezerCore
{
    private const string Dll = "libdeezercore";

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZInit(string arl);
    // Ends the engine's session: client, Connect presence, control API, web remote, scrobbling.
    [LibraryImport(Dll)] internal static partial void DZLogout();
    // Why the last DZInit failed: 0 ok, 1 ARL expired or invalid, 2 no internet, 3 other, 4 no audio output.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZLoginErrorKind();
    // 1 when Deezer refused the signed-in account's login since it signed in.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSessionExpired();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFavoritesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPlaylistsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPlaylistTracksJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZAlbumTracksJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSearchJSON(string q);
    // DZPlayItem's answer when another play took over before this one started (1 started, 0 failed).
    internal const int PlayStarted = 1;
    internal const int PlaySuperseded = 2;
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZPause();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZResume();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZTogglePause();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZStop();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSeek(long ms);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetVolume(double v);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial double DZVolume();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZLastErrorJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZFree(IntPtr s);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZFreeBytes(IntPtr p);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFetch(string url, out int len);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetQuality(int level);   // 0=MP3_128,1=MP3_320,2=FLAC
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZQuality();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFormat();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFormatChip();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZAccountJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZChartsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZGenresJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZGenreChartsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZArtistProfileJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZArtistAlbumsJSON(string id, int index);
    // The finished count, with the state (DZState's numbers) read right after it in the same call.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZPoll(Span<long> into, int n);
    // Blocks until the player state, now-playing or the control state changes, or timeoutMs passes.
    [LibraryImport(Dll)] internal static partial long DZWaitChange(long gen, int timeoutMs);
    [LibraryImport(Dll)] internal static partial void DZWakeChange();
    [LibraryImport(Dll)] internal static partial void DZSetBackground(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZArtistTopJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZTrackInfoJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZLyricsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetReplayGain(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZReplayGain();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAddFavorite(string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRemoveFavorite(string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAddToPlaylist(string playlistID, string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRemoveFromPlaylist(string playlistID, string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRemoveFromPlaylistAll(string playlistID, string idsJSON);
    // A playlist from CSV text: {"playlistId","matched","unmatched":[...]} or {"error"}; blocks per row.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZImportPlaylistCSV(string data, string title);
    // What a playlist could lose: {"duplicates":[track],"unavailable":[track]} or {"error"}.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPlaylistCleanupJSON(string id);
    [LibraryImport(Dll)] internal static partial IntPtr DZHistoryCSV();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZCreatePlaylist(string title, string idsJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZLibraryJSON(string kind);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetFavorite(string kind, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetRecommendationBan(string kind, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSearchHistoryJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAddSearchHistory(string type, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZClearSearchHistory();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSearchQueriesJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAddSearchQuery(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRemoveSearchQuery(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZBestResultJSON(string query);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPinnedJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetPinned(string type, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZExplicitJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetExplicitLevel(string level);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFlowMoodsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPlaylistDetailsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZUpdatePlaylist(string id, string changeJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZReorderPlaylist(string id, string idsJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZDeletePlaylist(string playlistID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFlowJSON(string mood);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZEpisodeBookmarksJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZMarkEpisodePlayed(string id, int played);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetPlaybackSpeed(double speed);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSearchPodcastsJSON(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPodcastEpisodesJSON(string podcastID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZAudioDevicesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetAudioDevice(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZCurrentAudioDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetGapless(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZGapless();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetLyricsOther(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZLyricsOther();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZListSort(string list);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZCanFavorite(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetListSort(string list, string sort);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZText(string key, string locale);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZChoicesJSON(string name);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZTrackProblemsJSON(string locale);
    // The saved session shared by every app: env 1 takes DEEZER_ARL first.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSavedArl(int env);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSaveArl(string arl);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZForgetArl();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetSingleDevice(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSingleDevice();
    // A whole album or playlist ("album", "playlist"): into a playlist in one request, or queued next or last
    // in the engine queue (played when nothing is queued). The count, -1 on failure.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAddCollectionToPlaylist(string kind, string id, string playlistId);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZQueueCollection(string kind, string id, int next);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRadioJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFormatDetailsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSearchStationsJSON(string query, int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRefusal(string kind, string action);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRefusalText(string reason, string locale);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZItemKey(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZItemShareURL(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZPlayItem(string kind, string id, long durationMs);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZAfterSearch();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetAfterSearch(string mode);
    // The last track's mix after the end of a queue (on by default).
    [LibraryImport(Dll)] internal static partial int DZAutoplay();
    [LibraryImport(Dll)] internal static partial void DZSetAutoplay(int on);
    // A pick of row `index` of a search's `n` tracks: play rows from..to (excluded); 1 under the track's mix context.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSearchPick(int index, int n, out int from, out int to);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetCrossfadeMS(int ms);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZCrossfadeMS();
    // The list the next play or preload comes from, for Deezer's listen log (ListenContext).

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetClientInfo(string client, string device);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZDiscoverDevices(int timeoutMS);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZConnectDevice(string addr);
    [LibraryImport(Dll)] internal static partial int DZConnectNeedsPairing();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZPairDevice(string addr, string code);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPairingHostJSON(string locale);
    [LibraryImport(Dll)] internal static partial void DZForgetPairedDevices();
    [LibraryImport(Dll)] internal static partial int DZRequirePairing();
    [LibraryImport(Dll)] internal static partial int DZSetRequirePairing(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZTakeOverJSON(string trackId);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZDisconnectDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZConnectedDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZNowPlayingJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZElsewhereJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZProfilesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZTrackerBlocked(string url, int mainFrame);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZTrackerFiltersJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSwitchProfile(string userId);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetRepeat(int mode);   // 0=off,1=all,2=one
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetShuffle(int on);    // 0/1
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetShuffleHostOwned(int on);   // 1: the flag is recorded, never applied

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZWebRemoteSetEnabled(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZWebRemoteInfoJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZWebRemoteQRPNG(out int outLen);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZControlConfigJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetControlConfig(int enabled, string addr, string token);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZHomeJSON();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZCheckUpdateJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZDownloadUpdate(string url, string sha256, string path);
    // The running DZDownloadUpdate in percent.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZUpdateProgress();

    // Pauses after `minutes` with a fade-out, or at the end of the track; 0 and 0 cancels.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetSleepTimer(int minutes, int endOfTrack);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZCancelSleepTimer();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSleepTimerActive();      // 1/0
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSleepTimerEndOfTrack();   // 1/0
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial long DZSleepTimerRemainingMS();

    // DZSetEQJSON takes a partial update and returns 0 when any key is refused. The engine persists EQ in eq.json.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZEQJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetEQJSON(string js);

    // Downloads are Premium only and block on network and decrypt. An empty destDir is the default folder.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZDownloadDir();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetDownloadDir(string path);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZIsPreview();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAdsDisabled();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetAdsDisabled(int disabled);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZTrackMixJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZArtistMixJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZHistoryRecentJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZStatsJSON(string period);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZStatsArtistsJSON(string period);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetPrivate(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZPrivate();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFilterListIDs(string list, string text, string sort);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFilterTextsJSON(string query, string texts);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSmartDownloads();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetSmartDownloads(int count);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetExclusive(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZExclusive();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRecapAvailable();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRecapYearJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZChannelJSON(string page);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRecapMonthJSON(int year, int month);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRecapSound(string content);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRecapMuted();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetRecapMuted(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetLanguage(string locale);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRecapBanner();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZDismissRecapBanner();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZRecapYear();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZRecapAction(string uri);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZFavoriteLink(string link);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZGiveUp(int failures);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZRecapOpened();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZRecapClosed();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZParseLink(string link);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZScrobbleJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZScrobbleConnect(string token);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZScrobbleDisconnect();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZClearQueue();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial long DZDownloadStart(string kind, string id, string title);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZDownloadJobsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial long DZDownloadJobsVersion();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZDownloadCancel(long id);
    // The stream cache: a new size applies at once (0 stops caching and removes unpinned entries).
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZMediaCacheMB();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetMediaCacheMB(int mb);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZMediaCacheStatsJSON();
    // Cached songs not played for this many days are removed (0: never); applies at once.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZMediaCacheMaxAgeDays();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetMediaCacheMaxAgeDays(int days);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZClearMediaCache(int includePinned);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZSetMediaCacheDir(string dir);
    // The queue calls take NUL-terminated UTF-8 the caller already holds. DZQueueAppend adds at the end, cursor kept.
    [LibraryImport(Dll)] internal static partial int DZQueueAppend(in byte js);

    // "off", "all" or "one": the engine queue's. DZGetShuffle reports the remote device while casting.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZGetRepeat();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZGetShuffle();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFavoriteKeysJSON();

    // The engine refuses to remove its playing row. DZQueueInsertNext inserts after the cursor.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZQueueRemove(int i);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZQueueMove(int from, int to);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZQueueInsertNext(in byte trackJson);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZQueueJSON();
    // The engine plays the queue: DZQueuePlay replaces it and plays a row, DZQueueJump plays a row
    // (both as DZPlayItem reports), DZNext and DZPrevious step it; blocking, off the UI thread.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZQueuePlay(string js, int start);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZQueueJump(int index);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZNext();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZPrevious();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial long DZQueueResumeMS();
    internal static void DZQueueAppend(string js) { var b = System.Text.Encoding.UTF8.GetBytes(js + "\0"); DZQueueAppend(in b[0]); }
    internal static void DZQueueInsertNext(string js) { var b = System.Text.Encoding.UTF8.GetBytes(js + "\0"); DZQueueInsertNext(in b[0]); }
    // Offline music: kind is "track", "album" or "playlist". A pin is recorded at once and fetched in
    // the background (DZOfflineProgressJSON); pins belong to the signed-in account. Offline mode is on
    // after a sign-in that failed for want of a network, or when set: nothing is requested then and
    // only pinned or cached tracks play.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZPinOffline(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZUnpinOffline(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZOfflineProgressJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZOfflineCollectionsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZOfflineTracksJSON(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZOfflineIDsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZSetOfflineMode(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZOfflineMode();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZCoverWash(string url, string surface, string text);

    // A cover's dominant color and how much of it may lie over surface under text ("#rrggbb");
    // an empty color when its picture could not be read. Blocking.
    internal static Wash CoverWash(string url, string surface, string text) => Read(DZCoverWash(url, surface, text), WireJson.Default.Wash);

    // What Deezer's app offers beside the catalog (corelib/discover.go). Blocking.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZWebFrameJSON(string kind, string id, string lang, int dark);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZMonthRecapsJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZNotificationsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial void DZNotificationsSeen(string date);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZNewReleasesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZAlbumVersionsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZArtistAboutJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZAIFilter();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetAIFilter(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZReportTrack(string id, string problem);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZFlowTuningJSON(string flow);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZSetFlowTuning(string flow, string set, int reset);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZGroupsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZCreateGroupJSON(string name);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial int DZGroupChange(string action, string group);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8)] internal static partial IntPtr DZGroupMixJSON(string id);

    internal static WebFrame WebFrameFor(string kind, string id, string lang, bool dark) => Read(DZWebFrameJSON(kind, id, lang, dark ? 1 : 0), WireJson.Default.WebFrame);
    internal static RecapDeck RecapYear() => Read(DZRecapYearJSON(), WireJson.Default.RecapDeck);
    internal static Channel ChannelPage(string page) => Read(DZChannelJSON(page), WireJson.Default.Channel);
    internal static MonthPage RecapMonth(int year, int month) => Read(DZRecapMonthJSON(year, month), WireJson.Default.MonthPage);
    internal static string RecapSound(string content) => TakeJson(DZRecapSound(content));
    internal static (MonthRecap[] Items, string Error) MonthRecaps(int n = 12) => ReadArray(DZMonthRecapsJSON(n), WireJson.Default.MonthRecapArray);
    internal static Inbox Notifications() => Read(DZNotificationsJSON(), WireJson.Default.Inbox);
    internal static LibraryReply NewReleases() => Read(DZNewReleasesJSON(), WireJson.Default.LibraryReply);
    internal static LibraryReply AlbumVersions(string id) => Read(DZAlbumVersionsJSON(id), WireJson.Default.LibraryReply);
    internal static ArtistAbout ArtistAbout(string id) => Read(DZArtistAboutJSON(id), WireJson.Default.ArtistAbout);
    internal static (FlowCluster[] Items, string Error) FlowTuning(string flow) => ReadArray(DZFlowTuningJSON(flow), WireJson.Default.FlowClusterArray);
    internal static bool SetFlowTuning(string flow, Dictionary<string, bool> set, bool reset) =>
        DZSetFlowTuning(flow, System.Text.Json.JsonSerializer.Serialize(set, WireJson.Default.DictionaryStringBoolean), reset ? 1 : 0) == 1;
    internal static (Group[] Items, string Error) Groups() => ReadArray(DZGroupsJSON(), WireJson.Default.GroupArray);
    internal static Group CreateGroup(string name = "") => Read(DZCreateGroupJSON(name), WireJson.Default.Group);
    internal static TracksReply GroupMix(string id) => Read(DZGroupMixJSON(id), WireJson.Default.TracksReply);

    internal static string TakeJson(IntPtr p)
    {
        if (p == IntPtr.Zero) return "";
        string s = Marshal.PtrToStringUTF8(p) ?? "";
        DZFree(p);
        return s;
    }

    // A reply read straight from the engine's UTF-8 buffer, then freed.
    private static T Read<T>(IntPtr p, JsonTypeInfo<T> type) where T : new()
    {
        try { return Dto.Read(Utf8(p), type); }
        finally { DZFree(p); }
    }

    private static (T[] Items, string Error) ReadArray<T>(IntPtr p, JsonTypeInfo<T[]> type)
    {
        try { return Dto.ReadArray(Utf8(p), type); }
        finally { DZFree(p); }
    }

    internal static Elsewhere Elsewhere() => Read(DZElsewhereJSON(), WireJson.Default.Elsewhere);
    // The Family plan's members this sign-in may enter; empty without a Family plan.
    internal static FamilyProfile[] Profiles() => ReadArray(DZProfilesJSON(), WireJson.Default.FamilyProfileArray).Items;
    internal static bool SwitchProfile(string userId) => DZSwitchProfile(userId) == 1;
    internal static string[] TrackerFilters() => ReadArray(DZTrackerFiltersJSON(), WireJson.Default.StringArray).Items;
    internal static TakeOver TakeOver(string trackId) => Read(DZTakeOverJSON(trackId), WireJson.Default.TakeOver);
    internal static Dictionary<string, EpisodeBookmark> EpisodeBookmarks() => Read(DZEpisodeBookmarksJSON(), WireJson.Default.DictionaryStringEpisodeBookmark);

    // The now-playing reply as UTF-8 bytes (the poll reads it when the now-playing version moved).
    internal static byte[] NowPlayingUtf8()
    {
        var p = DZNowPlayingJSON();
        try { return Utf8(p).ToArray(); }
        finally { DZFree(p); }
    }

    private static unsafe ReadOnlySpan<byte> Utf8(IntPtr p) =>
        p == IntPtr.Zero ? default : MemoryMarshal.CreateReadOnlySpanFromNullTerminated((byte*)p);

    internal static Account Account() => Read(DZAccountJSON(), WireJson.Default.Account);
    internal static HomeReply Home() => Read(DZHomeJSON(), WireJson.Default.HomeReply);
    internal static CatalogReply Charts() => Read(DZChartsJSON(), WireJson.Default.CatalogReply);
    internal static CatalogReply GenreCharts(string id) => Read(DZGenreChartsJSON(id), WireJson.Default.CatalogReply);
    internal static GenresReply Genres() => Read(DZGenresJSON(), WireJson.Default.GenresReply);
    internal static CatalogReply Search(string q) => Read(DZSearchJSON(q), WireJson.Default.CatalogReply);
    internal static PlaylistsReply Playlists() => Read(DZPlaylistsJSON(), WireJson.Default.PlaylistsReply);
    internal static TracksReply Favorites() => Read(DZFavoritesJSON(), WireJson.Default.TracksReply);
    internal static TracksReply Flow(string mood = "") => Read(DZFlowJSON(mood), WireJson.Default.TracksReply);
    internal static TracksReply PlaylistTracks(string id) => Read(DZPlaylistTracksJSON(id), WireJson.Default.TracksReply);
    internal static TracksReply AlbumTracks(string id) => Read(DZAlbumTracksJSON(id), WireJson.Default.TracksReply);
    internal static TracksReply TrackMix(string id) => Read(DZTrackMixJSON(id), WireJson.Default.TracksReply);
    internal static TracksReply ArtistMix(string id) => Read(DZArtistMixJSON(id), WireJson.Default.TracksReply);
    internal static ArtistProfile ArtistProfile(string id) => Read(DZArtistProfileJSON(id), WireJson.Default.ArtistProfile);
    // One page of an artist's albums from REST position `index` (ArtistProfile.AlbumsNext, then each page's Next).
    internal static AlbumsPage ArtistAlbums(string id, int index) => Read(DZArtistAlbumsJSON(id, index), WireJson.Default.AlbumsPage);
    internal static TracksReply ArtistTop(string id) => Read(DZArtistTopJSON(id), WireJson.Default.TracksReply);
    internal static TrackInfo TrackInfo(string id) => Read(DZTrackInfoJSON(id), WireJson.Default.TrackInfo);
    internal static Lyrics Lyrics(string id) => Read(DZLyricsJSON(id), WireJson.Default.Lyrics);
    internal static PodcastsReply SearchPodcasts(string q) => Read(DZSearchPodcastsJSON(q), WireJson.Default.PodcastsReply);
    internal static EpisodesReply PodcastEpisodes(string id) => Read(DZPodcastEpisodesJSON(id), WireJson.Default.EpisodesReply);
    internal static CreatedReply CreatePlaylist(string name, IReadOnlyList<string>? ids = null) =>
        Read(DZCreatePlaylist(name, ids == null ? "" : System.Text.Json.JsonSerializer.Serialize(ids, WireJson.Default.IReadOnlyListString)), WireJson.Default.CreatedReply);
    internal static LibraryReply LibraryList(string kind) => Read(DZLibraryJSON(kind), WireJson.Default.LibraryReply);
    internal static (SearchItem[] Items, string Error) SearchHistory(int n) => ReadArray(DZSearchHistoryJSON(n), WireJson.Default.SearchItemArray);
    internal static SearchQuery[] SearchQueries(int n) => ReadArray(DZSearchQueriesJSON(n), WireJson.Default.SearchQueryArray).Items;
    internal static SearchItem BestResult(string q) => Read(DZBestResultJSON(q), WireJson.Default.SearchItem);
    internal static PinnedReply Pinned() => Read(DZPinnedJSON(), WireJson.Default.PinnedReply);
    internal static ExplicitContent Explicit() => Read(DZExplicitJSON(), WireJson.Default.ExplicitContent);
    internal static (FlowMood[] Items, string Error) FlowMoods() => ReadArray(DZFlowMoodsJSON(), WireJson.Default.FlowMoodArray);
    internal static PlaylistDetails PlaylistDetails(string id) => Read(DZPlaylistDetailsJSON(id), WireJson.Default.PlaylistDetails);
    internal static QueueReply Queue() => Read(DZQueueJSON(), WireJson.Default.QueueReply);
    internal static LastErrorReply LastError() => Read(DZLastErrorJSON(), WireJson.Default.LastErrorReply);
    internal static DevicesReply AudioDevices() => Read(DZAudioDevicesJSON(), WireJson.Default.DevicesReply);
    internal static ControlConfig ControlConfig() => Read(DZControlConfigJSON(), WireJson.Default.ControlConfig);
    internal static WebRemoteInfo WebRemoteInfo() => Read(DZWebRemoteInfoJSON(), WireJson.Default.WebRemoteInfo);
    internal static EQState EQ() => Read(DZEQJSON(), WireJson.Default.EQState);
    internal static Stats Stats(string period) => Read(DZStatsJSON(period), WireJson.Default.Stats);
    internal static ArtistStat[] StatsArtists(string period) => ReadArray(DZStatsArtistsJSON(period), WireJson.Default.ArtistStatArray).Items;
    // The indexes of texts that match query as every list filter matches, plain matches first
    // (DZFilterTextsJSON).
    internal static int[] FilterTexts(string query, IReadOnlyList<string> texts) =>
        ReadArray(DZFilterTextsJSON(query, System.Text.Json.JsonSerializer.Serialize(texts, WireJson.Default.IReadOnlyListString)), WireJson.Default.Int32Array).Items;

    // The ids of a list's rows as the engine last fetched it, filtered and sorted, in the order to
    // show (DZFilterListIDs): the page shows its own rows in that order (Ui.InOrder).
    internal static string[] FilterIds(string list, string text, string sort) =>
        ReadArray(DZFilterListIDs(list, text, sort), WireJson.Default.StringArray).Items;
    internal static Scrobbling Scrobble() => Read(DZScrobbleJSON(), WireJson.Default.Scrobbling);
    // "" when done, else the reason.
    internal static string ScrobbleConnect(string token) => Read(DZScrobbleConnect(token), WireJson.Default.Reply).Error;
    internal static string ScrobbleDisconnect() => Read(DZScrobbleDisconnect(), WireJson.Default.Reply).Error;
    internal static UpdateInfo CheckUpdate() => Read(DZCheckUpdateJSON(), WireJson.Default.UpdateInfo).ForApp(Config.AppVersion());
    // "" when the installer is at path and matches its SHA-256, else the reason.
    internal static string DownloadUpdate(string url, string sha256, string path) =>
        Read(DZDownloadUpdate(url, sha256, path), WireJson.Default.Reply).Error;
    internal static DownloadJobInfo[] DownloadJobs() => ReadArray(DZDownloadJobsJSON(), WireJson.Default.DownloadJobInfoArray).Items;
    // "" when the pin was taken, else the reason.
    internal static string PinOffline(string kind, string id, bool on) =>
        Read(on ? DZPinOffline(kind, id) : DZUnpinOffline(kind, id), WireJson.Default.Reply).Error;
    internal static OfflineProgress OfflineProgress() => Read(DZOfflineProgressJSON(), WireJson.Default.OfflineProgress);
    internal static OfflineCollectionsReply OfflineCollections() => Read(DZOfflineCollectionsJSON(), WireJson.Default.OfflineCollectionsReply);
    internal static TracksReply OfflineTracks(string kind, string id) => Read(DZOfflineTracksJSON(kind, id), WireJson.Default.TracksReply);
    internal static OfflineIdsReply OfflineIds() => Read(DZOfflineIDsJSON(), WireJson.Default.OfflineIdsReply);

    // The engine's favorites set ("track:<id>", "album:<id>", ..., "own:<id>"); null while it is not read.
    internal static string[]? FavoriteKeys()
    {
        var p = DZFavoriteKeysJSON();
        try { return System.Text.Json.JsonSerializer.Deserialize(Utf8(p), WireJson.Default.StringArray); }
        finally { DZFree(p); }
    }
    internal static ConnectDevice[] DiscoverDevices(int timeoutMs) => ReadArray(DZDiscoverDevices(timeoutMs), WireJson.Default.ConnectDeviceArray).Items;

    internal static List<Track> HistoryRecent(int n)
    {
        var list = new List<Track>();
        foreach (var e in ReadArray(DZHistoryRecentJSON(n), WireJson.Default.HistoryEntryArray).Items)
            if (e.TrackId.Length > 0) list.Add(e.ToTrack());
        return list;
    }

    internal static string Format() => TakeJson(DZFormat());
    internal static string FormatChip() => TakeJson(DZFormatChip());
    internal static string AfterSearch() => TakeJson(DZAfterSearch());
    internal static string HistoryCsv() => TakeJson(DZHistoryCSV());

    // A playlist made from CSV text: its id, the rows matched and the rows found nowhere; Error ""
    // when it was made.
    internal static (string Id, int Matched, string[] Unmatched, string Error) ImportPlaylistCsv(string data, string title)
    {
        using var doc = System.Text.Json.JsonDocument.Parse(TakeJson(DZImportPlaylistCSV(data, title)) is { Length: > 0 } s ? s : "{}");
        var r = doc.RootElement;
        string Str(string name) => r.TryGetProperty(name, out var v) && v.ValueKind == System.Text.Json.JsonValueKind.String ? v.GetString() ?? "" : "";
        string[] unmatched = r.TryGetProperty("unmatched", out var u) && u.ValueKind == System.Text.Json.JsonValueKind.Array
            ? u.EnumerateArray().Select(e => e.GetString() ?? "").ToArray() : [];
        int matched = r.TryGetProperty("matched", out var m) && m.ValueKind == System.Text.Json.JsonValueKind.Number ? m.GetInt32() : 0;
        return (Str("playlistId"), matched, unmatched, Str("error"));
    }

    // What a playlist could lose: the ids of later copies of a listed track and of tracks Deezer
    // no longer streams; Error "" when read.
    internal static (string[] Duplicates, string[] Unavailable, string Error) PlaylistCleanup(string id)
    {
        using var doc = System.Text.Json.JsonDocument.Parse(TakeJson(DZPlaylistCleanupJSON(id)) is { Length: > 0 } s ? s : "{}");
        var r = doc.RootElement;
        string[] Ids(string name) => r.TryGetProperty(name, out var a) && a.ValueKind == System.Text.Json.JsonValueKind.Array
            ? a.EnumerateArray().Select(t => t.TryGetProperty("id", out var i) ? i.GetString() ?? "" : "").Where(i => i.Length > 0).ToArray() : [];
        string error = r.TryGetProperty("error", out var e) ? e.GetString() ?? "" : "";
        return (Ids("duplicates"), Ids("unavailable"), error);
    }

    internal static bool RemoveFromPlaylistAll(string id, IReadOnlyList<string> ids) =>
        DZRemoveFromPlaylistAll(id, System.Text.Json.JsonSerializer.Serialize(ids, WireJson.Default.IReadOnlyListString)) != 0;

    // Why an item of kind ("live" a station, "track", "episode") refuses action (the engine's rule for
    // every app), "" when it allows it.
    internal static string Refusal(string kind, string action) => TakeJson(DZRefusal(kind, action));
    // The engine's one sentence for reason in the app's language.
    // Report a problem's choices: Deezer's codes with the labels in the app's language.
    internal static (string Code, string Label)[] TrackProblems()
    {
        using var doc = System.Text.Json.JsonDocument.Parse(TakeJson(DZTrackProblemsJSON(Loc.Culture.Name)) is { Length: > 0 } s ? s : "[]");
        return doc.RootElement.ValueKind == System.Text.Json.JsonValueKind.Array
            ? doc.RootElement.EnumerateArray().Select(e => (e.GetProperty("code").GetString() ?? "", e.GetProperty("label").GetString() ?? "")).ToArray()
            : [];
    }

    // The values a setting offers (engine.Choices: "sleep", "speed", "smart", "crossfade"). Read by
    // static fields (Timing), so a process without the engine (the harness) gets none rather than a
    // type that cannot initialize.
    internal static double[] Choices(string name)
    {
        string json;
        try { json = TakeJson(DZChoicesJSON(name)); }
        catch (DllNotFoundException) { return []; }
        using var doc = System.Text.Json.JsonDocument.Parse(json is { Length: > 0 } s ? s : "[]");
        return doc.RootElement.ValueKind == System.Text.Json.JsonValueKind.Array ? doc.RootElement.EnumerateArray().Select(e => e.GetDouble()).ToArray() : [];
    }

    internal static string RefusalText(string reason) => reason.Length == 0 ? "" : TakeJson(DZRefusalText(reason, Loc.Culture.Name));
    // The engine's sentence for key (engine.Text) in the app's language.
#if HARNESS
    // The layout harness runs without the engine: a stand-in of a sentence's length.
    internal static string Text(string key) => key + " a sentence of the engine, about as long as the real ones are.";
#else
    internal static string Text(string key) => TakeJson(DZText(key, Loc.Culture.Name));
#endif
    // A new code for another device: what the dialog says, and its Forget button's label ("" none).
    internal static (string Text, string Forget) PairingHost()
    {
        using var doc = System.Text.Json.JsonDocument.Parse(TakeJson(DZPairingHostJSON(Loc.Culture.Name)));
        return (doc.RootElement.GetProperty("text").GetString() ?? "", doc.RootElement.GetProperty("forget").GetString() ?? "");
    }
    // A list's sort as it was left, on every host ("" its own order).
    internal static string ListSort(string list) => TakeJson(DZListSort(list));
    // An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
    internal static string ItemKey(string kind, string id) => TakeJson(DZItemKey(kind, id));
    // An item's deezer.com link by its kind (a station's is its livestream page).
    internal static string ItemShareUrl(string kind, string id) => TakeJson(DZItemShareURL(kind, id));
    // What a navigation from a web page's frame (WebFrameFor) asks: "close", "open <link>",
    // "like <link>" or "".
    internal static string RecapAction(string uri) => TakeJson(DZRecapAction(uri));
    internal static string ParseLink(string link) => TakeJson(DZParseLink(link));
    internal static RadioReply Radio() => Read(DZRadioJSON(), WireJson.Default.RadioReply);
    internal static FormatDetails FormatDetails() => Read(DZFormatDetailsJSON(), WireJson.Default.FormatDetails);
    internal static (Station[] Items, string Error) SearchStations(string query, int n) => ReadArray(DZSearchStationsJSON(query, n), WireJson.Default.StationArray);
    internal static string ConnectedDevice() => TakeJson(DZConnectedDevice());
    internal static string CurrentAudioDevice() => TakeJson(DZCurrentAudioDevice());
    internal static string DownloadDir() => TakeJson(DZDownloadDir());
    internal static bool SetDownloadDir(string p) => DZSetDownloadDir(p) == 1;
    internal static bool IsPreview() => DZIsPreview() == 1;
    internal static bool AdsDisabled() => DZAdsDisabled() == 1;
    internal static bool SetAdsDisabled(bool off) => DZSetAdsDisabled(off ? 1 : 0) == 1;
    internal static int MediaCacheMB() => DZMediaCacheMB();
    internal static bool SetMediaCacheMB(int mb) => DZSetMediaCacheMB(mb) == 1;
    internal static MediaCacheStats MediaCacheStats() => Read(DZMediaCacheStatsJSON(), WireJson.Default.MediaCacheStats);
    // "" when the folder was taken, else the reason.
    internal static string SetMediaCacheDir(string dir) => Read(DZSetMediaCacheDir(dir), WireJson.Default.Reply).Error;
    internal static bool GetShuffle() => DZGetShuffle() != 0;

    internal static RepeatMode GetRepeat() => TakeJson(DZGetRepeat()) switch
    {
        "one" => RepeatMode.One,
        "all" => RepeatMode.All,
        _ => RepeatMode.Off,
    };

    // A picture through the engine, which keeps what it fetched (the shared pictures cache, served
    // in offline mode too); empty on failure.
    internal static byte[] Fetch(string url) => TakeBytes(DZFetch(url, out int len), len);

    // The same picture as a stream to decode, written from the engine's buffer with no copy in
    // between; null when the engine has none.
    internal static Windows.Storage.Streams.InMemoryRandomAccessStream? FetchStream(string url) => TakeStream(DZFetch(url, out int len), len);


    internal static Windows.Storage.Streams.InMemoryRandomAccessStream? WebRemoteQRStream() => TakeStream(DZWebRemoteQRPNG(out int len), len);

    // An engine byte buffer (DZFreeBytes) copied out and freed.
    private static byte[] TakeBytes(IntPtr p, int len)
    {
        if (p == IntPtr.Zero) return [];
        byte[] data = len > 0 ? new byte[len] : [];
        if (len > 0) Marshal.Copy(p, data, 0, len);
        DZFreeBytes(p);
        return data;
    }

    // An engine byte buffer written into a stream at its start, and freed.
    private static unsafe Windows.Storage.Streams.InMemoryRandomAccessStream? TakeStream(IntPtr p, int len)
    {
        if (p == IntPtr.Zero) return null;
        try
        {
            if (len <= 0) return null;
            var s = new Windows.Storage.Streams.InMemoryRandomAccessStream();
            // The adapter is flushed, not disposed: disposing it would close s.
            var into = System.IO.WindowsRuntimeStreamExtensions.AsStreamForWrite(s, 0);
            using (var from = new System.IO.UnmanagedMemoryStream((byte*)p, len))
                from.CopyTo(into);
            into.Flush();
            s.Seek(0);
            return s;
        }
        finally { DZFreeBytes(p); }
    }
}
