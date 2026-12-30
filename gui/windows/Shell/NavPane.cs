// The navigation pane: its items in the app's language (the framework's own Settings item too),
// each label ending in "…" with its full text in a tooltip when it does not fit, and the pane as
// wide as its widest label (up to Size.PaneMax) unless the user dragged it (PaneGrip).

using System;
using System.Linq;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal sealed class NavPane
{
    public readonly NavigationView View;
    public readonly NavigationViewItem Home, Liked, Playlists, Recent, Offline, Flow, Charts, Radio, Stories, Groups;
    private readonly string[] _labels;

    public NavPane(Navigator navigator)
    {
        Home = Item("Nav_Home", Icons.Home, () => navigator.Go<HomeView>());
        Liked = Item("Nav_LikedSongs", Icons.Heart, () => navigator.Go<CollectionView>(Collection.Liked));
        Playlists = Item("Nav_Favorites", Icons.Playlists, () => navigator.Go<PlaylistsView>());
        Recent = Item("Nav_Recent", Icons.Recent, () => navigator.Go<RecentView>());
        Offline = Item("Nav_Offline", Icons.Offline, () => navigator.Go<OfflineView>());
        // Flow plays where the user is: an action, never the selected item.
        Flow = Item("Nav_Flow", Icons.Flow, () => Menus.PlayFlow());
        Flow.SelectsOnInvoked = false;
        Charts = Item("Nav_Charts", Icons.Charts, () => navigator.Go<ChartsView>());
        Radio = Item("Nav_Radio", Icons.Radio, () => navigator.Go<RadioView>());
        // My Deezer Year and Month are one item (the page lists the year, then the months); the
        // notification center is the title bar's bell.
        Stories = Item("Recap_Stories", Icons.Recap, () => navigator.Go<MonthsView>());
        Groups = Item("Together_Title", Icons.People, () => navigator.Go<GroupsView>());
        View = new NavigationView
        {
            PaneDisplayMode = NavigationViewPaneDisplayMode.Auto,
            IsBackButtonVisible = NavigationViewBackButtonVisible.Collapsed,
            IsPaneToggleButtonVisible = false,
            IsSettingsVisible = true,
            AlwaysShowHeader = false,
            CompactPaneLength = Size.Rail,
        };
        // A header's template shows its content as text: a string, not a TextBlock.
        var library = new NavigationViewItemHeader { Content = Loc.S("Nav_GroupLibrary") };
        var discover = new NavigationViewItemHeader { Content = Loc.S("Nav_GroupDiscover") };
        foreach (var item in new object[] { Home, library, Liked, Playlists, Recent, Offline, Stories, discover, Flow, Charts, Radio, Groups })
            View.MenuItems.Add(item);
        _labels = ["Nav_Home", "Nav_LikedSongs", "Nav_Favorites", "Nav_Recent", "Nav_Offline", "Recap_Stories", "Nav_Flow", "Nav_Charts", "Nav_Radio", "Together_Title", "Nav_Settings", "Nav_GroupLibrary", "Nav_GroupDiscover"];
        View.OpenPaneLength = Fitted = FittedWidth();
        // The framework's Settings item brings the system's language: it takes the catalog's.
        View.Loaded += (_, _) =>
        {
            if (View.SettingsItem is NavigationViewItem settings && settings.Content is not TextBlock)
            {
                settings.Content = Label(Loc.S("Nav_Settings"));
            }
            Tooltips();
        };
        View.PaneOpened += (_, _) => Tooltips();
        View.PaneClosed += (_, _) => Tooltips();
        View.DisplayModeChanged += (_, _) => Tooltips();
    }

    // The items' tooltips while the pane shows icons only, as the framework gives a text item; an
    // open pane's labels show their own when cut (Ui.TrimTip).
    private void Tooltips()
    {
        bool icons = !View.IsPaneOpen;
        foreach (var item in View.MenuItems.OfType<NavigationViewItem>().Append(View.SettingsItem as NavigationViewItem))
            if (item?.Content is TextBlock t) ToolTipService.SetToolTip(item, icons ? t.Text : null);
    }

    // The width that shows the longest label in full: the text and the item's own chrome (icon
    // column and paddings, Size.PaneChrome), between the default and Size.PaneMax. Measured once,
    // at build: Fitted.
    public double Fitted { get; }

    private double FittedWidth()
    {
        double widest = _labels.Max(k => Ui.TextWidth(Loc.S(k), TextKind.Body));
        return Math.Clamp(Math.Ceiling(widest + Size.PaneChrome), Size.Pane, Size.PaneMax);
    }

    private static NavigationViewItem Item(string key, string glyph, Action go) =>
        new() { Content = Label(Loc.S(key)), Icon = Ui.Icon(glyph), Tag = go };

    // A pane label: one line, "…" and its full text in a tooltip when it does not fit.
    private static TextBlock Label(string text) =>
        Ui.TrimTip(new TextBlock { Text = text, TextTrimming = TextTrimming.CharacterEllipsis, TextWrapping = TextWrapping.NoWrap });
}
