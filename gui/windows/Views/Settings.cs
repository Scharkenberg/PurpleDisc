// Settings, built once. Saved values show at once; values the engine owns fill in on each
// visit. Every change applies and is saved immediately.

using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using CommunityToolkit.WinUI.Controls;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class SettingsView : View
{
    private readonly StackPanel _account = Ui.Stack(0);
    private readonly SettingsCard _accountCard, _qualityCard, _adsCard, _explicitCard, _exclusiveCard, _smartCard;
    private readonly ComboBox _explicit;
    private readonly ToggleSwitch _aiFilter;
    // Lyrics from another source: its title, line and state are the engine's, read in Show.
    private readonly SettingsCard _lyricsOtherCard;
    private readonly ToggleSwitch _lyricsOther = new() { OnContent = "", OffContent = "" };
    private readonly SettingsCard _aiCard;
    private string[] _explicitLevels = [];
    private readonly ComboBox _quality;
    private readonly ToggleSwitch _ads;
    private readonly DeviceSetting _device = new();
    private readonly FolderSetting _folder, _cacheFolder;
    private readonly CacheSetting _cache;
    private readonly RemoteControl _remote = new();
    private readonly AboutSettings _about = new();
    private readonly ScrobbleSettings _scrobble = new();
    private readonly ScrollViewer _scroller;

    public override ScrollViewer? Scroller => _scroller;

    private static Settings S => Session.Settings;

    public SettingsView()
    {
        // Built once; the card shows only while signed in.
        _account.Children.Add(Ui.Stack(Space.S, AccountPanel.Actions(() => { }), AccountPanel.ProfileButton(() => { }), AccountPanel.ManagePlan()));
        _accountCard = Ui.Setting("Account_Title", null, Icons.Person, _account);
        var storage = new StorageGroup();
        _cache = new CacheSetting(storage);
        _cacheFolder = new FolderSetting("Settings_CacheFolder", Icons.Folder, storage, DeezerCore.SetMediaCacheDir, "Settings_CacheFolderConfirm");
        _folder = new FolderSetting("Settings_DownloadFolder", Icons.Folder, storage,
            dir => DeezerCore.SetDownloadDir(dir) ? "" : Loc.S("Error_FolderRefused"));
        _quality = QuickSettings.Quality();
        _qualityCard = Ui.Setting("Settings_AudioQuality", null, Icons.Quality, _quality);
        // The warning follows the quality wherever it is changed.
        QuickSettings.Follow(_qualityCard, ShowQualityWarning);
        // A button, not a clickable card: the toolkit card throws on UIA Invoke.
        var eq = Ui.IconButton(Icons.ChevronRight, "Settings_Equalizer", () => Nav.Push<EqualizerView>());
        var languages = new List<string>();
        foreach (var l in Loc.Languages) languages.Add(l.Tag.Length == 0 ? Loc.S("Settings_LanguageSystem") : l.Native);
        var language = Ui.Combo([.. languages], Math.Max(0, Array.FindIndex(Loc.Languages, l => l.Tag == S.Language)), SetLanguage);
        string[] afterModes = ["results", "none", "radio"];
        var afterSearch = Ui.Combo([Loc.S("Settings_AfterSearchResults"), Loc.S("Settings_AfterSearchNone"), Loc.S("Settings_AfterSearchRadio")],
            Math.Max(0, Array.IndexOf(afterModes, PlaybackOptions.AfterSearch)), i => PlaybackOptions.SetAfterSearch(afterModes[i]));
        QuickSettings.Follow(afterSearch, () => Ui.Quietly(afterSearch, () => afterSearch.SelectedIndex = Math.Max(0, Array.IndexOf(afterModes, PlaybackOptions.AfterSearch))));
        var privateSession = QuickSettings.Private();
        var smart = Ui.Combo(System.Array.ConvertAll(PlaybackOptions.SmartCounts, n => n == 0 ? Loc.S("Common_Off") : Loc.Plural("Tracks", n)),
            System.Math.Max(0, System.Array.IndexOf(PlaybackOptions.SmartCounts, PlaybackOptions.SmartDownloads)), i => PlaybackOptions.SetSmartDownloads(PlaybackOptions.SmartCounts[i]));
        var exclusive = Ui.Switch(PlaybackOptions.Exclusive, "Exclusive_Title", async on =>
        {
            await PlaybackOptions.SetExclusive(on);
            ShowExclusive();
        });
        _exclusiveCard = Ui.Setting("Exclusive_Title", "Exclusive_Desc", Icons.Headphones, exclusive);
        var singleDevice = QuickSettings.Toggle(() => PlaybackOptions.SingleDevice, "Settings_SingleDevice", PlaybackOptions.SetSingleDevice);
        var autoplay = QuickSettings.Toggle(() => PlaybackOptions.Autoplay, "Settings_Autoplay", PlaybackOptions.SetAutoplay);
        _ads = Ui.Switch(false, "Settings_DisableAds", off => Engine.Post(() => DeezerCore.SetAdsDisabled(off)));
        _adsCard = Ui.Setting("Settings_DisableAds", "Settings_DisableAdsDisclaimer", Icons.Warning, _ads);
        _explicit = Ui.Combo([], -1, SetExplicit);
        _explicitCard = Ui.Setting("Settings_Explicit", null, Icons.Warning, _explicit);
        _aiFilter = Ui.Switch(false, "Ai_Filter", SetAIFilter);
        _aiCard = Ui.Setting("Ai_Filter", "Ai_FilterText", Icons.Sparkle, _aiFilter);
        _aiCard.Visibility = Visibility.Collapsed;
        var themes = new[] { "", "light", "dark" };
        var theme = Ui.Combo([Loc.S("Settings_ThemeSystem"), Loc.S("Settings_ThemeLight"), Loc.S("Settings_ThemeDark")],
            Math.Max(0, Array.IndexOf(themes, S.Theme)), i =>
            {
                S.Theme = themes[i];
                Session.SaveSettingsSoon();
                Dialogs.ApplyTheme();
            });
        var page = Ui.Stack(Space.XS,
            _accountCard,
            Ui.Group("Settings_GroupPlayback"),
            _qualityCard,
            _explicitCard,
            _aiCard,
            _device.Root,
            _exclusiveCard,
            Following("Settings_GaplessPlayback", "Settings_GaplessOn", "Settings_GaplessOff", Icons.Play, QuickSettings.Gapless(), () => PlaybackOptions.Gapless),
            Ui.Setting("Settings_Crossfade", null, Icons.Crossfade, QuickSettings.Crossfade()),
            Ui.Setting("Settings_AfterSearch", "Settings_AfterSearchDesc", Icons.Search, afterSearch),
            Ui.Setting("Settings_Autoplay", "Settings_AutoplayDesc", Icons.Play, autoplay),
            // What ReplayGain does, in the engine's words as every app says it.
            Described(Ui.Setting("Settings_VolumeNormalization", null, Icons.Volume, QuickSettings.ReplayGain()), DeezerCore.Text("setReplayGainLine")),
            Ui.Setting("Settings_Equalizer", "Settings_EqualizerDesc", Icons.Equalizer, eq),
            Following("Settings_SingleDevice", "Settings_SingleDeviceOn", "Settings_SingleDeviceOff", Icons.Speakers, singleDevice, () => PlaybackOptions.SingleDevice),
            _lyricsOtherCard = Ui.Compact(new SettingsCard { HeaderIcon = new FontIcon { Glyph = Icons.Lyrics }, Content = _lyricsOther }),
            Ui.Group("Settings_GroupListening"),
            Ui.Setting("Private_Title", "Private_Desc", Icons.Private, privateSession),
            _smartCard = Ui.Setting("Smart_Title", "Smart_Desc", Icons.Offline, smart),
            Ui.Group("Scrobble_Title"),
            _scrobble.Cards[0],
            _scrobble.Cards[1],
            Ui.Group("Settings_GroupApp"),
            Ui.SettingToggle("Settings_BackgroundPlayback", "Settings_TrayOn", "Settings_TrayOff", Icons.Tray, S.CloseToTray, on =>
            {
                S.CloseToTray = on;
                Session.SaveSettingsSoon();
            }),
            Ui.SettingToggle("Settings_SystemAccent", "Settings_SystemAccentOn", "Settings_SystemAccentOff", Icons.Accent, S.SystemAccent, on =>
            {
                S.SystemAccent = on;
                Session.SaveSettingsSoon();
            }),
            Ui.Setting("Settings_Language", null, Icons.Globe, language),
            Ui.Setting("Settings_Theme", null, Icons.Settings, theme),
            _adsCard,
            Ui.Group("Settings_GroupStorage"),
            _cache.SizeCard,
            _cache.AgeCard,
            _cacheFolder.Root,
            _cache.ClearCard,
            _folder.Root,
            Ui.Group("Settings_RemoteControl"),
            _remote.Root,
            Ui.Group("Settings_GroupAbout"));
        foreach (var card in _about.Cards) page.Children.Add(card);
        _scroller = Ui.Page(Size.ContentMax, Ui.PageTitle(Loc.S("Settings_Title")), page);
        _cacheFolder.Applied += _cache.Refresh;
        // The engine goes on with the fetches the move stopped: their progress shows.
        _cacheFolder.Applied += () => _ = App.Offline.LoadAsync();
        storage.Failed += async () => await ShowStorage();
    }

    public override async void Show(object? arg, bool isBack)
    {
        Session.AccountChanged += RenderAccount;
        RenderAccount();
        _about.Show(Session.Update);
        var ct = Ct;
        bool signedIn = Session.SignedIn;
        var keptExplicit = Session.Explicit;
        var st = await Task.Run(() => PageReads.Settings(signedIn, keptExplicit));
        if (ct.IsCancellationRequested) return;
        _device.Set(st.Devices, st.Device);
        _remote.Set(st.Control);
        Ui.Quietly(_ads, () => _ads.IsOn = st.Ads);
        if (signedIn && st.Explicit.Error.Length == 0) Session.Explicit = st.Explicit;
        ShowExplicit(st.Explicit);
        ShowExclusive();
        ShowLyricsOther();
        ShowSmart();
        App.Offline.Progress -= ShowSmart;
        App.Offline.Progress += ShowSmart;
        await Task.WhenAll(_scrobble.RefreshAsync(), ShowStorage()); // at once, not in turn
    }

    public override void Hide()
    {
        Session.AccountChanged -= RenderAccount;
        App.Offline.Progress -= ShowSmart;
    }

    // While the smart pin fetches, its line reads n of N (the offline progress the app follows).
    private void ShowSmart() =>
        _smartCard.Description = App.Offline.Job("liked", "smart") is { } j && j.Done < j.Total
            ? Loc.Format("Smart_ProgressFormat", j.Done, j.Total) : Loc.S("Smart_Desc");

    // Who is signed in: on each visit, and when the account finishes loading while the page shows.
    private void RenderAccount()
    {
        bool signedIn = Session.SignedIn;
        _accountCard.Visibility = Ui.Show(signedIn);
        // One row: the name and plan as the header, the actions beside them.
        _accountCard.Header = AccountPanel.Name;
        _accountCard.Description = AccountPanel.Plan;
        _adsCard.Visibility = Ui.Show(Session.IsFree);
    }

    // Deezer's three levels, offered when the account may change them.
    // Exclusive mode's line says when Windows refused it and the device plays shared.
    private async void ShowExclusive()
    {
        bool shared = await Task.Run(DeezerCore.DZExclusive) == 2;
        _exclusiveCard.Description = Loc.S(shared ? "Exclusive_Shared" : "Exclusive_Desc");
    }

    // Shown once the account's answer came; a refused change flips back.
    private async void LoadAIFilter()
    {
        int on = await Task.Run(DeezerCore.DZAIFilter);
        _aiCard.Visibility = Ui.Show(on >= 0);
        Ui.Quietly(_aiFilter, () => _aiFilter.IsOn = on == 1);
    }

    private async void SetAIFilter(bool on)
    {
        if (await Task.Run(() => DeezerCore.DZSetAIFilter(on ? 1 : 0)) == 1) return;
        Ui.Quietly(_aiFilter, () => _aiFilter.IsOn = !on);
        Toast.Error(Loc.S("Ai_Filter"), Loc.S("Error_Generic"));
    }

    private void ShowExplicit(ExplicitContent e)
    {
        LoadAIFilter();
        _explicitCard.Visibility = Ui.Show(e.CanEdit && e.Available.Count > 0);
        _explicitLevels = [.. e.Available];
        Ui.SetItems(_explicit, Array.ConvertAll(_explicitLevels,
            l => Loc.S(l switch { "explicit_hide" => "Explicit_Hide", "explicit_no_recommendation" => "Explicit_NoRecommendation", _ => "Explicit_Display" })),
            Array.IndexOf(_explicitLevels, e.Level));
    }

    private async void SetExplicit(int i)
    {
        if (i < 0 || i >= _explicitLevels.Length) return;
        string level = _explicitLevels[i];
        if (await Task.Run(() => DeezerCore.DZSetExplicitLevel(level)) == 0)
        {
            // Refused: the level Deezer keeps shows again.
            Ui.Quietly(_explicit, () => _explicit.SelectedIndex = Array.IndexOf(_explicitLevels, Session.Explicit?.Level));
            Toast.Error(Loc.S("Error_Generic"), "");
        }
        else if (Session.Explicit is { } kept) Session.Explicit = kept with { Level = level };
    }

    // The Storage group as the engine has it: on each visit, and after a change failed.
    private async Task ShowStorage()
    {
        var st = await Task.Run(PageReads.Storage);
        _folder.Set(st.Dir);
        _cacheFolder.Set(st.Cache.Dir);
        _cache.Set(st.CacheMb, st.CacheAgeDays, st.Cache);
    }

    private void SetLanguage(int i)
    {
        if (Loc.Languages[i].Tag == S.Language) return;
        S.Language = Loc.Languages[i].Tag;
        Session.SaveSettingsSoon();
        var restart = new Button { Content = Loc.S("Btn_RestartNow") };
        restart.Click += (_, _) => App.Restart();
        Toast.Show(InfoBarSeverity.Informational, Loc.S("Settings_Language"), Loc.S("Settings_LanguageRestart"), restart);
    }

    private void ShowQualityWarning() =>
        _qualityCard.Description = PlaybackOptions.Allowed(PlaybackOptions.Quality) ? null! : Loc.Format("Settings_QualityWarnFormat", Session.Account.Offer);

    // A card whose description follows its switch, wherever the option is changed.
    // Other lyrics source: LRCLIB when Deezer has none. Read off the UI thread; the switch
    // writes only once the reading has set it.
    private async void ShowLyricsOther()
    {
        var (on, title, line) = await Task.Run(() => (DeezerCore.DZLyricsOther() != 0, DeezerCore.Text("lyricsOther"), DeezerCore.Text("lyricsOtherLine")));
        _lyricsOtherCard.Header = title;
        _lyricsOtherCard.Description = line;
        Microsoft.UI.Xaml.Automation.AutomationProperties.SetName(_lyricsOther, title);
        _lyricsOther.Toggled -= OnLyricsOther;
        _lyricsOther.IsOn = on;
        _lyricsOther.Toggled += OnLyricsOther;
    }

    private void OnLyricsOther(object sender, RoutedEventArgs e)
    {
        bool on = _lyricsOther.IsOn;
        Engine.Post(() => DeezerCore.DZSetLyricsOther(on ? 1 : 0));
    }

    private static SettingsCard Described(SettingsCard card, string description)
    {
        card.Description = description;
        return card;
    }

    private static SettingsCard Following(string headerKey, string onKey, string offKey, string glyph, ToggleSwitch sw, Func<bool> on)
    {
        var card = Ui.Setting(headerKey, null, glyph, sw);
        return QuickSettings.Follow(card, () => card.Description = Loc.S(on() ? onKey : offKey));
    }
}
