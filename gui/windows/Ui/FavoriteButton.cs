// The heart of an album, artist, playlist or podcast page: whether it is among the account's
// favorites, from the app's one favorites set (Library), toggled there. Until the set is read it
// shows off and disabled, and follows the set when it arrives. A refusal puts it back.

using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Controls.Primitives;

namespace PurpleDisc;

internal sealed class FavoriteButton
{
    private string _kind = "", _id = "";

    public ToggleButton Root { get; }

    public FavoriteButton()
    {
        Root = Ui.IconToggle(Icons.Heart, "Menu_AddFavorite", Set);
        Root.Loaded += (_, _) => App.Library.Changed += OnLibraryChanged;
        Root.Unloaded += (_, _) => App.Library.Changed -= OnLibraryChanged;
    }

    private void OnLibraryChanged(string _)
    {
        if (_kind.Length > 0) Bind(_kind, _id);
    }

    // kind "album", "artist", "playlist" or "podcast"; "" hides it (nothing to keep). In offline mode
    // it shows the kept state, disabled, as the menus do.
    public void Bind(string kind, string id)
    {
        _kind = kind;
        _id = id;
        Root.Visibility = Ui.Show(_kind.Length > 0);
        Root.IsEnabled = true;
        if (_kind.Length == 0) return;
        if (App.Offline.Mode)
        {
            Show(App.Library.IsFavorite(kind, id) ?? false);
            Root.IsEnabled = false;
            return;
        }
        bool? kept = App.Library.IsFavorite(kind, id);
        Show(kept == true);
        // Not clickable until the set says: a click would turn it the wrong way.
        Root.IsEnabled = kept.HasValue;
    }

    private void Show(bool on)
    {
        Ui.Quietly(Root, () => Root.IsChecked = on);
        ((FontIcon)Root.Content).Glyph = on ? Icons.HeartFill : Icons.Heart;
        Ui.Name(Root, Loc.S(on ? "Menu_RemoveFavorite" : "Menu_AddFavorite"));
    }

    private async void Set(bool on)
    {
        string kind = _kind, id = _id;
        if (on) Motion.Like(Root);
        Show(on);
        Root.IsEnabled = false;
        bool ok = await App.Library.SetFavoriteAsync(kind, id, on);
        if (kind != _kind || id != _id) return;
        Root.IsEnabled = true;
        if (ok) return;
        Show(!on);
        Toast.Error(Loc.S("Like_FailTitle"), Loc.S("Like_FailBody"));
    }
}
