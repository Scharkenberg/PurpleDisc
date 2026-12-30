// Purple Disc — native KDE / Qt6 Widgets front-end.
//
// The whole engine (login, browse, Blowfish decrypt, MP3 decode, ALSA playback)
// is the Go core compiled to a C static archive (lib/libdeezercore.a) and linked
// in-process. This file is UI only: a QMainWindow with a QListWidget sidebar, a
// QStackedWidget of content pages (track table / playlist grid / search), and a
// bottom transport bar. Every blocking DZ* call is marshalled onto a worker via
// QtConcurrent::run and the result is pushed back to the GUI thread with
// QMetaObject::invokeMethod.
#pragma once

#include <QIcon>
#include <QImage>
#include <QPointer>
#include <QMainWindow>
#include <QVector>
#include <QThreadPool>
#include <QHash>
#include <QSet>
#include <QString>
#include <QStringList>
#include <atomic>
#include <functional>
#include <memory>

QT_BEGIN_NAMESPACE
class QListWidget;
class QListWidgetItem;
class QJsonObject;
class QJsonArray;
class QStackedWidget;
class QTableWidget;
class QLabel;
class QSlider;
class QToolButton;
class QMenu;
class QLineEdit;
class QComboBox;
class QAction;
class QTimer;
class QImage;
class QByteArray;
class QCloseEvent;
class QSystemTrayIcon;
class QFrame;
class QVBoxLayout;
class QPushButton;
class QDockWidget;
class QJsonDocument;
class QProgressBar;
QT_END_NAMESPACE

class MprisController;

// Wire models — mirror the JSON emitted by corelib (jTrack/jAlbum/jPlaylist).
struct Track {
    QString id, name, artistLine, albumName, artworkUrl;
    QString artistId;            // jTrack.artists[0].id — drives the artist view
    QString albumId;             // jTrack.albumId — Go to album
    qint64  durationMs = 0;
    bool    isExplicit = false;  // jTrack.explicit — shows the "E" badge
    qint64  addedAt    = 0;      // jTrack.addedAt (unix s): when a liked or playlist track was added
    bool    isEpisode  = false;  // history rows only: replay via the episode path
    // A radio station (kind "live"): what it may do is the engine's answer (allows). A playing
    // station's name is what it plays now, `station` its name.
    bool    isLive       = false;
    bool    unavailable  = false;
    bool    reconnecting = false;
    QString station;
    // The kind the engine's rules and calls take: "live" a station, "episode", "track".
    const char *kind() const { return isLive ? "live" : isEpisode ? "episode" : "track"; }
};
struct Album {
    QString id, name, artistLine, artworkUrl;
};
struct Playlist {
    QString id, name, owner, artworkUrl;
    int     trackCount = 0;
};
// jArtistInfo: {id,name,artworkUrl,nbFans}.
struct ArtistInfo {
    QString id, name, artworkUrl;
    int     nbFans = 0;
};
// jPodcast: {id,name,description,artworkUrl,episodeCount}.
struct Podcast {
    QString id, name, description, artworkUrl;
    int     episodeCount = 0;
};
// jEpisode: {id,title,description,artworkUrl,durationMs,releaseDate}.
struct Episode {
    QString id, title, description, artworkUrl, releaseDate;
    qint64  durationMs = 0;
};
// One timed line of synced lyrics ({timeMs,text}).
struct LyricsLine {
    qint64  timeMs = 0;
    QString text;
    QString latin;   // the line in Latin letters when it is in another script
};
// DZLyricsJSON result: {plain, synced:[{timeMs,text}], isSynced}.
struct LyricsData {
    bool                isSynced = false;
    QString             plain;
    QVector<LyricsLine> lines;   // populated only when isSynced
    QString             kind;    // the error's kind (engine.ErrorKind), empty when they came
    QString             source;  // "lrclib" for the engine's second source
    QStringList         plainLatin; // each line of plain in Latin letters ("" for one in them already)
};
// One Purple Disc Connect device from DZDiscoverDevices ({name,addr,client,version}).
// addr is the control-API host:port; client maps to a friendly device type.
struct ConnectDevice {
    QString name, addr, client, version;
};

// The app's icon: every size of the set, then the theme's, then a drawn disc.
QIcon appIcon();

class MainWindow : public QMainWindow {
    Q_OBJECT
public:
    explicit MainWindow(QWidget *parent = nullptr);
    ~MainWindow() override;

protected:
    void closeEvent(QCloseEvent *event) override;
    // Minimized or hidden (the tray) the engine renders the audio ahead and runs on one thread.
    void changeEvent(QEvent *event) override;
    void showEvent(QShowEvent *event) override;
    void hideEvent(QHideEvent *event) override;

private:
    // ---- UI construction ----
    void          buildMenu();
    void          buildSidebar();
    QWidget      *buildHomePage();
    QWidget      *buildTracksPage();
    QWidget      *buildPlaylistsPage();
    QWidget      *buildSearchPage();
    QWidget      *buildLyricsPage();
    QWidget      *buildArtistPage();
    QWidget      *buildChartsPage();
    QWidget      *buildPodcastsPage();
    QWidget      *buildPodcastEpisodesPage();
    QWidget      *buildHistoryPage();          // recently played + listening stats
    QWidget      *buildTransport();
    QTableWidget *makeTrackTable();
    // Right-click track menu: "Go to artist" / "Show lyrics" / "Add to Liked
    // Songs" / "Add to playlist…" (and "Remove from this playlist" when the
    // shared table is showing a playlist); src points at the QVector backing
    // that table's rows.
    void          installTrackMenu(QTableWidget *table, QVector<Track> *src);

    // ---- favorites / playlists mutations ----
    void seedFavorites();                                 // liked-ids mirror at login
    void refreshProfiles();                               // the Family plan's members, after each sign-in
    void switchProfile(const QString &userId);            // sign in again as another member
    QMenu *m_whoMenu = nullptr;                           // File › Who's listening? (a Family plan only)
    QByteArray m_profiles;                                // DZProfilesJSON, read at sign-in
    void toggleLikeCurrent();                              // heart on the transport
    void toggleStationFavorite(const QString &id);        // a station's heart
    QString refusalText(const char *kind, const char *action);
    bool allows(const char *kind, const char *action);
    QString itemKey(const char *kind, const QString &id);     // the engine's favorites key
    bool itemLiked(const Track &t);                           // a track's like, a station's favorite
    void loadVisibleArt(QTableWidget *table);                 // covers of the rows in view, each once
    void likeTrack(const QString &trackId, bool like);    // one-shot like/unlike
    void setLikeButton(bool liked);                       // paint the heart
    void refreshLikeButton();                             // from m_likedIds + current
    QString heartTrack();                                 // what the transport heart likes
    void fillFormatMenu(QMenu *menu);                     // the format chip's details
    void addTrackToPlaylist(const Track &t, const QString &kind = QString()); // picker -> DZAddToPlaylist; kind "album"/"playlist": t.id is that list, added whole
    void showAddToPlaylistPicker(const Track &t, const QVector<Playlist> &ps, const QString &kind = QString());
    // The menu of an album, playlist, artist or podcast item (kind as DZItemShareURL names it).
    // By value: the menu's event loop may replace the list a reference would point into.
    void itemMenu(QString kind, QString id, QString name, QString artistId, const QPoint &global,
                  bool withOpen = false);
    // The one track menu: where it opens adds its own rows (a queue row's moves, a playlist's
    // "Remove from this playlist"); the rest is the order every app uses.
    enum class TrackMenuAt { Bar, Table, Queue };
    void trackMenu(Track t, TrackMenuAt at, const QPoint &global, int row = -1, bool inOwnPlaylist = false);
    void copyLink(const QString &kind, const QString &id);   // DZItemShareURL on the clipboard
    void queueCollection(const QString &kind, const QString &id, bool next); // DZQueueCollection
    void removeFromCurrentPlaylist(const Track &t, int row);
    void download(const QString &id);                     // DZDownloadTrack (premium-only)
    // Save a track for offline playback (premium-only): DZPinOffline on a
    // worker, toast the result and record the id so the "downloaded"
    // indicator (see displayTitle) lights up. refreshOfflineIndicators repaints
    // the markers across the visible track tables, the queue panel and the
    // now-playing badge.
    void downloadForOffline(const Track &t);
    void refreshOfflineIndicators();
    // Repaints the heart column of every populated track table from m_likedIds.
    void refreshLikeIndicators();
    void setHeartCell(QTableWidget *table, int row, const Track &t, int likes = -1); // likes: the kind's like allowed (1/0), -1 asks
    void popHeart(); // the transport heart grows and settles on a like
    // Downloads (premium-only): a track, a whole album or a playlist to the download folder, each
    // an engine job (startDownload).
    void downloadAlbum(const QString &id, const QString &name);
    void downloadPlaylist(const QString &id, const QString &name);
    void downloadCurrentList();                           // tracks-page header button
    void updateListDownloadButton();                      // show/label that button
    void createPlaylist();                                // DZCreatePlaylist
    void renamePlaylist(const Playlist &p);               // DZRenamePlaylist
    void deletePlaylist(const Playlist &p);               // DZDeletePlaylist (confirm)
    void cleanUpPlaylist(const Playlist &p);              // DZPlaylistCleanupJSON, then DZRemoveFromPlaylistAll (confirm)
    void importPlaylist();                                // DZImportPlaylistCSV from a chosen file
    void exportHistory();                                 // DZHistoryCSV to a chosen file

    // ---- lyrics view (stack page) ----
    void openLyrics();                                   // current track (transport)
    void openLyricsFor(const QString &trackId, const QString &title);
    void loadLyrics(const QString &trackId, const QString &title);
    void renderLyrics(const QString &trackId, const QString &title,
                      const LyricsData &d);
    void updateLyricsHighlight(qint64 posMs);

    // ---- artist view (stack page) ----
    void openArtistForCurrent();                         // current track's artist
    void openArtist(const QString &artistId);
    void renderArtist(const QByteArray &json, int gen);

    // Remember the browse page to return to from a lyrics/artist detour.
    void rememberReturnPage();

    // ---- flow / browse (all heavy work on a worker thread) ----
    void startLogin();
    void promptLogin();                       // webview / manual-ARL login dialog
    void signOut();                           // asks, ends the session, deletes arl.txt, then promptLogin
    void finishLogin(const QByteArray &acct); // post-login bring-up (shared path)
    void onSidebarChanged(int row);
    void selectSidebar(int pageId);
    void loadHome();
    void loadFavorites();
    void loadFlow();
    // Start radio ("mix"): DZTrackMixJSON / DZArtistMixJSON both return Flow's
    // {tracks:[...]} shape, so playMix reuses the Flow load+auto-play path.
    void startTrackRadio(const QString &trackId);
    void startArtistRadio(const QString &artistId);
    void playMix(const QVector<Track> &tracks);
    void loadHistory();   // recently played (history page), with its filter and sort
    void loadStats();     // the Stats page over the period chosen
    QWidget *buildStatsPage();
    void filterTracksPage();  // the tracks page through its filter and sort
    void applyKeptSort();     // a list just loaded, in the sort it was left with
    void resetListFilter();    // a list just opened: no filter, shown where the engine keeps the list
    void filterHistoryPage();  // the history page through its filter and sort
    void setPrivate(bool on);  // the private session: the engine's flag, the menu, the mark
    void syncPrivate();        // the menu and the mark from the engine's flag
    void syncSpeed();          // the episode speed button from the engine
    void showNoMatch(QLineEdit *field, bool none); // a filter that kept nothing
    void loadCharts();
    void loadPlaylists();
    void openPlaylist(const Playlist &p);
    void openAlbum(const Album &a);
    void runSearch();

    // ---- podcasts ----
    void runPodcastSearch();
    void openPodcast(const Podcast &p);
    // Play a podcast episode via the plain-stream path. showName supplies the
    // now-playing "artist" line; empty falls back to m_currentPodcastName (the
    // open podcast's title). History replay passes the show name from the entry.
    void playEpisode(const Episode &e, const QString &showName = QString());

    // ---- track table filling + async cover art ----
    // Row title as shown in every track table / the queue panel: the explicit "E"
    // badge (badgedTitle) plus a leading "downloaded" glyph when the track is
    // available offline (id in m_offlineIds).
    QString displayTitle(const Track &t) const;
    void fillTrackTable(QTableWidget *table, const QVector<Track> &tracks, int gen);
    void fetchImage(const QString &url, int gen, std::function<void(const QImage &)> apply);
    void fetchImage(const QString &url, int gen, QSize fit, std::function<void(const QImage &)> apply);
    // A picture at fit's size: from the cache of pictures shown, or fetched once however many
    // ask for it at a time. wanted says whether a requester still shows it (read on the
    // worker too, so it reads atomics only).
    void fetchImageIf(const QString &url, QSize fit, std::function<bool()> wanted, std::function<void(const QImage &)> apply);

    // ---- engine queue sync (so remote controllers see + walk this queue) ----
    // syncQueueToEngine pushes the whole GUI queue (DZQueueSet) and aligns the
    // cursor (DZQueueSetIndex) on every (re)build; syncQueueIndex realigns just
    // the cursor on an index-only change. Once the cursor is aligned the ENGINE
    // owns natural-finish auto-advance (see tick()'s DZQueueIndex follow).
    void syncQueueToEngine();
    void syncQueueIndex();

    // ---- Up-Next queue editor (right-side dock) ----
    // buildQueueDock builds the dock (list + Clear / move / remove controls);
    // refreshQueuePanel re-renders it from the engine queue (DZQueueJSON, with the
    // GUI's m_queue as the fallback + authority). The edit ops mutate BOTH the GUI
    // model (m_queue/m_queueIndex — the playback source of truth) and the engine
    // mirror (DZQueueRemove / DZQueueMove / DZQueueInsertNext), then realign the
    // cursor to the actually-playing track so a reorder/removal never desyncs
    // playback. queueJumpTo double-click-plays a row; queueAppend / queueClear go
    // through the whole-queue push (DZQueueSet via syncQueueToEngine).
    void buildQueueDock();
    void refreshQueuePanel();
    void queueJumpTo(int row);
    void queueRemoveAt(int row);
    void queueMove(int from, int to);
    void queueInsertNext(const Track &t);   // "Play next"
    void queueAppend(const Track &t);       // "Add to queue"
    void queueClear();
    void openRecap();   // My Deezer Year's story, in the purpledisc-login helper
    void checkRecap();  // after sign-in: the banner and the Stats entry, while there is a story
    void openLinked(const QString &link); // a link the story opens: in the app or the browser
    // One of Deezer's web pages ("recap", "month" <year>-<month>, "quiz" a playlist or "",
    // "aiplaylist") in the purpledisc-login helper, titled title.
    void openWeb(const QString &kind, const QString &id, const QString &title);

    // ---- what Deezer offers beside the catalog ----
    QWidget *buildMonthsPage();     // My Deezer Month: the last twelve months
    QWidget *buildTogetherPage();   // Music Together: the groups, a new one, one joined by link
    QWidget *buildAlbumsPage();     // a list of albums under a title (an album's other versions)
    void checkNews();               // after sign-in: the newest month's banner, the bell's count
    void setInboxCount(int unseen); // the bell's badge
    void openInbox();               // the notification center, under the bell
    void loadMonths();
    // A change to Music Together ("create", "join", "leave", "refresh"; none: just read), then the groups.
    void loadGroups(const QString &action = QString(), const QString &group = QString());
    void showVersions(const QString &albumId);
    void playFlowMood(const QString &id, const QString &title);
    void openFlowTuner();
    void reportTrack(const QString &trackId);
    void realignQueueCursor();              // cursor -> current track's new row

    // ---- playback ----
    void playFrom(const QVector<Track> &list, int index);
    void playFromSearch(int index);         // a search track row, per DZAfterSearch
    // Shows and starts the row at m_queueIndex, by play when given, else as its kind.
    void playCurrent(std::function<void()> play = {});
    void showTransport(const Track &t);     // the scrubber and the modes for the track that starts
    void togglePause();
    void next();
    void prev();
    void setVolume(int percent);
    void setNowPlaying(const Track &t);
    void tintTransport(const QString &artworkUrl);         // the cover's color behind the bar
    void fadeIn(QWidget *w, double from);                  // opacity from -> 1 (cover, like)
    void launcherProgress(const QJsonArray &jobs);         // a download job's progress on the task manager entry
    void notifyTrack(const Track &t, const QImage &cover); // track change while in the background
    // Paint the repeat/shuffle toggles for a given engine state. The click/toggle
    // handlers command the engine; tick() calls these to reconcile the buttons
    // with engine truth (phone remote / control API / routed device) — they emit
    // nothing to the engine (shuffle blocks signals to avoid a feedback command).
    void applyRepeatButton(int mode);   // 0 off, 1 all, 2 one
    void applyShuffleButton(bool on);
    void tick();
    // The poll's schedule: 250 ms while playing with the window shown, a second while
    // loading, playing behind other windows or driving a Connect device, 5 s otherwise.
    int pollDelay() const;
    void pollSoon();
    void waitForChange();
    // Runs an engine command off the GUI thread (it blocks when routed to a Connect device),
    // then polls at once so the UI follows it.
    void command(std::function<void()> fn);
    void loadRadio();                       // the Live radio page, in the track table
    // Gapless/crossfade: the deterministic (non-shuffle) next index, and a
    // preload of that track so the engine can swap to it seamlessly on finish.
    int  nextIndexDeterministic() const;
    QByteArray queueRows() const;
    void preloadNext();
    bool autoTransitionEnabled() const { return m_gapless || m_crossfadeMs > 0; }

    // ---- Purple Disc Connect (LAN device picker) ----
    void openConnectPicker();                                   // discover, then show
    void showConnectPicker(const QVector<ConnectDevice> &devices,
                           const QString &connectedAddr);
    void connectDevice(const QString &addr, const QString &name, const QString &code = {}); // pairs first with a code
    void disconnectDevice();                                    // back to this computer
    void refreshConnectButton();                               // paint from DZConnectedDevice

    // ---- OS integration: MPRIS media controls, tray, settings ----
    void setupMpris();
    void setupTray();
    void openSettings();
    void openPhoneRemote();

    // ---- update check: once per launch, background, non-intrusive.
    // Never blocks startup and never downloads/installs anything — it only
    // offers a link to the GitHub release page.
    void checkForUpdates();
    void showUpdateBanner(const QString &latest, const QString &url,
                          const QString &notes);
    void applyAccount(const QByteArray &json);
    // Login failed because the machine is offline — swap the whole UI to a
    // blocking "No Internet" page whose Retry button re-runs startLogin().
    void showNoInternet();
    void applyQuality(int level);
    void applyReplayGain(bool on);
    void applyAudioDevice(const QString &deviceId);
    void applyGapless(bool on);
    void applyCrossfade(int ms);
    void quitApp();
    QString settingsPath() const;

    // ---- widgets ----
    // Top-level stack: the full app UI (index 0) plus the lazily-appended
    // No-Internet retry page, selected by pointer (setCurrentWidget) so its exact
    // index doesn't matter.
    QStackedWidget*m_rootStack      = nullptr;
    QWidget       *m_noInternetPage = nullptr;   // "No Internet" retry page
    QListWidget   *m_sidebar       = nullptr;
    QStackedWidget*m_stack         = nullptr;

    // "Up next" queue editor dock (right dock area) + its list of queue rows.
    QDockWidget   *m_queueDock     = nullptr;
    QListWidget   *m_queueList     = nullptr;

    // Central widget's top-level layout — the update banner inserts itself at
    // row 0 above the sidebar/content splitter, and removes itself on dismiss.
    QVBoxLayout   *m_centralLayout = nullptr;
    QFrame        *m_updateBanner  = nullptr;   // non-null while the banner is shown
    QFrame        *m_recapBanner   = nullptr;   // My Deezer Year's banner, non-null while shown
    QPushButton   *m_recapEntry    = nullptr;   // the Stats page's way to the story

    // home page (stack index 0)
    QLabel        *m_homeGreeting      = nullptr;
    QListWidget   *m_homeTracksRail    = nullptr;
    QListWidget   *m_homePlaylistsRail = nullptr;

    QLabel        *m_tracksHeader  = nullptr;
    QTableWidget  *m_trackTable    = nullptr;
    QListWidget   *m_playlistGrid  = nullptr;
    QLineEdit     *m_searchEdit    = nullptr;
    QTableWidget  *m_searchTrackTable = nullptr;
    QListWidget   *m_searchResults = nullptr;

    // lyrics page
    QLabel        *m_lyricsTitle   = nullptr;
    QListWidget   *m_lyricsList    = nullptr;   // one item per line (synced or plain)

    // artist page
    QLabel        *m_artistName    = nullptr;
    QLabel        *m_artistFans    = nullptr;
    QLabel        *m_artistAvatar  = nullptr;
    QTableWidget  *m_artistTopTable    = nullptr;
    QListWidget   *m_artistAlbumsGrid  = nullptr;
    QListWidget   *m_artistRelatedGrid = nullptr;

    // charts page (tracks table + albums/artists/playlists grid)
    QTableWidget  *m_chartsTrackTable = nullptr;
    QListWidget   *m_chartsResults    = nullptr;
    QComboBox     *m_chartsGenre      = nullptr; // "0" all genres, then Deezer's

    // podcasts pages
    QLineEdit     *m_podcastSearchEdit = nullptr;
    QListWidget   *m_podcastGrid       = nullptr;   // shows grid
    QLabel        *m_podcastTitle      = nullptr;   // episodes page header
    QListWidget   *m_episodeList       = nullptr;   // episodes of the open show

    // history page (recently played + listening stats)
    QTableWidget  *m_historyTable    = nullptr;     // recently played (play by id)
    QLabel        *m_statsTotal      = nullptr;     // the Stats page: listening time over the period
    QListWidget   *m_statsTopTracks  = nullptr;     // top tracks (play by id)
    QListWidget   *m_statsTopArtists = nullptr;     // top artists (informational)
    QListWidget   *m_statsTopAlbums  = nullptr;     // top albums (informational)
    QListWidget   *m_statsBars       = nullptr;     // plays by weekday, then by hour
    QWidget       *m_statsBody       = nullptr;     // the lists and bars, hidden with no history
    QComboBox     *m_statsPeriod     = nullptr;
    // The shown list's filter and sort (the engine's DZFilterListIDs): the tracks page's and
    // the history page's; m_listKey is the tracks page's list as the engine keeps it, "" for none.
    QLineEdit     *m_listFilter = nullptr, *m_historyFilter = nullptr;
    QComboBox     *m_listSort = nullptr, *m_historySort = nullptr;
    QString        m_listKey;
    QLabel        *m_privateMark = nullptr;     // the private session's mark beside the title
    QAction       *m_privateAct = nullptr;      // the private session (Playback menu and Settings)

    // "Download album"/"Download playlist" button in the tracks-page header,
    // shown only while an album or playlist is displayed (premium-gated).
    QPushButton   *m_downloadListBtn = nullptr;

    QToolButton *m_prevBtn = nullptr, *m_playBtn = nullptr, *m_nextBtn = nullptr;
    QToolButton *m_likeBtn = nullptr;
    QToolButton *m_connectBtn = nullptr;        // PurpleDisc Connect device picker
    QToolButton *m_shuffleBtn = nullptr, *m_repeatBtn = nullptr, *m_speedBtn = nullptr;
    QSlider     *m_seek = nullptr, *m_vol = nullptr;
    QLabel      *m_nowPlaying = nullptr, *m_cover = nullptr,
                *m_posLabel = nullptr, *m_durLabel = nullptr;
    QLabel      *m_explicitBadge = nullptr;  // styled "E" tag shown for explicit tracks
    QLabel      *m_previewBadge  = nullptr;  // styled "Preview" tag while DZIsPreview()==1
    QToolButton *m_formatChip = nullptr;    // the codec chip; its menu has the stream's details
    QLabel      *m_offlineBadge  = nullptr;  // styled "Offline" tag when the current track is saved offline
    QTimer      *m_poll = nullptr;
    bool         m_waitingChange = false; // a DZWaitChange runs (waitForChange)
    bool         m_background = false;    // the engine was told the window is out of sight
    void         syncBackground();
    long long    m_changeGen = 0;         // the change generation it returned last
    int          m_pollState = 0;      // DZState and the route as the last poll saw them
    bool         m_pollRouted = false;
    bool         m_formatDue = true;   // the now-playing version moved: read the format again

    // ---- data ----
    // home page data
    QVector<Track>    m_homeTracks;
    QVector<Playlist> m_homePlaylists;

    QVector<Track>    m_tableTracks;    // rows currently shown in m_trackTable
    QVector<Track>    m_searchTracks;   // rows currently shown in m_searchTrackTable
    QVector<Album>    m_searchAlbums;
    QVector<ArtistInfo> m_searchArtists; // artist tiles in m_searchResults (kind 2)
    QVector<Playlist> m_searchPlaylists;
    QVector<Playlist> m_playlists;

    // charts data (backs m_chartsTrackTable + m_chartsResults)
    QVector<Track>      m_chartsTracks;
    QVector<Album>      m_chartsAlbums;
    QVector<ArtistInfo> m_chartsArtists;
    QVector<Playlist>   m_chartsPlaylists;

    // podcasts data
    QVector<Podcast> m_podcasts;
    QVector<Episode> m_episodes;
    QString          m_currentPodcastName;   // shown as the now-playing "artist"

    // history page data (both play by id through playFrom)
    QVector<Track>   m_historyTracks;        // rows of m_historyTable
    QVector<Track>   m_historyAll;           // the history as loaded: the rows its filter orders
    QVector<Track>   m_listAll;              // the tracks page's list as loaded: the rows its filter orders
    bool             m_listAllTaken = false; // m_listAll holds the list now shown
    QVector<Track>   m_statsTrackList;       // backs m_statsTopTracks

    // Liked-songs ids known to the UI. There is no is-liked query, so this is a
    // best-effort local mirror: seeded from the Liked Songs view and updated on
    // every like/unlike so the heart reflects state for known tracks.
    QSet<QString> m_likedIds;
    QSet<QString> m_favKeys;   // the favorites set but liked tracks: "album:<id>", ..., "livestream:<id>"
    // Search's top result: a one-row track table (a track the results hold) or a one-item
    // list (an album, artist or playlist they hold), under "Top result"; hidden otherwise.
    QLabel *m_bestLabel = nullptr;
    QTableWidget *m_bestTable = nullptr;
    QListWidget *m_bestList = nullptr;
    QVector<Track> m_bestTracks;
    QVector<Track> m_searchStations;   // stations a search found (kind 3 in the results grid)
    int m_bestIndex = -1;
    void openSearchItem(QListWidgetItem *it);
    void showBest(const QJsonObject &best, int gen);
    qint64 m_favVersion = -1; // DZFavoritesVersion m_likedIds was read at
    QWidget *m_transport = nullptr;
    int       m_tintGen = 0;
    bool      m_trackNotify = false;                 // Settings: notify on a track change (default off)
    // Track ids saved for offline playback: seeded from DZOfflineIDsJSON at login
    // (seedFavorites) and grown by each DZPinOffline; it drives the "downloaded"
    // indicator.
    QSet<QString> m_offlineIds;
    QString       m_currentPlaylistId;       // set while the shared table shows a playlist
    QString       m_currentPlaylistName;     // its display name (batch-download message)
    QString       m_currentAlbumId;          // set while the shared table shows an album
    QString       m_currentAlbumName;        // its display name (batch-download message)

    // lyrics state
    QVector<qint64>            m_lyricsTimes;        // per-row start time (synced only)
    QString m_lyricsRequestedId;    // most recent fetch target (guards re-fetch)
    bool    m_lyricsIsSynced = false;
    bool    m_lyricsFollowsPlayback = false; // auto-refetch when the track changes
    int     m_lyricsActiveRow = -1;          // highlighted line, or -1
    int     m_lyricsGen       = 0;           // guards async lyrics results

    // artist state
    QString             m_currentArtistId;   // artist on the artist page ("Start radio")
    QVector<Track>      m_artistTopTracks;
    QVector<Album>      m_artistAlbums;
    QVector<ArtistInfo> m_artistRelated;

    int m_returnPage = 0;           // stack index to restore from lyrics/artist

    QVector<Track> m_queue;             // the playing queue
    QByteArray m_radioType;              // m_radioSeed's page type; Flow's when set by a Flow (playFrom)
    QString m_radioSeed;                // a search pick whose song radio the engine appends (playFrom)
    long long m_queueVersion = -1;      // DZQueueVersion as last followed by tick()
    long long m_npVersion = -1;         // DZNowPlayingVersion as last read by tick()
    long long m_settingsVersion = -1;   // DZPoll's settings version as last read by tick()
    bool m_volumeDue = true;            // the volume to read back once no send is pending
    bool m_preview = false;             // the engine streams a 30-second preview
    int            m_queueIndex = -1;
    Track          m_current;
    bool           m_hasCurrent = false;
    bool           m_currentIsEpisode = false; // podcast episode (plain-stream path)

    bool m_loggedIn   = false;
    bool m_seeking    = false;          // true while the user drags the seek slider
    int  m_lastFinished = 0;            // last DZFinishedCount() seen (auto-advance)
    std::atomic<int> m_artGen{0};        // bumped on every list reload to drop stale art (read by the art workers)
    int  m_listGen    = 0;              // bumped by each shared-table loader; a reply for an older one is dropped
    int  m_searchGen  = 0;              // the same for searches
    int  m_statsGen   = 0;              // the same for the stats period
    int  m_playGen    = 0;              // bumped per track start; guards now-playing cover
    bool m_shuffle    = false;
    int  m_repeat     = 0;              // 0 off, 1 all, 2 one

    // Volume sender state (see setVolume): latest requested percent + whether
    // a sender worker is alive. Atomics — read/written from worker threads.
    std::atomic<int>  m_pendingVol{100};
    std::atomic<bool> m_volInFlight{false};

    // ---- OS integration state ----
    MprisController *m_mpris       = nullptr;   // session-bus media controls
    QSystemTrayIcon *m_tray        = nullptr;   // background / close-to-tray
    QString          m_lastStatus;              // dedupe MPRIS PlaybackStatus
    QString          m_connectName;             // friendly name of the connected device
    bool             m_connectScanning = false; // a Connect discovery scan is in flight
    QString          m_castAddr;                // last DZConnectedDevice() seen (tick diff)
    QLabel          *m_castLabel = nullptr;     // status-bar "Playing on <device>" indicator
    int              m_quality     = 0;         // 0 Normal, 1 High, 2 HiFi
    bool             m_closeToTray = true;      // honor close-to-tray setting
    bool             m_gapless     = false;     // gapless playback (DZGapless)
    int              m_crossfadeMs = 0;         // crossfade duration ms (DZCrossfadeMS)

    // ---- account tier (DZAccountJSON) ----
    QString m_accountName, m_accountOffer;      // shown in About / status bar
    bool    m_premium     = false;              // paid plan (gates Download; drives previews)
    bool    m_haveAccount = false;              // DZAccountJSON parsed OK
    QLabel *m_freeHint    = nullptr;            // status-bar "Free · standard quality (128 kbps)" hint
    bool             m_forceQuit   = false;     // set by an explicit Quit
    bool             m_trayHintShown = false;   // first hide-to-tray notice

    // Cover-art fetches run on a dedicated bounded pool so a burst of downloads
    // never starves playback/browse work on the global pool.
    QThreadPool m_artPool;
    struct ArtWaiter {
        std::function<bool()> wanted;
        std::function<void(const QImage &)> apply;
    };
    QHash<QString, QImage> m_artCache;              // by URL, size and ratio; the oldest go past kArtCached
    QStringList m_artCacheOrder;
    QHash<QString, QVector<ArtWaiter>> m_artWaiting; // fetches in flight, each with who waits on it
    // The engine queue's edits (move, remove, clear): one at a time, in order, off the UI
    // thread, as each waits for a Connect device when routed.
    QThreadPool m_queuePool;
    void queueEdit(std::function<void()> edit, std::function<void()> then = {});
    void markQueueRow(int cur);     // Up Next's playing row marked, the rows kept
    bool m_queuePanelDirty = false; // Up Next changed while hidden: built when it shows
    bool m_webOpen = false;         // a web page is loading or open: a second Open does nothing
    QPointer<QWidget> m_deck;       // the year's or a month's deck while it is open
    QString m_deckPage;             // its kind:id

    // ---- what Deezer offers beside the catalog ----
    QToolButton *m_inboxBtn = nullptr;        // the bell, in the menu bar's corner
    QFrame      *m_monthBanner = nullptr;     // the newest month's banner, non-null while shown
    QListWidget *m_monthsList = nullptr;
    QWidget     *m_groupsBox = nullptr;       // the group cards
    QLineEdit   *m_joinEdit = nullptr;        // a group's link to join by
    QLabel      *m_albumsTitle = nullptr;
    QListWidget *m_albumsGrid = nullptr;
    QVector<Album> m_albumsShown;             // backs m_albumsGrid
    QListWidget *m_homeReleasesRail = nullptr;
    QVector<Album> m_homeReleases;
    QWidget     *m_homeFlows = nullptr;       // Flow's moods and genres as chips, then the tuner
    QVector<QStringList> m_flowMoods;         // {id, title, group} per Flow
    QWidget     *m_artistAbout = nullptr;     // concerts and biography, hidden without either
    QListWidget *m_artistConcerts = nullptr;
    QLabel      *m_artistBio = nullptr;
    QToolButton *m_listMoreBtn = nullptr;     // the tracks page's More menu (an album or a playlist)

    // ---- what every app offers beside the pages above (the end of mainwindow.cpp) ----
    void resetAccountView();                  // another account, or none: nothing of the last one stays
    void setOffline(bool on);                 // signed in on the music kept offline: the banner and Retry
    void adoptList(const QVector<Track> &tracks); // a list loaded into the tracks page, through its filter
    void fillHomeMore(const QJsonObject &pinned, const QJsonDocument &recent, const QJsonArray &topAlbums, int gen);
    void openItemCard(QListWidgetItem *it);   // a Home or search-history card ({type,id}) opened
    bool isPinned(const QString &type, const QString &id) const;
    void refreshPinned();
    void togglePin(const QString &type, const QString &id); // type "Album", "Artist", "Playlist", "Podcast", "Track"
    void recordPick(const QString &type, const QString &id); // the account's recently picked
    QWidget *buildSearchHistory();
    void showSearchHistory();                 // an empty search: recent searches and picks
    void applySearchFilter();                 // the results through the kind chosen
    QWidget *buildFavoritesPage();            // stack index 14: the favorite albums or artists
    void loadFavoriteList(const QString &kind); // "album" or "artist"
    void filterFavoriteList();
    void loadFavoritePodcasts();
    void showPodcasts(const QJsonObject &obj); // the podcasts' grid from a {"podcasts":[...]} reply
    void editPlaylistDetails(const Playlist &p);
    void moveInPlaylist(int row, int by);     // an own playlist's row one place up (-1) or down
    void showTrackDetails(const QString &id);
    void readEpisodeMarks(const QJsonObject &marks);
    void markEpisodePlayed(const QString &id, bool played);
    void saveQueueAsPlaylist();
    void banItem(const QString &kind, const QString &id); // Don't recommend ("track", "artist")
    void startDownload(const QString &kind, const QString &id, const QString &title);
    void followDownloads(qint64 version);     // the jobs, when their version moved (tick)
    void renderJobs(const QJsonArray &jobs);
    void openDownloads(QWidget *parent = nullptr);
    void keepOffline(const QString &kind, const QString &id, const QString &name);
    void openOfflineMusic(QWidget *parent = nullptr);
    void refreshOfflineMusic();
    void renderOfflineMusic(const QJsonObject &pins, const QJsonObject &prog);
    void updateElsewhere(int state);          // what plays in another player of the account
    void takeOver();                          // Play here
    void nameIconButtons(QWidget *root);      // an icon-only button's accessible name is its tooltip

    int  m_pageGen = 0, m_chartsGen = 0, m_podcastGen = 0; // a page left, a genre or a search superseded
    std::atomic<int> m_artistGen{0};          // the artist page's own load
    bool m_offline = false;
    QFrame *m_offlineBanner = nullptr;
    QWidget *m_homeMore = nullptr;            // Home's Pinned, Recently played and Top albums
    QByteArray m_pinnedJson;                  // DZPinnedJSON as last read
    QComboBox *m_searchKind = nullptr;
    QWidget *m_searchBody = nullptr, *m_searchHistoryBox = nullptr;
    QLabel *m_searchTracksLabel = nullptr, *m_searchResultsLabel = nullptr;
    QLabel *m_queryTitle = nullptr, *m_pickTitle = nullptr, *m_historyEmpty = nullptr;
    QListWidget *m_queryList = nullptr, *m_pickList = nullptr;
    QPushButton *m_clearHistory = nullptr;
    QLabel *m_favTitle = nullptr;
    QLineEdit *m_favFilter = nullptr;
    QComboBox *m_favSort = nullptr;
    QListWidget *m_favGrid = nullptr;
    QString m_favKind;
    bool m_favLoading = false;
    QVector<Album> m_favAlbums;
    QVector<ArtistInfo> m_favArtists;
    QSet<QString> m_heardEpisodes;            // the account's episode marks
    QHash<QString, int> m_episodeOffsets;     // seconds heard of the episodes not finished
    QSet<qint64> m_startedJobs;               // download jobs started here: their outcome is told
    qint64 m_downloadsVersion = -1;
    QListWidget *m_jobsList = nullptr;        // the Downloads window's list, while it is open
    QListWidget *m_offlineList = nullptr;     // the Offline music window's list, while it is open
    QFrame *m_elsewhereBar = nullptr;
    QLabel *m_elsewhereText = nullptr;
    QPushButton *m_playHere = nullptr;
    QString m_elsewhereId;
    qint64 m_elsewhereVersion = -1;
    int m_elsewhereState = -1;
    qint64 m_pendingSeekMs = 0;               // Play here: where it stood, sought once it plays here
    QString m_pendingSeekId;
};
