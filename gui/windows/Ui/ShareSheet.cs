// Windows' Share sheet for an item's deezer.com link, owned by the main window
// (IDataTransferManagerInterop, as a desktop app has no CoreWindow).

using System;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;
using Windows.ApplicationModel.DataTransfer;

namespace PurpleDisc;

internal static partial class ShareSheet
{
    private static readonly Guid IID_Interop = new("3A3DCD6C-3EAB-43DC-BCDE-45671CE800C8");
    private static readonly Guid IID_DataTransferManager = new("A5CAEE9B-8708-49D1-8D36-67D25A8DA00C");
    private static DataTransferManager? s_manager;
    private static (string Title, Uri Link, string Text) s_item;

    // kind: track, album, playlist, artist or show.
    public static void Show(string kind, string id, string title) => ShowLink(title, new Uri(Rules.ItemShareUrl(kind, id)));

    // Any link (a Music Together group's invite); text goes with it (My Deezer Year's message).
    public static void ShowLink(string title, Uri link, string text = "")
    {
        IntPtr hwnd = App.WindowHandle;
        var factory = WinRT.ActivationFactory.Get("Windows.ApplicationModel.DataTransfer.DataTransferManager");
        Marshal.ThrowExceptionForHR(Marshal.QueryInterface(factory.ThisPtr, in IID_Interop, out nint p));
        var interop = (IDataTransferManagerInterop)new StrategyBasedComWrappers().GetOrCreateObjectForComInstance(p, CreateObjectFlags.None);
        Marshal.Release(p);
        if (s_manager == null)
        {
            interop.GetForWindow(hwnd, IID_DataTransferManager, out nint m);
            s_manager = DataTransferManager.FromAbi(m);
            Marshal.Release(m);
            s_manager.DataRequested += (_, e) =>
            {
                e.Request.Data.Properties.Title = s_item.Title;
                e.Request.Data.SetWebLink(s_item.Link);
                if (s_item.Text.Length > 0) e.Request.Data.SetText(s_item.Text);
            };
        }
        s_item = (title.Length > 0 ? title : "Purple Disc", link, text);
        interop.ShowShareUIForWindow(hwnd);
    }
}

[GeneratedComInterface, Guid("3A3DCD6C-3EAB-43DC-BCDE-45671CE800C8")]
internal partial interface IDataTransferManagerInterop
{
    void GetForWindow(nint appWindow, in Guid riid, out nint dataTransferManager);
    void ShowShareUIForWindow(nint appWindow);
}
