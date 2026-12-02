// P/Invoke declarations for libdeezercore.dll: cdecl, UTF-8 strings. Every char* result
// is freed with DZFree (TakeJson); the QR PNG with DZFreeBytes.

using System;
using System.Collections.Generic;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Text.Json.Serialization.Metadata;

namespace PurpleDisc;

internal static partial class DeezerCore
{
    private const string Dll = "libdeezercore";

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZInit(string arl);
    // Why the last DZInit failed: 0 ok, 1 ARL expired or invalid, 2 no internet, 3 other, 4 no audio output.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZLoginErrorKind();
    // 1 when Deezer refused the signed-in account's login since it signed in.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSessionExpired();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFavoritesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPlaylistsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPlaylistTracksJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZAlbumTracksJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSearchJSON(string q);
    // DZPlayItem's answer when another play took over before this one started (1 started, 0 failed).
    internal const int PlaySuperseded = 2;
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZPause();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZResume();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZTogglePause();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZStop();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSeek(long ms);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZState();          // 0 stop 1 load 2 play 3 pause 4 err
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZPositionMS();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZDurationMS();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetVolume(double v);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial double DZVolume();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZFinishedCount();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZLastErrorJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZFree(IntPtr s);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZFreeBytes(IntPtr p);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFetch(string url, out int len);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetQuality(int level);   // 0=MP3_128,1=MP3_320,2=FLAC
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZQuality();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFormat();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFormatChip();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZAccountJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZChartsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZGenresJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZGenreChartsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZArtistProfileJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZArtistAlbumsJSON(string id, int index);
    // The finished count, with the state (DZState's numbers) read right after it in the same call.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZFinishedState(out int state);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZArtistTopJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZTrackInfoJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZLyricsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetReplayGain(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZReplayGain();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAddFavorite(string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZRemoveFavorite(string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAddToPlaylist(string playlistID, string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZRemoveFromPlaylist(string playlistID, string trackID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZCreatePlaylist(string title, string idsJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZLibraryJSON(string kind);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetFavorite(string kind, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetRecommendationBan(string kind, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSearchHistoryJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAddSearchHistory(string type, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZClearSearchHistory();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSearchQueriesJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAddSearchQuery(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZRemoveSearchQuery(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZBestResultJSON(string query);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPinnedJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetPinned(string type, string id, int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZExplicitJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetExplicitLevel(string level);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFlowMoodsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPlaylistDetailsJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZUpdatePlaylist(string id, string changeJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZReorderPlaylist(string id, string idsJSON);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZDeletePlaylist(string playlistID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFlowJSON(string mood);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZEpisodeBookmarksJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZMarkEpisodePlayed(string id, int played);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetPlaybackSpeed(double speed);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSearchPodcastsJSON(string q);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPodcastEpisodesJSON(string podcastID);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZAudioDevicesJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetAudioDevice(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZCurrentAudioDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetGapless(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZGapless();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetSingleDevice(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSingleDevice();
    // A whole album or playlist ("album", "playlist"): into a playlist in one request, or queued next or last
    // in the engine queue (played when nothing is queued). The count, -1 on failure.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAddCollectionToPlaylist(string kind, string id, string playlistId);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZQueueCollection(string kind, string id, int next);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZRadioJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFormatDetailsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSearchStationsJSON(string query, int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZRefusal(string kind, string action);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZRefusalText(string reason, string locale);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZItemKey(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZItemShareURL(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZPlayItem(string kind, string id, long durationMs);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZAfterSearch();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetAfterSearch(string mode);
    // A pick of row `index` of a search's `n` tracks: play rows from..to (excluded); 1 under the track's mix context.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSearchPick(int index, int n, out int from, out int to);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetCrossfadeMS(int ms);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZCrossfadeMS();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZPreload(string trackID, long durationMS);
    // The list the next play or preload comes from, for Deezer's listen log (ListenContext).
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetListenContext(string pageType, string id);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetClientInfo(string client, string device);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDiscoverDevices(int timeoutMS);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZConnectDevice(string addr);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZTakeOverJSON(string trackId);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZDisconnectDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZConnectedDevice();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZNowPlayingJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZNowPlayingVersion();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZElsewhereJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZElsewhereVersion();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetRepeat(int mode);   // 0=off,1=all,2=one
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetShuffle(int on);    // 0/1
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetShuffleHostOwned(int on);   // 1: the flag is recorded, never applied

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZWebRemoteSetEnabled(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZWebRemoteInfoJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZWebRemoteQRPNG(out int outLen);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZControlConfigJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetControlConfig(int enabled, string addr, string token);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZHomeJSON();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZCheckUpdateJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadUpdate(string url, string sha256, string path);
    // The running DZDownloadUpdate in percent.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZUpdateProgress();

    // Pauses after `minutes` with a fade-out, or at the end of the track; 0 and 0 cancels.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetSleepTimer(int minutes, int endOfTrack);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZCancelSleepTimer();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSleepTimerActive();      // 1/0
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSleepTimerEndOfTrack();   // 1/0
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZSleepTimerRemainingMS();

    // DZSetEQJSON takes a partial update and returns 0 when any key is refused. The engine persists EQ in eq.json.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZEQJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetEQJSON(string js);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZClearPreload();

    // Downloads are Premium only and block on network and decrypt. An empty destDir is the default folder.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadTrack(string trackID, string destDir);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadDir();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetDownloadDir(string path);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZIsPreview();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZAdsDisabled();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetAdsDisabled(int disabled);

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZTrackMixJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZArtistMixJSON(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZHistoryRecentJSON(int n);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZHistoryStatsJSON(int sinceDays);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadAlbum(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadPlaylist(string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZDownloadStart(string kind, string id, string title);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZDownloadJobsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZDownloadJobsVersion();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZDownloadCancel(long id);
    // The stream cache: a new size applies at once (0 stops caching and removes unpinned entries).
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZMediaCacheMB();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetMediaCacheMB(int mb);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZMediaCacheStatsJSON();
    // Cached songs not played for this many days are removed (0: never); applies at once.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZMediaCacheMaxAgeDays();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZSetMediaCacheMaxAgeDays(int days);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZClearMediaCache(int includePinned);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZSetMediaCacheDir(string dir);
    // DZQueueSet resets the cursor to 0. Once the cursor matches the playing track the engine owns
    // auto-advance and DZFinishedCount does not count those finishes.
    // The queue calls take NUL-terminated UTF-8 the caller already holds. DZQueueAppend adds at the end, cursor kept.
    [LibraryImport(Dll), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZQueueSet(in byte js);
    [LibraryImport(Dll), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZQueueAppend(in byte js);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZQueueSetIndex(int i);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZQueueIndex();
    // Bumps on every DZQueueSet and on any other change of the list, not on cursor moves.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZQueueVersion();

    // "off", "all" or "one": the engine queue's. DZGetShuffle reports the remote device while casting.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZGetRepeat();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZGetShuffle();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZFavoriteKeysJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial long DZFavoritesVersion();

    // The engine refuses to remove its playing row. DZQueueInsertNext inserts after the cursor.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZQueueRemove(int i);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZQueueMove(int from, int to);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZQueueInsertNext(in byte trackJson);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZQueueJSON();
    // Offline music: kind is "track", "album" or "playlist". A pin is recorded at once and fetched in
    // the background (DZOfflineProgressJSON); pins belong to the signed-in account. Offline mode is on
    // after a sign-in that failed for want of a network, or when set: nothing is requested then and
    // only pinned or cached tracks play.
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZPinOffline(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZUnpinOffline(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZOfflineProgressJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZOfflineCollectionsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZOfflineTracksJSON(string kind, string id);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZOfflineIDsJSON();
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial void DZSetOfflineMode(int on);
    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial int DZOfflineMode();

    [LibraryImport(Dll, StringMarshalling = StringMarshalling.Utf8), UnmanagedCallConv(CallConvs = [typeof(CallConvCdecl)])] internal static partial IntPtr DZCoverWash(string url, string surface, string text);

    // A cover's dominant color and how much of it may lie over surface under text ("#rrggbb");
    // an empty color when its picture could not be read. Blocking.
    internal static Wash CoverWash(string url, string surface, string text) => Read(DZCoverWash(url, surface, text), WireJson.Default.Wash);

    private static string TakeJson(IntPtr p)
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
    internal static HistoryStats HistoryStats(int sinceDays) => Read(DZHistoryStatsJSON(sinceDays), WireJson.Default.HistoryStats);
    internal static UpdateInfo CheckUpdate() => Read(DZCheckUpdateJSON(), WireJson.Default.UpdateInfo).ForApp(Config.AppVersion());
    // "" when the installer is at path and matches its SHA-256, else the reason.
    internal static string DownloadUpdate(string url, string sha256, string path) =>
        Read(DZDownloadUpdate(url, sha256, path), WireJson.Default.Reply).Error;
    internal static SavedReply Download(string id, string dir) => Read(DZDownloadTrack(id, dir), WireJson.Default.SavedReply);
    internal static BatchReply DownloadAlbum(string id) => Read(DZDownloadAlbum(id), WireJson.Default.BatchReply);
    internal static BatchReply DownloadPlaylist(string id) => Read(DZDownloadPlaylist(id), WireJson.Default.BatchReply);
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

    // Why an item of kind ("live" a station, "track", "episode") refuses action (the engine's rule for
    // every app), "" when it allows it.
    internal static string Refusal(string kind, string action) => TakeJson(DZRefusal(kind, action));
    // The engine's one sentence for reason in the app's language.
    internal static string RefusalText(string reason) => reason.Length == 0 ? "" : TakeJson(DZRefusalText(reason, Loc.Culture.Name));
    // An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
    internal static string ItemKey(string kind, string id) => TakeJson(DZItemKey(kind, id));
    // An item's deezer.com link by its kind (a station's is its livestream page).
    internal static string ItemShareUrl(string kind, string id) => TakeJson(DZItemShareURL(kind, id));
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
    internal static byte[] Fetch(string url)
    {
        IntPtr p = DZFetch(url, out int len);
        if (p == IntPtr.Zero) return [];
        byte[] data = len > 0 ? new byte[len] : [];
        if (len > 0) Marshal.Copy(p, data, 0, len);
        DZFreeBytes(p);
        return data;
    }

    internal static byte[] WebRemoteQRPng()
    {
        IntPtr p = DZWebRemoteQRPNG(out int len);
        if (p == IntPtr.Zero) return [];
        byte[] data = len > 0 ? new byte[len] : [];
        if (len > 0) Marshal.Copy(p, data, 0, len);
        DZFreeBytes(p);
        return data;
    }
}
