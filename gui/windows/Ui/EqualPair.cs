// Two elements side by side, each as wide and as high as the larger of them: a pair of buttons
// (Switch account, Sign out) stays equal at any text size and in a panel sized to its content,
// where a grid's star columns would take each its content's width. Given less room than both need,
// each gets half of it and its text wraps.

using System;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using WSize = Windows.Foundation.Size;

namespace PurpleDisc;

internal sealed partial class EqualPair : Panel
{
    public double Spacing { get; set; }

    protected override WSize MeasureOverride(WSize available)
    {
        double cell = double.IsInfinity(available.Width) ? double.PositiveInfinity : Math.Max(0, (available.Width - Spacing) / 2);
        double w = 0, h = 0;
        foreach (var c in Children)
        {
            c.Measure(new WSize(cell, available.Height));
            w = Math.Max(w, c.DesiredSize.Width);
            h = Math.Max(h, c.DesiredSize.Height);
        }
        return new WSize(Children.Count == 0 ? 0 : w * Children.Count + Spacing * (Children.Count - 1), h);
    }

    protected override WSize ArrangeOverride(WSize final)
    {
        int n = Children.Count;
        if (n == 0) return final;
        double cell = Math.Max(0, (final.Width - Spacing * (n - 1)) / n);
        for (int i = 0; i < n; i++) Children[i].Arrange(new Windows.Foundation.Rect(i * (cell + Spacing), 0, cell, final.Height));
        return final;
    }
}