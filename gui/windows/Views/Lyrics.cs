// Lyrics of the playing track. Synced lines follow playback and seek on click or Enter (each line
// is a tab stop); scrolling by hand pauses the follow for a few seconds. Where Deezer has a
// translation, a switch shows it under each line. Lyrics from LRCLIB (the engine's second source)
// say so under them. No lyrics for the track and none in the offer are quiet states.

using System;
using System.Collections.Generic;
using System.Linq;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Automation;
using Microsoft.UI.Xaml.Automation.Peers;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;

namespace PurpleDisc;

internal sealed class LyricsView : View
{
    private readonly Art _art = new(ArtShape.Small, Size.RowArt);
    private readonly TextBlock _title = Ui.Text("", TextKind.Strong);
    private readonly TextBlock _artist = Ui.Text("", TextKind.SecondaryCaption);
    private readonly TextBlock _source = Ui.Text("", TextKind.SecondaryCaption, wrap: true);
    internal readonly StackPanel _lines = Ui.Stack(Space.M);
    internal readonly ScrollViewer _scroller;
    private readonly StateView _state;
    private readonly List<TextBlock> _blocks = new(), _translations = new();
    // Each synced line's spelling in Latin letters, null for a line in them already.
    private readonly List<TextBlock?> _latins = new();
    private readonly ToggleSwitch _translate;
    private Lyrics _lyrics = new();
    private string _shownId = ""; // the track whose lyrics are on screen, "" while none are
    private int _active = -1;
    private long _userScrollTick;

    public override FrameworkElement Root => _state.Root;
    public override ScrollViewer? Scroller => _scroller;

    public LyricsView()
    {
        _translate = Ui.Switch(false, "Lyrics_Translation", on =>
        {
            foreach (var t in _translations) t.Visibility = Ui.Show(on && t.Text.Length > 0);
        });
        _translate.OnContent = Loc.S("Lyrics_Translation");
        _translate.OffContent = Loc.S("Lyrics_Translation");
        var header = Ui.Grid("auto * auto", Space.M, _art.Root, Ui.Stack(0, _title, _artist), _translate);
        header.Margin = Pad.Header;
        _scroller = Ui.Page(Size.ReadingMax, header, _lines, _source);
        void User() => _userScrollTick = Environment.TickCount64;
        foreach (var e in new[] { UIElement.PointerWheelChangedEvent, UIElement.PointerPressedEvent })
            _scroller.AddHandler(e, new PointerEventHandler((_, _) => User()), true);
        _scroller.AddHandler(UIElement.KeyDownEvent, new KeyEventHandler((_, _) => User()), true);
        _scroller.DirectManipulationStarted += (_, _) => User();
        _state = new StateView(_scroller, SkeletonShape.Rows);
    }

    public override void Show(object? arg, bool isBack)
    {
        Player.TrackChanged += OnTrack;
        Player.PositionChanged += OnPosition;
        OnTrack();
    }

    public override void Hide()
    {
        Player.TrackChanged -= OnTrack;
        Player.PositionChanged -= OnPosition;
    }

    private async void OnTrack()
    {
        var t = Player.Current;
        _title.Text = t?.Name ?? "";
        _artist.Text = t?.ArtistLine ?? "";
        _art.Set(t?.ArtworkUrl ?? "");
        string id = t?.Id ?? "";
        if (id.Length > 0 && id == _shownId) return;
        _shownId = "";
        // Episode ids are another namespace, and episodes have no lyrics.
        if (t == null || id.Length == 0 || (t.IsEpisode && !Player.IsCasting))
        {
            _state.ShowEmpty(Icons.Lyrics, Loc.S(id.Length == 0 ? "Lyrics_PlayPrompt" : "Lyrics_None"));
            return;
        }
        // Null when the view was left meanwhile: the next visit loads again.
        if (await LoadAsync<Lyrics>(Library.Key("lyrics", id), _state) is not { } ly || Player.Current?.Id != id) return;
        if (ly.Kind == "offer")
        {
            // The offer has none: the engine's sentence, and the other source when it is off.
            string text = DeezerCore.RefusalText("offer");
            if (DeezerCore.DZLyricsOther() == 0) text += "\n" + DeezerCore.Text("lyricsOfferHint");
            _state.ShowEmpty(Icons.Lyrics, text);
            return;
        }
        if (ly.Error.Length > 0)
        {
            _state.ShowFailed(ly, OnTrack);
            return;
        }
        Render(ly);
        _shownId = id;
    }

    private void Render(Lyrics lyrics)
    {
        _lyrics = lyrics;
        _lines.Children.Clear();
        _blocks.Clear();
        _translations.Clear();
        _latins.Clear();
        _active = -1;
        _userScrollTick = 0;
        _translate.Visibility = Ui.Show(_lyrics.IsSynced && _lyrics.Synced.Any(l => l.Translated.Length > 0));
        _source.Text = _lyrics.Source == "lrclib" ? DeezerCore.Text("lyricsSource") : "";
        _source.Visibility = Ui.Show(_source.Text.Length > 0);
        if (_lyrics.IsSynced && _lyrics.Synced.Count > 0)
        {
            foreach (var l in _lyrics.Synced)
            {
                var tb = Ui.Text(l.Text.Length == 0 ? Icons.NoteText : l.Text, TextKind.Body, wrap: true);
                tb.Style = Ui.Styles.LyricsLineInactive;
                var translated = Ui.Text(l.Translated, TextKind.SecondaryBody, wrap: true);
                translated.Visibility = Ui.Show(_translate.IsOn && l.Translated.Length > 0);
                long at = l.TimeMs;
                // The line in Latin letters under it, smaller, when it is in another script.
                TextBlock? latin = null;
                if (l.Latin.Length > 0)
                {
                    latin = Ui.Text(l.Latin, TextKind.Body, wrap: true);
                    latin.Style = Ui.Styles.LyricsLatinInactive;
                }
                // A tab stop: Enter or Space seeks there, as a click does.
                var line = new ContentControl { Content = latin is null ? Ui.Stack(0, tb, translated) : Ui.Stack(0, tb, latin, translated), IsTabStop = true, UseSystemFocusVisuals = true, HorizontalContentAlignment = HorizontalAlignment.Stretch };
                AutomationProperties.SetName(line, l.Text);
                line.Tapped += (_, _) => Seek(at);
                line.KeyDown += (_, e) =>
                {
                    if (e.Key is not (Windows.System.VirtualKey.Enter or Windows.System.VirtualKey.Space)) return;
                    e.Handled = true;
                    Seek(at);
                };
                _lines.Children.Add(line);
                _blocks.Add(tb);
                _translations.Add(translated);
                _latins.Add(latin);
            }
            OnPosition();
        }
        else if (_lyrics.Plain.Length > 0)
        {
            if (_lyrics.PlainLatin.Count > 0)
            {
                // Line by line, each one in another script followed by its Latin spelling.
                var text = _lyrics.Plain.Split('\n');
                for (int i = 0; i < text.Length; i++)
                {
                    var row = Ui.Text(text[i], TextKind.Body, wrap: true);
                    row.Style = Ui.Styles.LyricsPlain;
                    _lines.Children.Add(row);
                    if (i < _lyrics.PlainLatin.Count && _lyrics.PlainLatin[i].Length > 0)
                    {
                        var latin = Ui.Text(_lyrics.PlainLatin[i], TextKind.Body, wrap: true);
                        latin.Style = Ui.Styles.LyricsPlainLatin;
                        _lines.Children.Add(latin);
                    }
                }
            }
            else
            {
                var tb = Ui.Text(_lyrics.Plain, TextKind.Body, wrap: true);
                tb.Style = Ui.Styles.LyricsPlain;
                _lines.Children.Add(tb);
            }
        }
        else
        {
            _state.ShowEmpty(Icons.Lyrics, DeezerCore.Text("lyricsNone"));
            return;
        }
        _state.ShowContent();
        _scroller.ChangeView(null, 0, null, disableAnimation: true);
    }

    private void Seek(long ms)
    {
        _userScrollTick = 0;
        Player.Seek(ms);
    }

    // The last line that has started, by binary search.
    private void OnPosition()
    {
        if (_blocks.Count == 0) return;
        long pos = Player.PositionMs;
        int lo = 0, hi = _lyrics.Synced.Count - 1, active = -1;
        while (lo <= hi)
        {
            int mid = (lo + hi) / 2;
            if (_lyrics.Synced[mid].TimeMs <= pos)
            {
                active = mid;
                lo = mid + 1;
            }
            else hi = mid - 1;
        }
        if (active == _active) return;
        if (_active >= 0)
        {
            _blocks[_active].Style = Ui.Styles.LyricsLineInactive;
            if (_latins[_active] is { } was) was.Style = Ui.Styles.LyricsLatinInactive;
        }
        _active = active;
        if (active < 0) return;
        var line = _blocks[active];
        line.Style = Ui.Styles.LyricsLine;
        if (_latins[active] is { } latinNow) latinNow.Style = Ui.Styles.LyricsLatin;
        AutomationProperties.SetLiveSetting(line, AutomationLiveSetting.Polite);
        FrameworkElementAutomationPeer.FromElement(line)?.RaiseAutomationEvent(AutomationEvents.LiveRegionChanged);
        if (Environment.TickCount64 - _userScrollTick < Timing.LyricsFollowPauseMs) return;
        var at = ((FrameworkElement)_lines.Children[active]).TransformToVisual(_lines).TransformPoint(new Windows.Foundation.Point(0, 0));
        double header = _lines.ActualOffset.Y;
        _scroller.ChangeView(null, Math.Max(0, header + at.Y - _scroller.ViewportHeight * Size.LyricsLineAt), null);
    }
}
