// Keeps Deezer's pages in the app (sign-in, recap, the embedded pages) from reaching advertising,
// analytics, A/B testing and survey services. The engine decides (DZTrackerBlocked), the same
// rule on every app; a page the user goes to is never stopped. WebView2 hands over only the
// requests the engine's filters name (its tracker hosts), not every image and script a page loads.

using Microsoft.Web.WebView2.Core;

namespace PurpleDisc;

internal static class PageTrackers
{
    private static string[]? _filters;

    public static void Attach(CoreWebView2 core)
    {
        foreach (var f in _filters ??= DeezerCore.TrackerFilters())
            core.AddWebResourceRequestedFilter(f, CoreWebView2WebResourceContext.All);
        core.WebResourceRequested += (_, a) =>
        {
            // A document is a navigation (the page or a frame): left alone, as Android does.
            if (a.ResourceContext == CoreWebView2WebResourceContext.Document || a.Response != null) return;
            if (DeezerCore.DZTrackerBlocked(a.Request.Uri, 0) == 1)
                a.Response = core.Environment.CreateWebResourceResponse(null, 204, "No Content", "");
        };
    }
}
