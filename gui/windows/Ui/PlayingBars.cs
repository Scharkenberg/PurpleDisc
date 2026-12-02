// The playing row's mark: three accent bars that bounce for a few beats when the track starts or
// resumes with the window shown and the bars in the tree, then rest; at rest at once otherwise
// (paused, hidden or minimized, a recycled or unloaded row, the system's animation effects off).

using System.Collections.Generic;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.UI.Xaml.Media;
using Microsoft.UI.Xaml.Shapes;

namespace PurpleDisc;

internal sealed partial class PlayingBars : StackPanel
{
    private readonly List<FrameworkElement> _bars = new();
    // Null until the first Follow lays the bars at rest or sets them going.
    private bool? _running;

    public PlayingBars()
    {
        Orientation = Orientation.Horizontal;
        Spacing = Size.BarGap;
        Height = Size.BarHeight;
        VerticalAlignment = VerticalAlignment.Center;
        HorizontalAlignment = HorizontalAlignment.Center;
        var accent = new SolidColorBrush((Windows.UI.Color)Application.Current.Resources["SystemAccentColor"]);
        for (int i = 0; i < 3; i++)
        {
            var bar = new Rectangle { Width = Size.BarWidth, Height = Size.BarHeight, Fill = accent, RadiusX = 1, RadiusY = 1, VerticalAlignment = VerticalAlignment.Bottom };
            _bars.Add(bar);
            Children.Add(bar);
        }
        Loaded += (_, _) =>
        {
            _loaded = true;
            App.Player.StateChanged += Follow;
            App.Player.VisibleChanged += Follow;
            Follow();
        };
        Unloaded += (_, _) =>
        {
            _loaded = false;
            App.Player.StateChanged -= Follow;
            App.Player.VisibleChanged -= Follow;
            Follow();
        };
        RegisterPropertyChangedCallback(VisibilityProperty, (_, _) => Follow());
    }

    private bool _loaded;

    private void Follow()
    {
        bool running = _loaded && Visibility == Visibility.Visible && App.Player.Visible && App.Player.State == PlayState.Playing;
        if (running == _running) return;
        _running = running;
        Motion.Bars(_bars, running);
    }
}
