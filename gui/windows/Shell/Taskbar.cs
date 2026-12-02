// The window's taskbar button: Previous, Play/Pause and Next under its thumbnail, and the
// download jobs' progress across it (ITaskbarList3 through source-generated COM). The buttons'
// clicks come to the window as WM_COMMAND with THBN_CLICKED.

using System;
using System.Linq;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.Marshalling;

namespace PurpleDisc;

internal sealed unsafe partial class Taskbar
{
    private static readonly Guid CLSID_TaskbarList = new("56FDF344-FD6D-11d0-958A-006097C9A090");
    private static readonly Guid IID_ITaskbarList3 = new("EA1AFB91-9E28-4B86-90E9-9E9F8A5EEFAF");
    private const uint THBN_CLICKED = 0x1800, THB_ICON = 0x2, THB_TOOLTIP = 0x4, THB_FLAGS = 0x8;
    private const uint TBPF_NOPROGRESS = 0, TBPF_NORMAL = 2;
    private const int Prev = 1, Toggle = 2, Next = 3;
    private const nuint SubclassId = 2;

    private static Taskbar? _self;
    private readonly IntPtr _hwnd;
    private readonly uint _created;
    private ITaskbarList3? _list;
    private nint _play, _pause;
    private bool _playing, _progress;

    public Taskbar(IntPtr hwnd)
    {
        _hwnd = hwnd;
        _self = this;
        _created = NativeMethods.RegisterWindowMessageW("TaskbarButtonCreated");
        NativeMethods.SetWindowSubclass(hwnd, (IntPtr)(delegate* unmanaged<IntPtr, uint, IntPtr, IntPtr, nuint, nuint, IntPtr>)&Proc, SubclassId, 0);
        App.Player.StateChanged += Update;
        App.Downloads.Changed += ShowProgress;
    }

    [UnmanagedCallersOnly]
    private static IntPtr Proc(IntPtr hWnd, uint msg, IntPtr wParam, IntPtr lParam, nuint id, nuint refData)
    {
        if (_self is { } t)
        {
            if (msg == t._created) t.Create();
            else if (msg == NativeMethods.WM_COMMAND && ((nuint)wParam >> 16) == THBN_CLICKED)
            {
                switch ((int)((nuint)wParam & 0xffff))
                {
                    case Prev: App.Player.Prev(); break;
                    case Toggle: App.Player.TogglePlayPause(); break;
                    case Next: App.Player.Next(); break;
                }
            }
        }
        return NativeMethods.DefSubclassProc(hWnd, msg, wParam, lParam);
    }

    // The button exists (again, after Explorer restarts): its toolbar is added once per button.
    private void Create()
    {
        if (_list == null)
        {
            if (CoCreateInstance(CLSID_TaskbarList, 0, 1, IID_ITaskbarList3, out nint unknown) < 0) return;
            _list = (ITaskbarList3)new StrategyBasedComWrappers().GetOrCreateObjectForComInstance(unknown, CreateObjectFlags.None);
            Marshal.Release(unknown);
            _list.HrInit();
            _play = GlyphIcon(Icons.Play);
            _pause = GlyphIcon(Icons.Pause);
        }
        _playing = App.Player.State == PlayState.Playing;
        var buttons = stackalloc ThumbButton[3];
        buttons[0] = Button(Prev, GlyphIcon(Icons.Previous), Loc.S("Tooltip_Previous"));
        buttons[1] = Button(Toggle, _playing ? _pause : _play, Loc.S(_playing ? "Tooltip_Pause" : "Tooltip_Play"));
        buttons[2] = Button(Next, GlyphIcon(Icons.Next), Loc.S("Tooltip_Next"));
        _list.ThumbBarAddButtons(_hwnd, 3, buttons);
        ShowProgress();
    }

    private void Update()
    {
        bool playing = App.Player.State == PlayState.Playing;
        if (_list == null || playing == _playing) return;
        _playing = playing;
        var b = Button(Toggle, playing ? _pause : _play, Loc.S(playing ? "Tooltip_Pause" : "Tooltip_Play"));
        _list.ThumbBarUpdateButtons(_hwnd, 1, &b);
    }

    // The running job's tracks done of its total; nothing while no job runs.
    private void ShowProgress()
    {
        if (_list == null) return;
        var job = App.Downloads.Jobs.FirstOrDefault(j => j.State == "running");
        if (job != null && job.Total > 0)
        {
            _list.SetProgressValue(_hwnd, (ulong)job.Done, (ulong)job.Total);
            _progress = true;
        }
        else if (_progress)
        {
            _list.SetProgressState(_hwnd, TBPF_NOPROGRESS);
            _progress = false;
        }
    }

    private static ThumbButton Button(int id, nint icon, string tip)
    {
        var b = new ThumbButton { Mask = THB_ICON | THB_TOOLTIP | THB_FLAGS, Id = (uint)id, Icon = icon };
        tip.AsSpan(0, Math.Min(tip.Length, 259)).CopyTo(new Span<char>(b.Tip, 260));
        return b;
    }

    // A white Segoe Fluent Icons glyph on a transparent 16-px icon (scaled for the window's DPI).
    private nint GlyphIcon(string glyph)
    {
        int px = (int)Math.Round(16 * Ui.DpiScale(_hwnd));
        var info = new BitmapInfoHeader { Size = (uint)sizeof(BitmapInfoHeader), Width = px, Height = -px, Planes = 1, BitCount = 32 };
        nint dc = CreateCompatibleDC(0);
        nint dib = CreateDIBSection(dc, &info, 0, out uint* bits, 0, 0);
        nint old = SelectObject(dc, dib);
        nint font = CreateFontW(-px, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, "Segoe Fluent Icons");
        nint oldFont = SelectObject(dc, font);
        SetBkMode(dc, 1);
        SetTextColor(dc, 0xFFFFFF);
        var r = new NativeMethods.RECT { Right = px, Bottom = px };
        DrawTextW(dc, glyph, glyph.Length, ref r, 0x1 | 0x4 | 0x20); // DT_CENTER | DT_VCENTER | DT_SINGLELINE
        GdiFlush();
        // The glyph drawn white on black: its brightness is its alpha (premultiplied white).
        for (int i = 0; i < px * px; i++)
        {
            uint a = bits[i] & 0xff;
            bits[i] = a << 24 | a << 16 | a << 8 | a;
        }
        SelectObject(dc, oldFont);
        DeleteObject(font);
        SelectObject(dc, old);
        DeleteDC(dc);
        nint mask = CreateBitmap(px, px, 1, 1, 0);
        var ii = new IconInfo { Icon = 1, Mask = mask, Color = dib };
        nint icon = CreateIconIndirect(ref ii);
        DeleteObject(mask);
        DeleteObject(dib);
        return icon;
    }

    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    private struct ThumbButton
    {
        public uint Mask, Id, Bitmap;
        public nint Icon;
        public fixed char Tip[260];
        public uint Flags;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct BitmapInfoHeader
    {
        public uint Size;
        public int Width, Height;
        public ushort Planes, BitCount;
        public uint Compression, SizeImage;
        public int XPelsPerMeter, YPelsPerMeter;
        public uint ClrUsed, ClrImportant;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct IconInfo
    {
        public int Icon;
        public uint X, Y;
        public nint Mask, Color;
    }

    [LibraryImport("ole32.dll")] private static partial int CoCreateInstance(in Guid clsid, nint outer, uint context, in Guid iid, out nint unknown);
    [LibraryImport("gdi32.dll")] private static partial nint CreateCompatibleDC(nint dc);
    [LibraryImport("gdi32.dll")] private static partial nint CreateDIBSection(nint dc, BitmapInfoHeader* info, uint usage, out uint* bits, nint section, uint offset);
    [LibraryImport("gdi32.dll")] private static partial nint SelectObject(nint dc, nint obj);
    [LibraryImport("gdi32.dll", StringMarshalling = StringMarshalling.Utf16)] private static partial nint CreateFontW(int h, int w, int esc, int orient, int weight, uint italic, uint underline, uint strike, uint charset, uint outPrecision, uint clipPrecision, uint quality, uint pitch, string face);
    [LibraryImport("gdi32.dll")] private static partial int SetBkMode(nint dc, int mode);
    [LibraryImport("gdi32.dll")] private static partial uint SetTextColor(nint dc, uint color);
    [LibraryImport("user32.dll", StringMarshalling = StringMarshalling.Utf16)] private static partial int DrawTextW(nint dc, string text, int count, ref NativeMethods.RECT rect, uint format);
    [LibraryImport("gdi32.dll")] [return: MarshalAs(UnmanagedType.Bool)] private static partial bool GdiFlush();
    [LibraryImport("gdi32.dll")] [return: MarshalAs(UnmanagedType.Bool)] private static partial bool DeleteObject(nint obj);
    [LibraryImport("gdi32.dll")] [return: MarshalAs(UnmanagedType.Bool)] private static partial bool DeleteDC(nint dc);
    [LibraryImport("gdi32.dll")] private static partial nint CreateBitmap(int w, int h, uint planes, uint bits, nint data);
    [LibraryImport("user32.dll")] private static partial nint CreateIconIndirect(ref IconInfo info);
}

// The vtable order of shobjidl_core.h: ITaskbarList, ITaskbarList2, then ITaskbarList3's own.
[GeneratedComInterface, Guid("EA1AFB91-9E28-4B86-90E9-9E9F8A5EEFAF")]
internal unsafe partial interface ITaskbarList3
{
    void HrInit();
    void AddTab(nint hwnd);
    void DeleteTab(nint hwnd);
    void ActivateTab(nint hwnd);
    void SetActiveAlt(nint hwnd);
    void MarkFullscreenWindow(nint hwnd, int fullscreen);
    void SetProgressValue(nint hwnd, ulong completed, ulong total);
    void SetProgressState(nint hwnd, uint flags);
    void RegisterTab(nint tab, nint hwnd);
    void UnregisterTab(nint tab);
    void SetTabOrder(nint tab, nint before);
    void SetTabActive(nint tab, nint hwnd, uint reserved);
    void ThumbBarAddButtons(nint hwnd, uint count, void* buttons);
    void ThumbBarUpdateButtons(nint hwnd, uint count, void* buttons);
}
