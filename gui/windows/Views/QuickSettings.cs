// The playback preferences shown both on the Settings page and in the account flyout. Each
// control follows PlaybackOptions while it is on screen, so a change in one place shows in the other.

using System;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;

namespace PurpleDisc;

internal static class QuickSettings
{
    public static ComboBox Quality()
    {
        var c = Ui.Combo([], -1, PlaybackOptions.SetQuality);
        foreach (var key in new[] { "Quality_Normal", "Quality_High", "Quality_HiFi" }) c.Items.Add(new ComboBoxItem { Content = Loc.S(key) });
        return Follow(c, () =>
        {
            // Tiers the plan cannot play are disabled.
            for (int i = 0; i < c.Items.Count; i++) ((ComboBoxItem)c.Items[i]).IsEnabled = PlaybackOptions.Allowed(i);
            Ui.Quietly(c, () => c.SelectedIndex = PlaybackOptions.Quality);
        });
    }

    public static ComboBox Crossfade()
    {
        var c = Ui.Combo(PlaybackOptions.CrossfadeNames, PlaybackOptions.CrossfadeIndex, PlaybackOptions.SetCrossfade);
        return Follow(c, () => Ui.Quietly(c, () => c.SelectedIndex = PlaybackOptions.CrossfadeIndex));
    }

    public static ToggleSwitch ReplayGain() => Toggle(() => PlaybackOptions.ReplayGain, "Settings_VolumeNormalization", PlaybackOptions.SetReplayGain);

    public static ToggleSwitch Gapless() => Toggle(() => PlaybackOptions.Gapless, "Settings_GaplessPlayback", PlaybackOptions.SetGapless);

    public static ToggleSwitch Private() => Toggle(() => PlaybackOptions.Private, "Private_Title", PlaybackOptions.SetPrivate);

    // A switch for one option: it sets it, and shows it as it is wherever it was changed.
    public static ToggleSwitch Toggle(Func<bool> on, string nameKey, Action<bool> set)
    {
        var sw = Ui.Switch(on(), nameKey, set);
        return Follow(sw, () => Ui.Quietly(sw, () => sw.IsOn = on()));
    }

    // Syncs `e` now and on every change while it is loaded.
    public static T Follow<T>(T e, Action sync) where T : FrameworkElement
    {
        Action handler = sync;
        e.Loaded += (_, _) =>
        {
            sync();
            PlaybackOptions.Changed -= handler;
            PlaybackOptions.Changed += handler;
        };
        e.Unloaded += (_, _) => PlaybackOptions.Changed -= handler;
        sync();
        return e;
    }
}
