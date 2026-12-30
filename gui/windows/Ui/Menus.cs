// Context menus for tracks, episodes, albums and playlists, and the commands behind them. Queue
// additions confirm with the toasts of Deezer's app.

using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

// Where a track menu opens. PlaylistId: the own playlist listing the track (adds "Remove from this
// playlist"); Queue: a queue row, Index its row (adds "Remove from queue"); Bar: the player bar's
// menu (add to playlist, radio, download); Page: the track's own page (no Like, Radio or details);
// AlbumId: the album page listing the track (no "Go to album").
internal sealed record TrackMenu(string PlaylistId = "", bool Queue = false, bool Bar = false, bool Page = false, string AlbumId = "")
{
    public int Index { get; init; } = -1;
}

internal static class Menus
{
    private static Player Player => App.Player;
    private static Library Library => App.Library;
    private static Session Session => App.Session;

    public static void Track(IList<MenuFlyoutItemBase> items, Track t, TrackMenu context)
    {
        bool row = !context.Bar;
        if (t.IsLive)
        {
            // A station (the bar, a queue row): the station's menu.
            var s = new Station { Id = t.Id, Name = t.Station.Length > 0 ? t.Station : t.Name, Picture = t.ArtworkUrl, Playable = !t.Unavailable };
            Station(items, s, new[] { s });
            Group(items, context.Queue ? Item("Queue_Remove", Icons.Remove, () => Player.RemoveAt(context.Index)) : null);
            return;
        }
        Group(items,
            row ? Item("Menu_PlayNext", Icons.PlayNext, () => QueueTrack(t, next: true)) : null,
            row ? Item("Menu_AddToQueue", Icons.Queue, () => QueueTrack(t, next: false)) : null);
        if (t.IsEpisode)
        {
            Episode(items, t, context);
            return;
        }
        // The order every app uses: queue, playlist and like, download and offline, share, open.
        bool liked = Player.IsLiked(t.Id);
        Group(items,
            Net(AddToPlaylist(t)),
            row && !context.Page ? Net(Item(liked ? "Menu_Unlike" : "Menu_Like", liked ? Icons.HeartFill : Icons.Heart, () => Player.Like(t, !liked))) : null,
            context.PlaylistId.Length > 0 ? Net(Item("Menu_RemoveFromPlaylist", Icons.Remove, () => RemoveFromPlaylist(context.PlaylistId, t))) : null,
            context.Queue ? Item("Queue_Remove", Icons.Remove, () => Player.RemoveAt(context.Index)) : null);
        Group(items,
            Net(Disabled(Item("Menu_Download", Icons.Download, () => Download(t)), !Session.CanDownload, "Menu_DownloadRequiresPremium")),
            OfflineItem(Offline.TrackKind, t.Id, App.Offline.IsPinned(t.Id)));
        Group(items,
            Item("Menu_Share", Icons.Share, () => ShareSheet.Show("track", t.Id, t.Name)),
            Item("Menu_CopyLink", Icons.Link, () => CopyLink("track", t.Id)),
            Pin(new SearchItem { Type = "Track", Id = t.Id, Title = t.Name, Subtitle = t.ArtistLine, Picture = t.ArtworkUrl }));
        Group(items,
            context.Page ? null : Net(Item("Menu_TrackDetails", Icons.Info, () => TrackView.Open(t))),
            row && t.ArtistId.Length > 0 ? Net(Item("Menu_GoToArtist", Icons.Person, () => ArtistView.Open(t.ArtistId))) : null,
            t.AlbumId.Length > 0 && t.AlbumId != context.AlbumId ? Net(Item("Menu_GoToAlbum", Icons.Album, () => GoToAlbum(t))) : null,
            context.Page ? null : Net(Item("Menu_StartRadio", Icons.Flow, () => StartRadio(t))));
        Group(items,
            Net(Item("Ban_Track", Icons.Remove, () => DontRecommend("track", t.Id))),
            context.Bar && t.ArtistId.Length > 0 ? Net(Item("Ban_Artist", Icons.Remove, () => DontRecommend("artist", t.ArtistId))) : null,
            Net(Item("Report_Title", Icons.Flag, () => Discover.Report(t))));
    }

    private static void GoToAlbum(Track t) => CollectionView.Open(PurpleDisc.Collection.Of(new Album
    {
        Id = t.AlbumId, Name = t.AlbumName, ArtworkUrl = t.ArtworkUrl,
        Artists = t.ArtistId.Length > 0 ? new[] { new ArtistRef { Id = t.ArtistId, Name = t.ArtistLine } } : Array.Empty<ArtistRef>(),
    }));

    // In the web player's order: mark played or not, share, the description.
    private static void Episode(IList<MenuFlyoutItemBase> items, Track t, TrackMenu context)
    {
        bool heard = Episodes.Mark(t.Id) is { Heard: true };
        Group(items,
            Net(Item(heard ? "Episode_MarkUnplayed" : "Episode_MarkPlayed", heard ? Icons.Remove : Icons.Check, () => Episodes.SetPlayed(t, !heard))),
            Item("Menu_Share", Icons.Share, () => ShareSheet.Show("episode", t.Id, t.Name)),
            Item("Menu_CopyLink", Icons.Link, () => CopyLink("episode", t.Id)),
            Episodes.Info(t) is { Description.Length: > 0 } ep ? Item("Episode_LearnMore", Icons.Info, () => _ = Dialogs.Message(t.Name, ep.Description)) : null,
            context.Queue ? Item("Queue_Remove", Icons.Remove, () => Player.RemoveAt(context.Index)) : null);
    }

    // Copies the item's deezer.com link (kind: track, album, playlist, artist, show, episode), with
    // the toast Deezer's apps show.
    public static void CopyLink(string kind, string id)
    {
        var data = new Windows.ApplicationModel.DataTransfer.DataPackage();
        data.SetText(Rules.ItemShareUrl(kind, id));
        Windows.ApplicationModel.DataTransfer.Clipboard.SetContent(data);
        Toast.Info(Loc.S("Link_Copied_" + kind), "");
    }

    // "Don't recommend": kind "track" or "artist". The playing track, or one by that artist, is
    // skipped, as Deezer's apps do.
    public static async void DontRecommend(string kind, string id)
    {
        bool ok = await Task.Run(() => DeezerCore.DZSetRecommendationBan(kind, id, 1) != 0);
        if (ok) SkipBanned(kind, id);
        if (ok) Toast.Info(Loc.S("Ban_Done_" + kind), "");
        else Toast.Error(Loc.S("Error_Generic"), "");
    }

    // After a ban: the playing track, or one by that artist, is skipped; with nothing after it,
    // playback stops.
    internal static void SkipBanned(string kind, string id)
    {
        if (Player.Current is not { } cur || (kind == "track" ? cur.Id : cur.ArtistId) != id) return;
        if (Player.HasNext) Player.Next();
        else Player.Stop();
    }

    // A mix, a list or the queue kept as a new playlist, named by the user.
    public static async void SaveAsPlaylist(string suggested, IReadOnlyList<Track> tracks)
    {
        string name = await Dialogs.Prompt(Loc.S("Dialog_SaveAsPlaylistTitle"), Loc.S("Dialog_PlaylistNamePlaceholder"), suggested);
        if (name.Length == 0) return;
        if (await Library.CreatePlaylistAsync(name, tracks) == null) Toast.Error(Loc.S("Dialog_CreateFailTitle"), Loc.S("Dialog_CreateFailBody"));
        else Toast.Success(Loc.Format("Dialog_SavedAsPlaylistFormat", name), "");
    }

    // Title, description, private or collaborative (not both), as the web player edits them.
    public static async void EditPlaylist(string id)
    {
        var d = await Task.Run(() => DeezerCore.PlaylistDetails(id));
        if (d.Error.Length > 0)
        {
            Toast.Error(Loc.S("Playlist_EditFailTitle"), d.Error);
            return;
        }
        var title = new TextBox { Header = Loc.S("Playlist_Title"), Text = d.Title };
        var description = new TextBox { Header = Loc.S("Playlist_Description"), Text = d.Description, AcceptsReturn = true, TextWrapping = Microsoft.UI.Xaml.TextWrapping.Wrap };
        // No On/Off beside them, as every switch of the app: the framework's words are the system's language.
        var isPrivate = new ToggleSwitch { Header = Loc.S("Playlist_Private"), IsOn = d.IsPrivate, OnContent = "", OffContent = "" };
        var collaborative = new ToggleSwitch { Header = Loc.S("Playlist_Collaborative"), IsOn = d.IsCollaborative, OnContent = "", OffContent = "" };
        isPrivate.Toggled += (_, _) => { if (isPrivate.IsOn) collaborative.IsOn = false; };
        collaborative.Toggled += (_, _) => { if (collaborative.IsOn) isPrivate.IsOn = false; };
        var form = Ui.Stack(Space.M, title, description, isPrivate, collaborative);
        form.Width = Size.FlyoutWidth;
        if (!await Dialogs.Form(Loc.S("Dialog_EditPlaylistTitle"), form, Loc.S("Btn_Save"))) return;
        var change = new System.Text.Json.Nodes.JsonObject();
        if (title.Text.Trim() is { Length: > 0 } t && t != d.Title) change["title"] = t;
        if (description.Text != d.Description) change["description"] = description.Text;
        if (isPrivate.IsOn != d.IsPrivate) change["isPrivate"] = isPrivate.IsOn;
        if (collaborative.IsOn != d.IsCollaborative) change["isCollaborative"] = collaborative.IsOn;
        if (change.Count == 0) return;
        string json = change.ToJsonString();
        if (!await Task.Run(() => DeezerCore.DZUpdatePlaylist(id, json) != 0))
        {
            Toast.Error(Loc.S("Playlist_EditFailTitle"), "");
            return;
        }
        if (change["title"] is { } newTitle) Library.RenamedPlaylist(id, (string)newTitle!);
    }

    private static void QueueTrack(Track t, bool next)
    {
        if (next) Player.PlayNext(t);
        else Player.Enqueue(t);
        Toast.Show(InfoBarSeverity.Informational, Loc.S(next ? "Queue_TrackNext" : "Queue_TrackAdded"), "",
            next ? null : OpenQueueButton("Btn_Open"));
    }

    // An album's, playlist's or podcast's menu, the same on its tile and its page: Play next and Add
    // to queue (none for an empty list) | Favorite (when the kept lists know), Available offline |
    // Go to artist | Pin, Copy link | Edit, Delete for one's own playlist.
    public static void Collection(IList<MenuFlyoutItemBase> items, Collection c, int trackCount = -1)
    {
        string kind = c.Kind switch { CollectionKind.Album => "album", CollectionKind.Playlist => "playlist", CollectionKind.Podcast => "podcast", _ => "" };
        if (kind.Length == 0) return;
        bool own = kind == "playlist" && Library.IsOwn(c.OwnerId);
        if (trackCount != 0)
            Group(items,
                Item("Menu_PlayNext", Icons.PlayNext, () => QueueCollection(c, next: true)),
                Item("Menu_AddToQueue", Icons.Queue, () => QueueCollection(c, next: false)));
        Group(items,
            kind == "podcast" || trackCount == 0 ? null : Net(AddCollectionToPlaylist(kind, c.Id)),
            own ? null : Favorite(kind, c.Id),
            kind == "podcast" ? null : OfflineItem(kind, c.Id, App.Offline.IsPinned(kind, c.Id)));
        Group(items, Item("Menu_Share", Icons.Share, () => ShareSheet.Show(kind == "podcast" ? "show" : kind, c.Id, c.Title)),
            Item("Menu_CopyLink", Icons.Link, () => CopyLink(kind == "podcast" ? "show" : kind, c.Id)),
            Pin(new SearchItem { Type = c.Kind.ToString(), Id = c.Id, Title = c.Title, Subtitle = c.Owner, Picture = c.ArtUrl }));
        Group(items, c.ArtistId.Length > 0 ? Net(Item("Menu_GoToArtist", Icons.Person, () => ArtistView.Open(c.ArtistId))) : null,
            kind == "playlist" ? Net(Item("Quiz_Playlist", Icons.Quiz, () => WebPageView.Open("quiz", c.Id))) : null);
        if (own) Group(items, Net(Item("Playlist_Edit", Icons.Rename, () => EditPlaylist(c.Id))), Net(Item("Playlist_Cleanup", Icons.Delete, () => Cleanup(c))),
            Net(Item("Menu_Delete", Icons.Delete, () => Delete(c))));
    }

    // Clean up: an own playlist's later copies of a listed track and its tracks Deezer no longer
    // streams, removed in one go once confirmed.
    private static async void Cleanup(Collection c)
    {
        var (dups, gone, error) = await Task.Run(() => DeezerCore.PlaylistCleanup(c.Id));
        if (error.Length > 0)
        {
            Toast.Error(Loc.S("Playlist_Cleanup"), error);
            return;
        }
        if (dups.Length + gone.Length == 0)
        {
            Toast.Info(Loc.S("Playlist_CleanupNothing"), "");
            return;
        }
        var found = new List<string>();
        if (dups.Length > 0) found.Add(Loc.Plural("Cleanup_Duplicates", dups.Length));
        if (gone.Length > 0) found.Add(Loc.Plural("Cleanup_Unavailable", gone.Length));
        if (!await Dialogs.Confirm(Loc.S("Playlist_Cleanup"), string.Join("\n", found), Loc.S("Btn_Remove"))) return;
        string[] ids = [.. dups, .. gone];
        if (await Task.Run(() => DeezerCore.RemoveFromPlaylistAll(c.Id, ids)))
        {
            Library.Remove(Library.Key("playlist", c.Id));
            Library.Remove(Library.PlaylistsKey); // its count
            Toast.Success(Loc.Plural("Cleanup_Removed", ids.Length), "");
        }
        else Toast.Error(Loc.S("Playlist_Cleanup"), Loc.S("Playlist_RemoveFailBody"));
    }

    // Import playlist: a CSV export from another service or a spreadsheet becomes a playlist of what
    // Deezer has of it, named after the file; then what matched and what did not.
    public static async void ImportPlaylist()
    {
        var picker = new Windows.Storage.Pickers.FileOpenPicker();
        picker.FileTypeFilter.Add(".csv");
        picker.FileTypeFilter.Add(".txt");
        WinRT.Interop.InitializeWithWindow.Initialize(picker, App.WindowHandle);
        Windows.Storage.StorageFile? file;
        try { file = await picker.PickSingleFileAsync(); }
        catch (Exception ex)
        {
            AppLog.Write("import picker: " + ex.Message);
            return;
        }
        if (file == null) return;
        string text = await Windows.Storage.FileIO.ReadTextAsync(file);
        string title = file.DisplayName;
        Toast.Info(Loc.S("Playlist_Importing"), title, sticky: true);
        var r = await Task.Run(() => DeezerCore.ImportPlaylistCsv(text, title));
        Toast.Hide();
        if (r.Id.Length == 0)
        {
            Toast.Error(Loc.S("Playlist_Import"), Loc.S("Playlist_ImportFailed"));
            return;
        }
        Library.Remove(Library.PlaylistsKey);
        string body = r.Unmatched.Length == 0 ? "" : Loc.S("Playlist_ImportMissing") + "\n" + string.Join("\n", r.Unmatched);
        await Dialogs.Message(Loc.Plural("Playlist_Imported", r.Matched), body);
    }

    // Plays a station; the stations of `list` become the queue, so Next and Previous step through them.
    public static void PlayStation(Station s, IReadOnlyList<Station> list)
    {
        if (!s.Playable)
        {
            Toast.Error(Loc.S("Radio_Unplayable"), "");
            return;
        }
        var rows = list.Where(x => x.Id.Length > 0).Select(x => x.AsTrack()).ToList();
        int i = rows.FindIndex(t => t.Id == s.Id);
        if (i < 0)
        {
            rows = [s.AsTrack()];
            i = 0;
        }
        Player.Play(rows, i, new ListenContext("livestream", s.Id));
    }

    // A station's menu: play, favorite (kept on this device), share.
    public static void Station(IList<MenuFlyoutItemBase> items, Station s, IReadOnlyList<Station> list)
    {
        Group(items,
            s.Playable ? Item("Radio_Play", Icons.Play, () => PlayStation(s, list)) : null,
            Favorite("livestream", s.Id));
        Group(items,
            Item("Menu_Share", Icons.Share, () => ShareSheet.Show("livestream", s.Id, s.Name)),
            Item("Menu_CopyLink", Icons.Link, () => CopyLink("livestream", s.Id)));
    }

    // An artist's menu, on its tile and its page.
    public static void Artist(IList<MenuFlyoutItemBase> items, ArtistInfo a)
    {
        string id = a.Id;
        Group(items, Favorite("artist", id));
        Group(items,
            Item("Menu_Share", Icons.Share, () => ShareSheet.Show("artist", id, a.Name)),
            Item("Menu_CopyLink", Icons.Link, () => CopyLink("artist", id)),
            // No pin without a name (an artist page whose profile is not read yet).
            a.Name.Length > 0 ? Pin(new SearchItem { Type = "Artist", Id = id, Title = a.Name, Picture = a.ArtworkUrl }) : null);
        Group(items, Net(Item("Ban_Artist", Icons.Remove, () => DontRecommend("artist", id))));
    }

    // A More button whose menu `fill` makes each time it opens.
    public static Button MoreButton(Action<IList<MenuFlyoutItemBase>> fill)
    {
        var more = Ui.IconButton(Icons.More, "Tooltip_More", null);
        var menu = new MenuFlyout();
        menu.Opening += (_, _) =>
        {
            menu.Items.Clear();
            fill(menu.Items);
        };
        more.Flyout = menu;
        return more;
    }

    // In offline mode an item that needs Deezer is disabled, not hidden: a menu has the same items
    // online and offline.
    private static T Net<T>(T item) where T : MenuFlyoutItemBase
    {
        if (App.Offline.Mode) item.IsEnabled = false;
        return item;
    }

    // Add to or Remove from favorites, offered only when the kept lists know which.
    private static MenuFlyoutItem? Favorite(string kind, string id)
    {
        if (Library.IsFavorite(kind, id) is not { } on) return null;
        return Net(Item(on ? "Menu_RemoveFavorite" : "Menu_AddFavorite", on ? Icons.HeartFill : Icons.Heart, async () =>
        {
            if (!await Library.SetFavoriteAsync(kind, id, !on)) Toast.Error(Loc.S("Like_FailTitle"), Loc.S("Like_FailBody"));
        }));
    }

    // Pin to Home, or Unpin from Home when it is there (Type as Deezer names it: "Album", ...).
    public static MenuFlyoutItem Pin(SearchItem item)
    {
        bool pinned = Library.IsPinned(item.Type, item.Id);
        return Net(Item(pinned ? "Pin_Remove" : "Pin_Add", Icons.Pinned, async () =>
        {
            int r = await Library.SetPinnedAsync(item, !pinned);
            if (r == 1) Toast.Info(Loc.S(pinned ? "Pin_Removed" : "Pin_Added"), "");
            else Toast.Error(Loc.S(r == 2 ? "Pin_Full" : "Error_Generic"), "");
        }));
    }

    // An album or playlist is queued by the engine (DZQueueCollection), which the player follows by
    // the queue's version; a podcast's episodes, which the engine queue does not hold, here, and an
    // album's tracks too while an episode plays from this queue (-2).
    private static async void QueueCollection(Collection c, bool next)
    {
        int n = -2;
        if (c.Kind != CollectionKind.Podcast)
        {
            string kind = c.Kind == CollectionKind.Album ? "album" : "playlist";
            n = await Task.Run(() => DeezerCore.DZQueueCollection(kind, c.Id, next ? 1 : 0));
        }
        if (n == -2)
        {
            var tracks = c.TracksOf(await Library.GetAsync<Reply>(c.Key)).Where(t => !t.Unavailable).ToList();
            if (tracks.Count == 0)
            {
                Toast.Error(Loc.S("Queue_AddFailed"), "");
                return;
            }
            if (next) Player.PlayNext(tracks, c.Listen);
            else Player.Enqueue(tracks, c.Listen);
        }
        else
        {
            if (n <= 0)
            {
                Toast.Error(Loc.S("Queue_AddFailed"), "");
                return;
            }
            Player.PollNow();
        }
        bool album = c.Kind == CollectionKind.Album;
        string key = "Queue_" + c.Kind + (next ? "Next" : "Added");
        // As Deezer's app: an album offers the queue, a playlist does not.
        var open = !album ? null : OpenQueueButton(next ? "Btn_OpenQueue" : "Btn_Open");
        Toast.Show(InfoBarSeverity.Informational, Loc.S(key), "", open);
    }

    private static Button OpenQueueButton(string key) => Ui.Button(Loc.S(key), () =>
    {
        Toast.Hide();
        QueuePane.RequestOpen();
    });

    // "Available offline", ticked while it is (a track also through a pinned album or playlist,
    // which unticking it leaves pinned); the same plans that download may pin.
    private static MenuFlyoutItem OfflineItem(string kind, string id, bool pinned)
    {
        var item = CheckItem("Offline_Available", Icons.Pinned, pinned, on => SetOffline(kind, id, on));
        // Not again while its last pin or unpin is on the way.
        item.IsEnabled = !App.Offline.Busy(kind, id);
        return Disabled(item, !Session.CanDownload, "Menu_DownloadRequiresPremium");
    }

    public static async void SetOffline(string kind, string id, bool on)
    {
        string err = await App.Offline.SetPinnedAsync(kind, id, on);
        if (err.Length > 0) Toast.Error(Loc.S("Offline_FailTitle"), err);
    }

    // Adds the non-null items, a separator before them when the menu already has items.
    public static void Group(IList<MenuFlyoutItemBase> items, params MenuFlyoutItemBase?[] group)
    {
        bool first = true;
        foreach (var item in group)
        {
            if (item == null) continue;
            if (first && items.Count > 0) items.Add(new MenuFlyoutSeparator());
            first = false;
            items.Add(item);
        }
    }

    private static T Disabled<T>(T item, bool disabled, string reasonKey) where T : MenuFlyoutItemBase
    {
        if (!disabled) return item;
        item.IsEnabled = false;
        ToolTipService.SetToolTip(item, Loc.S(reasonKey));
        AutomationProperties.SetHelpText(item, Loc.S(reasonKey));
        return item;
    }

    public static MenuFlyoutItem Item(string key, string? glyph, Action onClick)
    {
        var item = new MenuFlyoutItem { Text = Loc.S(key), Icon = glyph == null ? null : Ui.Icon(glyph) };
        item.Click += (_, _) => onClick();
        return item;
    }

    // An item with the window's keys for the same command shown beside it.
    public static MenuFlyoutItem Keys(MenuFlyoutItem item, string keys)
    {
        item.KeyboardAcceleratorTextOverride = keys;
        AutomationProperties.SetAcceleratorKey(item, keys);
        return item;
    }

    // An on/off item: a check after its text while on, and the state for screen readers. A
    // ToggleMenuFlyoutItem would put a check column before the icon of every item in its menu.
    public static MenuFlyoutItem CheckItem(string key, string glyph, bool on, Action<bool> toggled)
    {
        var item = Item(key, glyph, () => toggled(!on));
        if (on) item.KeyboardAcceleratorTextOverride = "✓";
        AutomationProperties.SetItemStatus(item, Loc.S(on ? "Menu_On" : "Menu_Off"));
        return item;
    }

    private static MenuFlyoutSubItem AddToPlaylist(Track t)
    {
        var sub = new MenuFlyoutSubItem { Text = Loc.S("Menu_AddToPlaylist"), Icon = Ui.Icon(Icons.Add) };
        sub.Items.Add(Item("Menu_NewPlaylist", Icons.Add, () => AddToNewPlaylist(t)));
        // Only the account's own: Deezer refuses a track added to someone else's.
        var own = Library.Playlists.Where(p => Library.IsOwn(p.OwnerId)).ToList();
        if (own.Count > 0) sub.Items.Add(new MenuFlyoutSeparator());
        foreach (var p in own)
        {
            var item = new MenuFlyoutItem { Text = p.Name };
            item.Click += (_, _) => AddTo(p.Id, t);
            sub.Items.Add(item);
        }
        return sub;
    }

    // Every track of an album or playlist into one of the account's playlists, in one request.
    private static MenuFlyoutSubItem AddCollectionToPlaylist(string kind, string id)
    {
        var sub = new MenuFlyoutSubItem { Text = Loc.S("Menu_AddToPlaylist"), Icon = Ui.Icon(Icons.Add) };
        sub.Items.Add(Item("Menu_NewPlaylist", Icons.Add, async () =>
        {
            if (await CreatePlaylist() is { } created) AddCollectionTo(created.Id, kind, id);
        }));
        var own = Library.Playlists.Where(p => Library.IsOwn(p.OwnerId) && p.Id != id).ToList();
        if (own.Count > 0) sub.Items.Add(new MenuFlyoutSeparator());
        foreach (var p in own)
        {
            var item = new MenuFlyoutItem { Text = p.Name };
            item.Click += (_, _) => AddCollectionTo(p.Id, kind, id);
            sub.Items.Add(item);
        }
        return sub;
    }

    private static async void AddCollectionTo(string playlistId, string kind, string id)
    {
        if (!await Library.AddCollectionToPlaylistAsync(playlistId, kind, id)) Toast.Error(Loc.S("Dialog_AddFailTitle"), Loc.S("Dialog_AddFailBody"));
    }

    public static async void NewPlaylist() => await CreatePlaylist();

    private static async void AddToNewPlaylist(Track t)
    {
        if (await CreatePlaylist() is { } created) AddTo(created.Id, t);
    }

    private static async Task<Playlist?> CreatePlaylist()
    {
        string name = await Dialogs.Prompt(Loc.S("Dialog_NewPlaylistTitle"), Loc.S("Dialog_PlaylistNamePlaceholder"), "");
        if (name.Length == 0) return null;
        var created = await Library.CreatePlaylistAsync(name);
        if (created == null) Toast.Error(Loc.S("Dialog_CreateFailTitle"), Loc.S("Dialog_CreateFailBody"));
        return created;
    }

    private static async void AddTo(string playlistId, Track t)
    {
        if (!await Library.AddToPlaylistAsync(playlistId, t)) Toast.Error(Loc.S("Dialog_AddFailTitle"), Loc.S("Dialog_AddFailBody"));
    }

    private static async void RemoveFromPlaylist(string playlistId, Track t)
    {
        if (!await Library.RemoveFromPlaylistAsync(playlistId, t)) Toast.Error(Loc.S("Menu_RemoveFromPlaylist"), Loc.S("Playlist_RemoveFailBody"));
    }

    private static async void Delete(Collection c)
    {
        if (!await Dialogs.Confirm(Loc.S("Dialog_DeletePlaylistTitle"), Loc.Format("Dialog_DeletePlaylistBodyFormat", c.Title), Loc.S("Btn_Delete"))) return;
        if (!await Library.DeletePlaylistAsync(c.Id)) Toast.Error(Loc.S("Dialog_DeleteFailTitle"), Loc.S("Dialog_DeleteFailBody"));
    }

    // Downloads run as jobs, listed with their progress and a Cancel on the Offline page.
    private static async void Download(Track t)
    {
        var job = await App.Downloads.RunAsync("track", t.Id, t.Name);
        if (job is { State: "canceled" }) Toast.Info(Loc.Format("Download_CanceledFormat", t.Name), "");
        else if (job is { Path.Length: > 0 })
            Toast.Success(Loc.S("Dialog_DownloadDoneTitle"), Loc.Format("Dialog_DownloadDoneBodyFormat", job.Path));
        else Toast.Error(Loc.S("Dialog_DownloadFailTitle"), job is { Error.Length: > 0 } ? job.Error : Loc.S("Dialog_DownloadFailBody"));
    }

    public static async Task DownloadCollection(Collection c)
    {
        var job = await App.Downloads.RunAsync(c.Kind == CollectionKind.Album ? "album" : "playlist", c.Id, c.Title);
        if (job is { State: "canceled" }) Toast.Info(Loc.Format("Download_CanceledFormat", c.Title), "");
        else if (job is { Saved: > 0 })
            Toast.Success(Loc.S("Dialog_DownloadDoneTitle"), Loc.Format("Dialog_DownloadBatchDoneFormat", job.Saved, job.Failed, job.Dir));
        else Toast.Error(Loc.S("Dialog_DownloadFailTitle"), job is { Error.Length: > 0 } ? job.Error : Loc.S("Dialog_DownloadFailBody"));
    }

    public static async void PlayCollection(Collection c)
    {
        var reply = await Library.GetAsync<Reply>(c.Key);
        var tracks = c.TracksOf(reply);
        if (tracks.Count > 0) Player.Play(tracks, 0, c.Listen);
        else if (reply.Error.Length > 0) Toast.Error(Loc.S("Playback_FailTitle"), reply.Error);
    }

    public static async void StartRadio(Track t)
    {
        var mix = await Task.Run(() => DeezerCore.TrackMix(t.Id));
        PlayRadio(Loc.S("Radio_SongHeader"), t.Name, t.ArtistLine, t.ArtworkUrl, mix, new("track_mix_contextual", t.Id));
    }

    // name and picture: the artist's, for the page's header (the first track's cover without one).
    public static async void StartArtistRadio(string artistId, string name = "", string picture = "")
    {
        var mix = await Task.Run(() => DeezerCore.ArtistMix(artistId));
        PlayRadio(Loc.S("Radio_ArtistHeader"), name, "", picture, mix, new("artist_smartradio", artistId));
    }

    // The page is named after its seed under the radio's label, with the seed's cover; the
    // engine's reason when it gave none, as for Flow.
    private static void PlayRadio(string label, string seed, string by, string art, TracksReply mix, ListenContext listen)
    {
        if (!Session.SignedIn) return;
        var tracks = mix.Tracks;
        if (tracks.Count == 0)
        {
            Toast.Error(Loc.S("Dialog_RadioFailTitle"), mix.Error.Length > 0 ? mix.Error : Loc.S("Dialog_RadioFailBody"));
            return;
        }
        CollectionView.Open(PurpleDisc.Collection.Of(seed.Length > 0 ? seed : label, tracks, listen) with
        {
            Label = label,
            Owner = by,
            ArtUrl = art.Length > 0 ? art : tracks[0].ArtworkUrl,
        });
        Player.Play(tracks, 0, listen);
    }

    private static bool s_flowStarting;

    // Flow, or one mood of it, fetched fresh and played from its first track; the engine keeps it
    // going. While it is what plays (any Flow for Flow itself, that mood for a mood), a tap pauses
    // or resumes it.
    public static async void PlayFlow(string mood = "")
    {
        if (!Session.SignedIn || App.Offline.Mode || s_flowStarting) return;
        var listen = mood.Length > 0 ? new ListenContext("dynamic_page_flow_config", mood) : new ListenContext("dynamic_page_user_radio", Session.Account.UserId);
        bool playing = Player.Current is { } cur && Player.ContextOf(cur) is var c && (mood.Length > 0 ? c == listen : c.Type is "dynamic_page_user_radio" or "dynamic_page_flow_config");
        if (playing && Player.State is PlayState.Playing or PlayState.Paused or PlayState.Loading)
        {
            if (Player.State != PlayState.Loading) Player.TogglePlayPause();
            return;
        }
        s_flowStarting = true;
        TracksReply flow;
        try { flow = await Task.Run(() => DeezerCore.Flow(mood)); }
        finally { s_flowStarting = false; }
        if (!Session.SignedIn) return;
        if (flow.Tracks.Count > 0) Player.Play(flow.Tracks, 0, listen);
        else Toast.Error(Loc.S("Dialog_RadioFailTitle"), flow.Error.Length > 0 ? flow.Error : Loc.S("Dialog_RadioFailBody"));
    }
}
