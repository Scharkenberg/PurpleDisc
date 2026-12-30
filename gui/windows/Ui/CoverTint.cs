// A cover's color washed behind a page's header and the player bar: the engine reads the
// dominant color and how much of it may lie over the window's surface while the text on it
// keeps a contrast of 4.5:1 (DZCoverWash); here it fades in. High contrast keeps no wash.

using System;
using System.Globalization;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Media.Animation;
using Windows.UI;

namespace PurpleDisc;

internal static class CoverTint
{
    // The url each brush was last asked to show, so a slow earlier read does not paint over it.
    private static readonly System.Runtime.CompilerServices.ConditionalWeakTable<LinearGradientBrush, string> s_wanted = new();

    // A brush of one element's own, clear until painted: downwards for a header, from the start
    // side for the player bar. Made here, not taken from App.xaml: a XAML brush comes back from
    // Background under Native AOT as a type that does not cast to LinearGradientBrush.
    public static LinearGradientBrush NewBrush(bool vertical) => new()
    {
        StartPoint = new(0, 0),
        EndPoint = vertical ? new(0, 1) : new(1, 0),
        GradientStops =
        {
            new GradientStop { Offset = 0, Color = Microsoft.UI.Colors.Transparent },
            new GradientStop { Offset = vertical ? 1 : WashOn.BarFadeEnd, Color = Microsoft.UI.Colors.Transparent },
        },
    };

    // Paints the first stop of [brush] with url's color for [on]'s theme; "" clears it.
    public static async Task Paint(LinearGradientBrush brush, string url, FrameworkElement on)
    {
        s_wanted.AddOrUpdate(brush, url);
        var wash = new Wash();
        if (url.Length > 0 && !Ui.HighContrast)
        {
            // Not read from the theme dictionaries: under Native AOT their entries do not cast back.
            bool light = on.ActualTheme == ElementTheme.Light;
            string surface = light ? WashOn.LightSurface : WashOn.DarkSurface, text = light ? WashOn.LightText : WashOn.DarkText;
            wash = await Task.Run(() => PageReads.CoverWash(url, surface, text));
            if (!s_wanted.TryGetValue(brush, out var now) || now != url) return; // a newer cover asked meanwhile
        }
        Apply(brush, wash);
    }

    // Fades the first stop of [brush] to [wash]; an empty color clears it.
    internal static void Apply(LinearGradientBrush brush, Wash wash)
    {
        Color target = Parse(wash.Color) is { } tint ? tint with { A = (byte)Math.Round(wash.Alpha * 255) } : Microsoft.UI.Colors.Transparent;
        var stop = brush.GradientStops[0];
        if (stop.Color == target) return;
        var fade = new ColorAnimation { To = target, Duration = TimeSpan.FromMilliseconds(Timing.WashFadeMs), EnableDependentAnimation = true };
        Storyboard.SetTarget(fade, stop);
        Storyboard.SetTargetProperty(fade, "Color");
        var board = new Storyboard { Children = { fade } };
        board.Completed += (_, _) => stop.Color = target;
        board.Begin();
    }

    private static Color? Parse(string hex) =>
        hex.Length == 7 && hex[0] == '#' && uint.TryParse(hex.AsSpan(1), NumberStyles.HexNumber, null, out uint v)
            ? Color.FromArgb(255, (byte)(v >> 16), (byte)(v >> 8), (byte)v)
            : null;
}
