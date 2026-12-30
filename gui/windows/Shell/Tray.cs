// The notification-area icon. Its owner is a hidden top-level window, not a message-only one:
// only top-level windows receive "TaskbarCreated" after Explorer restarts.

using System;
using System.IO;
using System.Runtime.InteropServices;

namespace PurpleDisc;

internal sealed unsafe class Tray(Action restore, Action quit)
{
    private static Tray? s_instance;
    private static uint s_taskbarCreated;
    private NativeMethods.NOTIFYICONDATAW _nid;
    private string _tip = "";
    private IntPtr _hwnd;

    public bool Added { get; private set; }

    public static string IconPath() => Path.Combine(AppContext.BaseDirectory, "purpledisc.ico");

    public void Add()
    {
        try
        {
            s_instance = this;
            s_taskbarCreated = NativeMethods.RegisterWindowMessageW("TaskbarCreated");
            IntPtr hInstance = NativeMethods.GetModuleHandleW(null);
            if (_hwnd == IntPtr.Zero) // the class and the window once; an Add after Explorer restarts reuses them
            {
                fixed (char* className = "PurpleDiscTrayWnd")
                {
                    var wc = new NativeMethods.WNDCLASSEXW
                    {
                        cbSize = (uint)sizeof(NativeMethods.WNDCLASSEXW),
                        lpfnWndProc = (IntPtr)(delegate* unmanaged<IntPtr, uint, IntPtr, IntPtr, IntPtr>)&WndProc,
                        hInstance = hInstance,
                        lpszClassName = (IntPtr)className,
                    };
                    NativeMethods.RegisterClassExW(ref wc);
                }
                _hwnd = NativeMethods.CreateWindowExW(0, "PurpleDiscTrayWnd", "PurpleDiscTray", 0, 0, 0, 0, 0, IntPtr.Zero, IntPtr.Zero, hInstance, IntPtr.Zero);
            }
            _nid = new NativeMethods.NOTIFYICONDATAW
            {
                cbSize = (uint)sizeof(NativeMethods.NOTIFYICONDATAW),
                hWnd = _hwnd,
                uID = NativeMethods.TRAY_UID,
                uFlags = NativeMethods.NIF_ICON | NativeMethods.NIF_MESSAGE | NativeMethods.NIF_TIP,
                uCallbackMessage = NativeMethods.WM_TRAYCALLBACK,
                hIcon = s_icon != IntPtr.Zero ? s_icon : (s_icon = LoadIcon()), // loaded once
            };
            _tip = "Purple Disc";
            fixed (char* tip = _nid.szTip) SetText(tip, 128, _tip);
            Added = NativeMethods.Shell_NotifyIconW(NativeMethods.NIM_ADD, ref _nid);
        }
        catch (Exception ex) { AppLog.Write("tray: " + ex.Message); }
    }

    public void Remove()
    {
        if (!Added) return;
        NativeMethods.Shell_NotifyIconW(NativeMethods.NIM_DELETE, ref _nid);
        Added = false;
    }

    public void SetTip(string text)
    {
        if (!Added) return;
        string tip = text.Length == 0 ? "Purple Disc" : "Purple Disc\n" + text;
        if (tip.Length > 127) tip = tip[..126] + "…";
        if (tip == _tip) return;
        _tip = tip;
        fixed (char* p = _nid.szTip) SetText(p, 128, tip);
        _nid.uFlags = NativeMethods.NIF_TIP;
        NativeMethods.Shell_NotifyIconW(NativeMethods.NIM_MODIFY, ref _nid);
    }

    public void Balloon(string title, string body)
    {
        if (!Added) return;
        _nid.uFlags = NativeMethods.NIF_INFO;
        fixed (char* t = _nid.szInfoTitle) SetText(t, 64, title);
        fixed (char* b = _nid.szInfo) SetText(b, 256, body);
        _nid.dwInfoFlags = NativeMethods.NIIF_INFO;
        NativeMethods.Shell_NotifyIconW(NativeMethods.NIM_MODIFY, ref _nid);
        fixed (char* t = _nid.szInfoTitle) SetText(t, 64, "");
        fixed (char* b = _nid.szInfo) SetText(b, 256, "");
    }

    // Writes text into a fixed field of `size` chars, cut to fit, NUL-terminated.
    private static void SetText(char* field, int size, string text)
    {
        var dst = new Span<char>(field, size);
        dst.Clear();
        text.AsSpan(0, Math.Min(text.Length, size - 1)).CopyTo(dst);
    }

    private static IntPtr s_icon;

    private static IntPtr LoadIcon()
    {
        int cx = NativeMethods.GetSystemMetrics(NativeMethods.SM_CXSMICON);
        int cy = NativeMethods.GetSystemMetrics(NativeMethods.SM_CYSMICON);
        if (File.Exists(IconPath()))
        {
            IntPtr h = NativeMethods.LoadImageW(IntPtr.Zero, IconPath(), NativeMethods.IMAGE_ICON, cx, cy, NativeMethods.LR_LOADFROMFILE);
            if (h != IntPtr.Zero) return h;
        }
        if (Environment.ProcessPath is { Length: > 0 } exe)
        {
            IntPtr h = NativeMethods.ExtractIconW(NativeMethods.GetModuleHandleW(null), exe, 0);
            if (h != IntPtr.Zero && h.ToInt64() != 1) return h; // 1: the file has no icons
        }
        return NativeMethods.LoadIconW(IntPtr.Zero, NativeMethods.IDI_APPLICATION);
    }

    // The open menu's items ("" a separator), the font and colors they are drawn in, and the scale
    // of the monitor it opens on.
    private readonly System.Collections.Generic.List<string> _items = [];
    private IntPtr _font;
    private uint[] _colors = TrayMenu.Light;
    private uint _line;
    private double _scale = 1;
    private static bool s_fontAdded;

    private void ShowMenu()
    {
        var player = App.Player;
        NativeMethods.GetCursorPos(out var p);
        bool drawn = ThemeMenu(p);
        IntPtr menu = NativeMethods.CreatePopupMenu();
        _items.Clear();
        uint transport = App.Session.SignedIn ? 0 : NativeMethods.MF_GRAYED;
        Add(menu, 0, NativeMethods.MENU_RESTORE, Loc.S("Tray_Open"), drawn);
        Add(menu, NativeMethods.MF_SEPARATOR, 0, "", drawn);
        Add(menu, transport, NativeMethods.MENU_PLAYPAUSE, Loc.S(player.State == PlayState.Playing ? "Tooltip_Pause" : "Tooltip_Play"), drawn);
        Add(menu, transport, NativeMethods.MENU_NEXT, Loc.S("Tooltip_Next"), drawn);
        Add(menu, transport, NativeMethods.MENU_PREV, Loc.S("Tooltip_Previous"), drawn);
        Add(menu, NativeMethods.MF_SEPARATOR, 0, "", drawn);
        Add(menu, 0, NativeMethods.MENU_QUIT, Loc.S("Tray_Quit"), drawn);
        IntPtr back = IntPtr.Zero;
        if (drawn)
        {
            // No check column, and the menu's own background in the items' color.
            back = NativeMethods.CreateSolidBrush(_colors[0]);
            var info = new NativeMethods.MENUINFO { cbSize = (uint)sizeof(NativeMethods.MENUINFO), fMask = NativeMethods.MIM_STYLE | NativeMethods.MIM_BACKGROUND, dwStyle = NativeMethods.MNS_NOCHECK, hbrBack = back };
            NativeMethods.SetMenuInfo(menu, ref info);
        }
        NativeMethods.SetForegroundWindow(_hwnd); // so the menu closes on focus loss
        NativeMethods.TrackPopupMenu(menu, NativeMethods.TPM_RIGHTBUTTON | (Loc.IsRtl ? NativeMethods.TPM_LAYOUTRTL : 0), p.X, p.Y, 0, _hwnd, IntPtr.Zero);
        NativeMethods.DestroyMenu(menu);
        if (back != IntPtr.Zero) NativeMethods.DeleteObject(back);
        if (_font != IntPtr.Zero) { NativeMethods.DeleteObject(_font); _font = IntPtr.Zero; }
    }

    // An item drawn here (WM_MEASUREITEM, WM_DRAWITEM) in Inter, its index as its data; its text is
    // set on it as well, where screen readers read it. High contrast keeps the system's own items.
    private void Add(IntPtr menu, uint flags, int id, string text, bool drawn)
    {
        if (!drawn)
        {
            NativeMethods.AppendMenuW(menu, flags, (IntPtr)id, flags == NativeMethods.MF_SEPARATOR ? null : text);
            return;
        }
        _items.Add(text);
        NativeMethods.AppendMenuData(menu, flags | NativeMethods.MF_OWNERDRAW, (IntPtr)id, _items.Count - 1);
        if (text.Length == 0) return;
        fixed (char* s = text)
        {
            var mi = new NativeMethods.MENUITEMINFOW { cbSize = (uint)sizeof(NativeMethods.MENUITEMINFOW), fMask = NativeMethods.MIIM_STRING, dwTypeData = (IntPtr)s };
            NativeMethods.SetMenuItemInfoW(menu, (uint)id, false, ref mi);
        }
    }

    // A Win32 menu takes the process's preferred app mode (uxtheme, by ordinal only). It is set from
    // the app's theme setting and, for "system", Windows' current value, read at every open: a switch
    // made by hand, at a scheduled time or while the PC slept is right without any notice arriving.
    // Outside high contrast the items are drawn here, in that theme's colors and at the scale of the
    // monitor under the pointer; false in high contrast, which keeps the system's own menu.
    private bool ThemeMenu(NativeMethods.POINT at)
    {
        bool dark = App.Settings.Theme switch
        {
            "dark" => true,
            "light" => false,
            _ => Microsoft.Win32.Registry.GetValue(@"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize", "AppsUseLightTheme", 1) is 0,
        };
        var hc = new NativeMethods.HIGHCONTRASTW { cbSize = (uint)sizeof(NativeMethods.HIGHCONTRASTW) };
        bool highContrast = NativeMethods.SystemParametersInfoW(NativeMethods.SPI_GETHIGHCONTRAST, hc.cbSize, ref hc, 0) && (hc.dwFlags & NativeMethods.HCF_HIGHCONTRASTON) != 0;
        NativeMethods.SetPreferredAppMode(highContrast ? 0 : dark ? 2 : 3); // Default, ForceDark, ForceLight
        NativeMethods.FlushMenuThemes();
        if (highContrast) return false;
        // MONITOR_DEFAULTTONEAREST, MDT_EFFECTIVE_DPI
        Use(dark, NativeMethods.GetDpiForMonitor(NativeMethods.MonitorFromPoint(at, 2), 0, out uint dpi, out _) == 0 ? dpi / 96.0 : 1);
        return true;
    }

    private void Use(bool dark, double scale)
    {
        _colors = dark ? TrayMenu.Dark : TrayMenu.Light;
        _line = dark ? TrayMenu.DarkLine : TrayMenu.LightLine;
        _scale = scale;
        if (!s_fontAdded)
        {
            // FR_PRIVATE: for this process only. GDI names the variable file's instances "Inter PD Text".
            s_fontAdded = NativeMethods.AddFontResourceExW(Path.Combine(AppContext.BaseDirectory, "Fonts", "InterVariable.ttf"), 0x10, IntPtr.Zero) > 0;
        }
        // CLEARTYPE_QUALITY; Segoe UI if the font could not be added.
        _font = NativeMethods.CreateFontW(-Px(TrayMenu.Font), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, s_fontAdded ? "Inter PD Text" : "Segoe UI");
    }

    // The items ("" a separator) drawn into dc from its top left as the open menu draws them, at
    // `scale`, the one at `hot` highlighted, each as wide as the widest; their rectangles. The
    // harness reads the pixels.
    internal static NativeMethods.RECT[] Paint(IntPtr dc, string[] items, bool dark, double scale, int hot)
    {
        var t = new Tray(() => { }, () => { });
        t.Use(dark, scale);
        t._items.AddRange(items);
        var sizes = new NativeMethods.MEASUREITEMSTRUCT[items.Length];
        int width = 0;
        for (int i = 0; i < items.Length; i++)
        {
            sizes[i] = new NativeMethods.MEASUREITEMSTRUCT { CtlType = NativeMethods.ODT_MENU, itemData = (nuint)i };
            t.Measure(ref sizes[i]);
            width = Math.Max(width, (int)sizes[i].itemWidth);
        }
        var rows = new NativeMethods.RECT[items.Length];
        int y = 0;
        for (int i = 0; i < items.Length; i++)
        {
            rows[i] = new NativeMethods.RECT { Left = 0, Top = y, Right = width, Bottom = y + (int)sizes[i].itemHeight };
            y = rows[i].Bottom;
            var d = new NativeMethods.DRAWITEMSTRUCT { CtlType = NativeMethods.ODT_MENU, itemState = i == hot ? NativeMethods.ODS_SELECTED : 0, hDC = dc, rcItem = rows[i], itemData = (nuint)i };
            t.Draw(ref d);
        }
        NativeMethods.DeleteObject(t._font);
        return rows;
    }

    private int Px(int dip) => (int)Math.Round(dip * _scale);

    private void Measure(ref NativeMethods.MEASUREITEMSTRUCT m)
    {
        string text = (int)m.itemData < _items.Count ? _items[(int)m.itemData] : "";
        if (text.Length == 0)
        {
            m.itemWidth = 0;
            m.itemHeight = (uint)Px(TrayMenu.Separator);
            return;
        }
        IntPtr dc = NativeMethods.CreateCompatibleDC(IntPtr.Zero);
        IntPtr old = NativeMethods.SelectObject(dc, _font);
        var r = new NativeMethods.RECT();
        NativeMethods.DrawTextW(dc, text, -1, ref r, NativeMethods.DT_CALCRECT | NativeMethods.DT_SINGLELINE | NativeMethods.DT_NOPREFIX | Rtl);
        NativeMethods.SelectObject(dc, old);
        NativeMethods.DeleteDC(dc);
        m.itemWidth = (uint)(r.Right + 2 * Px(TrayMenu.Pad));
        m.itemHeight = (uint)Px(TrayMenu.Item);
    }

    // The menu's color under each item; the hovered item on a rounded highlight inset from the edges.
    private void Draw(ref NativeMethods.DRAWITEMSTRUCT d)
    {
        string text = (int)d.itemData < _items.Count ? _items[(int)d.itemData] : "";
        IntPtr back = NativeMethods.CreateSolidBrush(_colors[0]);
        NativeMethods.FillRect(d.hDC, ref d.rcItem, back);
        NativeMethods.DeleteObject(back);
        int inset = Px(TrayMenu.Inset);
        if (text.Length == 0)
        {
            int y = (d.rcItem.Top + d.rcItem.Bottom) / 2;
            var line = new NativeMethods.RECT { Left = d.rcItem.Left + inset, Top = y, Right = d.rcItem.Right - inset, Bottom = y + Math.Max(1, Px(1)) };
            IntPtr pen = NativeMethods.CreateSolidBrush(_line);
            NativeMethods.FillRect(d.hDC, ref line, pen);
            NativeMethods.DeleteObject(pen);
            return;
        }
        bool disabled = (d.itemState & (NativeMethods.ODS_GRAYED | NativeMethods.ODS_DISABLED)) != 0;
        if ((d.itemState & NativeMethods.ODS_SELECTED) != 0 && !disabled)
        {
            IntPtr hot = NativeMethods.CreateSolidBrush(_colors[1]);
            IntPtr oldBrush = NativeMethods.SelectObject(d.hDC, hot);
            IntPtr oldPen = NativeMethods.SelectObject(d.hDC, NativeMethods.GetStockObject(8)); // NULL_PEN
            int radius = 2 * Px(TrayMenu.Radius);
            // A NULL_PEN rectangle leaves its right and bottom edges out: one pixel more each way.
            NativeMethods.RoundRect(d.hDC, d.rcItem.Left + inset, d.rcItem.Top + 1, d.rcItem.Right - inset + 1, d.rcItem.Bottom, radius, radius);
            NativeMethods.SelectObject(d.hDC, oldPen);
            NativeMethods.SelectObject(d.hDC, oldBrush);
            NativeMethods.DeleteObject(hot);
        }
        IntPtr oldFont = NativeMethods.SelectObject(d.hDC, _font);
        NativeMethods.SetBkMode(d.hDC, 1); // TRANSPARENT
        NativeMethods.SetTextColor(d.hDC, disabled ? _colors[3] : _colors[2]);
        var r = d.rcItem;
        r.Left += Px(TrayMenu.Pad);
        r.Right -= Px(TrayMenu.Pad);
        NativeMethods.DrawTextW(d.hDC, text, -1, ref r, NativeMethods.DT_SINGLELINE | NativeMethods.DT_VCENTER | NativeMethods.DT_NOPREFIX | Rtl | (Loc.IsRtl ? NativeMethods.DT_RIGHT : 0));
        NativeMethods.SelectObject(d.hDC, oldFont);
    }

    // Right-to-left reading in a right-to-left language.
    private static uint Rtl => Loc.IsRtl ? NativeMethods.DT_RTLREADING : 0;

    // Called from native code: an exception escaping here would end the process.
    [UnmanagedCallersOnly]
    private static IntPtr WndProc(IntPtr hWnd, uint msg, IntPtr wParam, IntPtr lParam)
    {
        try
        {
            // A drawn menu item answers TRUE.
            if (s_instance is { } self && self.Handle(msg, wParam, lParam))
                return msg is NativeMethods.WM_MEASUREITEM or NativeMethods.WM_DRAWITEM ? 1 : IntPtr.Zero;
        }
        catch (Exception ex) { AppLog.Write("tray: " + ex); }
        return NativeMethods.DefWindowProcW(hWnd, msg, wParam, lParam);
    }

    private bool Handle(uint msg, IntPtr wParam, IntPtr lParam)
    {
        if (msg == NativeMethods.WM_MEASUREITEM && ((NativeMethods.MEASUREITEMSTRUCT*)lParam)->CtlType == NativeMethods.ODT_MENU && _font != IntPtr.Zero)
        {
            Measure(ref *(NativeMethods.MEASUREITEMSTRUCT*)lParam);
            return true;
        }
        if (msg == NativeMethods.WM_DRAWITEM && ((NativeMethods.DRAWITEMSTRUCT*)lParam)->CtlType == NativeMethods.ODT_MENU && _font != IntPtr.Zero)
        {
            Draw(ref *(NativeMethods.DRAWITEMSTRUCT*)lParam);
            return true;
        }
        if (msg == NativeMethods.WM_TRAYCALLBACK)
        {
            switch ((int)(lParam.ToInt64() & 0xFFFF))
            {
                case NativeMethods.WM_LBUTTONUP:
                case NativeMethods.WM_LBUTTONDBLCLK: restore(); break;
                case NativeMethods.WM_RBUTTONUP:
                case NativeMethods.WM_CONTEXTMENU: ShowMenu(); break;
            }
            return true;
        }
        if (msg == NativeMethods.WM_COMMAND)
        {
            switch ((int)(wParam.ToInt64() & 0xFFFF))
            {
                case NativeMethods.MENU_RESTORE: restore(); break;
                case NativeMethods.MENU_QUIT: quit(); break;
                case NativeMethods.MENU_PLAYPAUSE: App.Player.TogglePlayPause(); break;
                case NativeMethods.MENU_NEXT: App.Player.Next(); break;
                case NativeMethods.MENU_PREV: App.Player.Prev(); break;
            }
            return true;
        }
        // Explorer restarted: the notification area forgot every icon.
        if (msg == s_taskbarCreated && s_taskbarCreated != 0)
        {
            _nid.uFlags = NativeMethods.NIF_ICON | NativeMethods.NIF_MESSAGE | NativeMethods.NIF_TIP;
            Added = NativeMethods.Shell_NotifyIconW(NativeMethods.NIM_ADD, ref _nid);
            return true;
        }
        return false;
    }
}
