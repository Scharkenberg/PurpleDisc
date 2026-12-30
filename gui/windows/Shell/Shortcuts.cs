// Window-wide keys: Ctrl+F a list's filter (else search), Ctrl+E search, Alt+Left and XButton1 back, Ctrl+arrows for
// the transport and volume, Ctrl+L like, Ctrl+Shift+L lyrics, Space play/pause.

using System;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Input;
using Windows.System;

namespace PurpleDisc;

internal static class Shortcuts
{
    private static Player Player => App.Player;

    // The keys as the controls that do the same show them.
    public const string LikeKeys = "Ctrl+L", LyricsKeys = "Ctrl+Shift+L";

    public static void Attach(Grid root, Navigator nav, Func<bool> focusSearch)
    {
        bool TextInputFocused() =>
            FocusManager.GetFocusedElement(root.XamlRoot) is TextBox or PasswordBox or AutoSuggestBox or RichEditBox or NumberBox or WebView2;
        void Key(VirtualKey key, VirtualKeyModifiers mods, Func<bool> act)
        {
            var a = new KeyboardAccelerator { Key = key, Modifiers = mods };
            // The web sign-in page keeps the keyboard.
            a.Invoked += (_, args) => args.Handled = !nav.IsCurrent<WebSignInView>() && act();
            root.KeyboardAccelerators.Add(a);
        }
        bool Transport(Action act)
        {
            if (!App.Session.SignedIn || TextInputFocused()) return false;
            act();
            return true;
        }
        root.KeyboardAcceleratorPlacementMode = KeyboardAcceleratorPlacementMode.Hidden;
        Key(VirtualKey.F, VirtualKeyModifiers.Control, () => nav.Current?.FocusFilter() == true || focusSearch());
        Key(VirtualKey.E, VirtualKeyModifiers.Control, focusSearch);
        Key(VirtualKey.Left, VirtualKeyModifiers.Menu, nav.Back);
        Key(VirtualKey.Right, VirtualKeyModifiers.Control, () => Transport(Player.Next));
        Key(VirtualKey.Left, VirtualKeyModifiers.Control, () => Transport(Player.Prev));
        Key(VirtualKey.Up, VirtualKeyModifiers.Control, () => Transport(() => Player.SetVolume(Math.Min(1, Player.Volume + Steps.Volume / 100))));
        Key(VirtualKey.Down, VirtualKeyModifiers.Control, () => Transport(() => Player.SetVolume(Math.Max(0, Player.Volume - Steps.Volume / 100))));
        // The keys every app with a keyboard uses: Ctrl+L likes the playing track, Ctrl+Shift+L its lyrics.
        Key(VirtualKey.L, VirtualKeyModifiers.Control, () => Transport(() =>
        {
            if (Player.Current is { IsEpisode: false } t) Player.Like(t, !Player.IsLiked(t.Id));
        }));
        Key(VirtualKey.L, VirtualKeyModifiers.Control | VirtualKeyModifiers.Shift, () => Transport(() =>
        {
            // A station has no lyrics: the engine's refusal, in the engine's one line.
            if (Player.RefusalText("lyrics") is { Length: > 0 } why)
                Toast.Show(InfoBarSeverity.Informational, why, "");
            else if (!nav.IsCurrent<LyricsView>()) nav.Push<LyricsView>();
        }));
        // Ctrl+Shift+P: the private session on or off.
        Key(VirtualKey.P, VirtualKeyModifiers.Control | VirtualKeyModifiers.Shift, () => Transport(() => PlaybackOptions.SetPrivate(!PlaybackOptions.Private)));
        // Buttons and list items handle Space first; text inputs do not mark it handled.
        root.KeyDown += (_, e) =>
        {
            if (e.Key != VirtualKey.Space || e.Handled || !App.Session.SignedIn || TextInputFocused()) return;
            e.Handled = true;
            Player.TogglePlayPause();
        };
        root.AddHandler(UIElement.PointerPressedEvent, new PointerEventHandler((_, e) =>
        {
            if (e.GetCurrentPoint(root).Properties.IsXButton1Pressed) e.Handled = nav.Back();
        }), true);
    }
}
