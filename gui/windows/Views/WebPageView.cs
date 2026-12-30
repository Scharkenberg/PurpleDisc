// Deezer's own web pages in WebView2, in their web mode, as Deezer shows them on a computer: the
// music quizzes and Playlist with AI (WebPage). Each sits inside the engine's frame page (DZWebFrameJSON), which gives the page the bridge its close
// button, links and likes need. The session reaches it as Deezer's arl cookie. A Deezer item it
// links to opens here; any other link opens in the browser. Playback pauses while a quiz shows
// and resumes after.

using System;
using System.IO;
using System.Threading.Tasks;
using Microsoft.UI.Xaml;
using Microsoft.UI.Xaml.Controls;
using Microsoft.Web.WebView2.Core;

namespace PurpleDisc;

internal sealed record WebPage(string Kind, string Id);

internal sealed class WebPageView : View
{
    private readonly Grid _host = new();
    private readonly StateView _state;
    private WebView2? _web;

    public override FrameworkElement Root => _state.Root;

    public WebPageView() => _state = new StateView(_host, SkeletonShape.Page);

    // kind "quiz" (id a playlist or "") or "aiplaylist".
    public static void Open(string kind, string id) => App.Navigator.Push<WebPageView>(new WebPage(kind, id));

    private WebPage _page = new("quiz", "");
    private bool _paused;

    public override async void Show(object? arg, bool isBack)
    {
        if (arg is WebPage page) _page = page;
        var ct = Ct;
        _state.ShowLoading();
        string lang = Loc.Culture.Name;
        bool dark = _host.ActualTheme == ElementTheme.Dark;
        string arl = Session.SignedInArl;
        var (kind, id) = _page;
        var reply = await Task.Run(() => DeezerCore.WebFrameFor(kind, id, lang, dark));
        string frame = reply.Page, url = reply.At;
        await Session.WebProfileReady;
        if (ct.IsCancellationRequested) return;
        if (frame.Length == 0)
        {
            _state.ShowEmpty(Icons.Recap, Loc.S("Web_None"));
            return;
        }
        _paused = kind != "aiplaylist";
        if (_paused) Engine.Post(DeezerCore.DZRecapOpened);
        string host = new Uri(url).Host;
        _web = new WebView2();
        _web.CoreWebView2Initialized += (s, e) =>
        {
            if (e.Exception != null)
            {
                AppLog.Write("WebView2 init failed: " + e.Exception);
                _state.ShowEmpty(Icons.Error, Loc.S("Login_WebView2Missing"));
                return;
            }
            var core = s.CoreWebView2;
            if (arl.Length > 0)
            {
                var cookie = core.CookieManager.CreateCookie("arl", arl, ".deezer.com", "/");
                cookie.IsSecure = true;
                cookie.IsHttpOnly = true;
                core.CookieManager.AddOrUpdateCookie(cookie);
            }
            PageTrackers.Attach(core);
            // The frame page, served at its address on the page's host.
            core.AddWebResourceRequestedFilter(url, CoreWebView2WebResourceContext.Document);
            core.WebResourceRequested += (_, a) =>
            {
                if (a.Request.Uri != url) return;
                var page = new MemoryStream(System.Text.Encoding.UTF8.GetBytes(frame));
                a.Response = core.Environment.CreateWebResourceResponse(page.AsRandomAccessStream(), 200, "OK", "Content-Type: text/html; charset=utf-8");
            };
            // The page stays on its own host; what it links to opens in the app or the browser,
            // and what it asks through the frame (close, open, like) is done here.
            core.NewWindowRequested += (_, a) => { a.Handled = true; OpenLink(a.Uri); };
            core.NavigationStarting += (_, a) =>
            {
                if (Uri.TryCreate(a.Uri, UriKind.Absolute, out var u) && u.Host == host) return;
                a.Cancel = true;
                string action = DeezerCore.RecapAction(a.Uri);
                string link = action.Contains(' ') ? action[(action.IndexOf(' ') + 1)..] : "";
                if (action == "close") App.Navigator.Back();
                else if (action.StartsWith("like ")) Engine.Post(() => DeezerCore.DZFavoriteLink(link));
                else OpenLink(action.StartsWith("open ") ? link : a.Uri);
            };
            // A page that does not load: its message and Retry.
            core.NavigationCompleted += (_, a) =>
            {
                if (!a.IsSuccess && a.WebErrorStatus != CoreWebView2WebErrorStatus.OperationCanceled)
                    _state.ShowError(Loc.S("Recap_Failed"), () => { _state.ShowContent(); core.Navigate(url); });
            };
            core.Navigate(url);
            _state.ShowContent();
        };
        _host.Children.Add(_web);
        _ = _web.EnsureCoreWebView2Async();
    }

    public override void Hide()
    {
        if (_web == null) return;
        _host.Children.Remove(_web);
        _web.Close();
        _web = null;
        if (_paused) Engine.Post(DeezerCore.DZRecapClosed);
        _paused = false;
    }

    public override bool SameArg(object? shown, object? arg) => Equals(shown, arg);

    // A Deezer album, artist, playlist, podcast or track opens in the app; anything else in the browser.
    internal static async void OpenLink(string link)
    {
        string item = await Task.Run(() => DeezerCore.ParseLink(link));
        string type = item.Split(':')[0] switch
        {
            "track" => "Track",
            "album" => "Album",
            "artist" => "Artist",
            "playlist" => "Playlist",
            "podcast" => "Podcast",
            _ => "",
        };
        if (type.Length > 0) SearchView.OpenItem(new SearchItem { Type = type, Id = item[(item.IndexOf(':') + 1)..] });
        else if (Uri.TryCreate(link, UriKind.Absolute, out var u) && u.Scheme == Uri.UriSchemeHttps) await Windows.System.Launcher.LaunchUriAsync(u);
    }
}
