// Spacing, sizes, breakpoints and timings. Every number the UI uses is named here.

using System.Numerics;
using Microsoft.UI.Xaml;

namespace PurpleDisc;

internal static class Space
{
    public const double XS = 4;
    public const double S = 8;
    public const double M = 12;
    public const double L = 16;
    public const double XXL = 32;
}

internal static class Pad
{
    public static readonly Thickness Page = new(Space.L, Space.M, Space.L, Space.L);
    // Narrow windows save height only: the side margins stay, so text never hugs the edge.
    public static readonly Thickness PageNarrow = new(Space.L, Space.S, Space.L, Space.M);
    public static readonly Thickness Bar = new(Space.S, Space.XS, Space.S, Space.XS);
    public static readonly Thickness Tile = new(Space.XS);
    // A tile grid reaches out by that much, so its covers and titles stand on the page's edge.
    public static readonly Thickness TileGrid = new(-Space.XS, 0, -Space.XS, 0);
    public static readonly Thickness TileButton = new(Space.S);
    public static readonly Thickness Row = new(Space.S, 0, Space.S, 0);
    // A mark before a title (the private session's in the player bar).
    public static readonly Thickness MarkEnd = new(0, 0, Space.XS, 0);
    // The queue pane runs to the player bar; its rows bring their own inset.
    public static readonly Thickness Pane = new(Space.XS, Space.S, Space.XS, 0);
    public static readonly Thickness PaneHeader = new(Space.S, 0, 0, Space.XS);
    public static readonly Thickness Toast = new(Space.L, 0, Space.L, Space.L);
    public static readonly Thickness SectionTop = new(0, Space.L, 0, 0);
    public static readonly Thickness GroupTop = new(0, Space.M, 0, Space.XS);
    public static readonly Thickness Header = new(0, 0, 0, Space.S);
    // The hero's buttons under its text; an equalizer band's frequency under its slider.
    public static readonly Thickness HeroActions = new(0, Space.S, 0, 0);
    public static readonly Thickness BandLabel = new(0, Space.S, 0, 0);
    public static readonly Thickness InlineEnd = new(0, 0, Space.S, 0);
    // The title bar: buttons from the window edge, the icon between them and the name,
    // the search box kept off its neighbors, the trailing buttons just off the caption buttons.
    public static readonly Thickness TitleBarButton = new(Space.XS, 0, 0, 0);
    public static readonly Thickness TitleBarIcon = new(Space.S, 0, Space.S, 0);
    public static readonly Thickness TitleBarSearch = new(Space.M, 0, Space.M, 0);
    public static readonly Thickness TitleBarEnd = new(0, 0, Space.XS, 0);
}

internal static class Size
{
    public const double Row = 44;
    public const double RowArt = 36;
    // The notification count on the title bar's bell: a small pill and its digits.
    public const double BellBadge = 14;
    public const double RowArtRadius = 4;
    // Flow's tuner: a genre's toggle at least this wide, the genres' box at most this high.
    public const double TuneChip = 150, TuneHeight = 360;
    public const double QueueRow = 40;
    public const double QueueArt = 32;
    public const double BarArt = 48;
    public const double HeroArt = 168;
    public const double HeroArtNarrow = 120;
    public const double ArtistArt = 200;
    public const double Tile = 140;
    // A stretched tile's picture decodes again in these steps as it widens.
    public const double TileDecodeStep = 32;
    // A skeleton's line of text (a title, a row's name).
    public const double SkeletonLine = 2 * Tile;
    // A scrolling label travels this far past its end, so the last glyph clears the clip.
    public const double MarqueeOvershoot = 2;
    public const double IconButton = 32;
    public const double RowButton = 28;
    public const double AlbumColumnMin = 1000;
    public const float HeroElevation = 32;
    // A tile's cover lifted under the pointer or the focus.
    public const float TileLift = 16;
    public const double PlayButton = 36;
    public const double PlayRing = 20;
    public const double Avatar = 28;
    public const double AppIcon = 64;
    public const double MenuRow = 36;
    public const double SignInColumn = 360;
    // A state message's text.
    public const double MessageMax = 360;
    // A field that would otherwise grow with its content: a settings list, the title-bar search box.
    public const double FieldMax = 360;
    // The CDN image sizes artwork is requested at, ascending (Ui.SizedArt picks the smallest that
    // covers the decode size, else the largest).
    public static readonly int[] CdnArt = [56, 250, 500, 1000];
    // A page backdrop: its picture decoded to this many pixels a side and box-blurred with this
    // radius (Count.BackdropBlurPasses passes come close to a Gaussian blur); its grain one tile of
    // noise this many physical pixels a side, at this alpha of 255.
    public const int BackdropPicture = 48;
    public const int BackdropBlurRadius = 2;
    public const int GrainTile = 1024;
    public const byte GrainAlpha = 7;
    // The track overview's artwork.
    public const double TrackArt = 280;
    // The title bar is as tall as the standard caption buttons; the search box keeps one
    // width and only narrows when the window leaves it less room.
    public const double TitleBar = 32;
    public const double TitleBarIcon = 16;
    // A field in the title bar: 2 px of air above and below.
    public const double TitleBarField = 28;
    public const double Toast = 560;
    public const float ToastRise = (float)Space.L;
    // The navigation pane: dragged between PaneMin and PaneMax (at most PaneMaxShare of the window).
    public const double Pane = 240;
    public const double PaneMin = 180;
    public const double PaneMax = 400;
    // A pane item's width besides its label: the icon column, the item's margins and paddings.
    public const double PaneChrome = 84;
    public const double PaneMaxShare = 0.4;
    // The collapsed pane: 46 centers its icons between the window edge and the page
    // (NavigationView's 48 leaves them 1.4 px nearer the edge).
    public const double Rail = 46;
    public const double Grip = 6;
    public const double QueuePane = 320;
    public const double VolumeSlider = 96;
    // An update's download bar in Settings > About.
    public const double UpdateProgress = 120;
    public const double FlyoutWidth = 280;
    public const double FlyoutMax = 440;
    // A settings card: its width besides text and control (icon, paddings, spacing), and the least
    // width its text keeps beside the control before the control goes under it.
    public const double CardChrome = 104;
    public const double CardTextMin = 180;
    // A ComboBox's own width beside its text: the left padding, the chevron's column and the border.
    public const double ComboChrome = 52;
    // A card's border (CardBorder in App.xaml), on each side.
    public const double CardBorder = 1;
    // The now-playing text never gets narrower than this; the bar drops other things first.
    public const double BarText = 140;
    // On a narrow bar the title keeps this much and the center takes the rest; the times beside the
    // transport row are measured (PlayerBar.TimeWidth). The harness's bar sweep fits both at 480 px.
    public const double BarTextNarrow = 84;
    // The column of Like over the codec chip ("FLAC", the widest).
    public const double BarSide = 40;
    // The body and caption sizes (15 and 13), as the other apps' bars have them.
    public const double BarTitleFont = 15;
    public const double BarArtistFont = 13;
    public const double BarCenterMin = 220;
    // On a narrow bar the center takes this much before the sides even out (the seek slider's room).
    public const double BarCenterNarrow = 160;
    // The transport column's share of the bar against each side's one.
    public const int BarCenterWeight = 2;
    public const double BarCenterMax = 640;
    public const double ContentMax = 1000;
    public const double ReadingMax = 720;
    // How far ascenders and descenders may draw outside a text box (a scrolling label's clip).
    public const double TextOverhang = Space.S;
    // Followed lyrics keep the active line at this share of the viewport's height.
    public const double LyricsLineAt = 0.4;
    public const double QrCode = 220;
    public const double EqBand = 160;
    public const double DurationColumn = 56;
    // The bar under an episode's title that shows how far the account got.
    public const double EpisodeProgress = 2;
    // The now-playing bars of a track row.
    public const double BarWidth = 3;
    public const double BarGap = 2;
    public const double BarHeight = 12;
    // The Stats page's bar rows (weekday, hour): the tallest bar.
    public const double StatsBars = 96;
    // The episode speed button in the player bar ("1.25×").
    public const double SpeedButton = 48;
    public const double FieldMin = 220;
    public const double WindowMinWidth = 480;
    public const double WindowMinHeight = 400;
    public const double WindowWidth = 1180;
    public const double WindowHeight = 760;
    // A saved window size past this is not a real one (a corrupt settings.json).
    public const int SavedWindowMax = 32000;
}

internal static class Count
{
    public const int BackdropBlurPasses = 3;
    public const int TopTracks = 10;
    public const int ArtistTopTracks = 5;
    public const int SearchTopTracks = 5;
    public const int TileRows = 2;
    // An artist's biography shows this many lines until clicked.
    public const int BioLines = 4;
    // Search's All filter shows one row of each kind of tile.
    public const int SearchTileRows = 1;
    // Stations a search asks for.
    public const int SearchStations = 30;
    // Typing searches from this many characters on; Enter searches any.
    public const int SearchMinChars = 2;
    public const int BackStack = 50;
    // Opened collections the Library keeps, and the tracks between them.
    public const int CachedCollections = 20;
    public const int CachedTracks = 10000;
    // Decoded pictures kept for reuse (Ui.Bitmap).
    public const int Bitmaps = 200;
    public const int RecentTiles = 20;
    public const int History = 100;
    // Recent searches the search box offers.
    public const int SearchHistory = 10;
    // Recent queries it offers above them.
    public const int SearchQueries = 5;
    public const int RestorePasses = 20;
    public const int SkeletonTiles = 5;
    public const int SkeletonRows = 8;
    // The player bar's right-hand buttons at the Small width: lyrics, queue, Connect, volume and More.
    public const int SmallBarButtons = 5;
    // The control API's port on the local network, and a generated access token's random bytes.
    public const int ControlPort = 7654;
    public const int TokenBytes = 16;
    public const int EqBands = 10;
}

// Slider and number-box steps and ranges.
internal static class Steps
{
    // The seek slider, in ms: arrow keys, Page Up/Down, and the value's grain.
    public const double Seek = 5000;
    public const double SeekPage = 30000;
    public const double SeekGrain = 1000;
    // Volume, in percent: arrow keys and Ctrl+Up/Down, then Page Up/Down.
    public const double Volume = 5;
    public const double VolumePage = 10;
    // A volume read back from the engine within this of the shown one (0..1) is the same.
    public const double VolumeSame = 0.005;
    // Equalizer bands and preamp, in dB: -EqMaxDb to +EqMaxDb.
    public const double EqMaxDb = 12;
    public const double EqDb = 0.5;
    // The stream cache's sizes, in GB (0 is off).
    public static readonly int[] CacheSizesGb = [0, 1, 2, 5, 10, 20];
    // How long an unplayed song stays in the cache, in days (0 is forever).
    public static readonly int[] CacheAgesDays = [0, 7, 30, 90, 180, 365];
}

internal enum WidthClass { Narrow, Small, Medium, Wide }

internal static class Breakpoint
{
    public const double Narrow = 720;
    public const double Medium = 900;
    public const double Wide = 1200;

    public static WidthClass Of(double width) =>
        width < Narrow ? WidthClass.Narrow : width < Medium ? WidthClass.Small : width < Wide ? WidthClass.Medium : WidthClass.Wide;
}

internal static class Timing
{
    // The engine poll: playing in view, playing hidden or loading, otherwise.
    public const int PollFastMs = 250;
    public const int PollSlowMs = 1000;
    public const int PollBackoffMs = 5000;
    // With no position moving on screen the poll waits for the engine to report a change
    // (DZWaitChange), at most this long.
    public const int ChangeWaitMs = 60_000;
    // Every Nth poll (every one at PollBackoffMs) also reads the slow fields and now-playing; such a
    // snapshot always reaches the UI thread.
    public const int SlowPollEvery = 4;
    // The position clock; it is re-based only when the engine's position is more than PositionDriftMs away.
    public const int PositionTickMs = 250;
    public const int PositionDriftMs = 250;
    public const int EngineStopWaitMs = 1500;
    // How often an update's download progress is read.
    public const int UpdateProgressMs = 200;
    public const int SmtcTimelineMs = 5000;
    public const int LyricsFollowPauseMs = 5000;
    public const int LibraryMaxAgeMinutes = 5;
    public const int SearchDebounceMs = 300;
    public const int ToastMs = 5000;
    public const int SettingsSaveDebounceMs = 500;
    public const int CookieCheckMs = 2000;
    public const int DiscoverMs = 700;
    public const int CrossFadeMs = 150;
    // Durations every app shares: a small change (a like, a toggle, a lift), a page.
    public const int SmallChangeMs = 150;
    public const int PageMs = 300;
    // A cover's change: the backdrop and the washes behind a page's header and the player bar.
    public const int BackdropFadeMs = 200;
    public const int WashFadeMs = 200;
    // Art that grows takes its sharper picture once no art has changed size for this long.
    public const int ArtRestMs = 300;
    public const int ToastInMs = 200;
    public const int ToastOutMs = 150;
    public const int RevealMs = 80;
    public const int SleepRefreshMs = 1000;
    // Home's greeting: morning until this hour, afternoon until the next, then evening.
    public const int MorningEndsHour = 12;
    public const int AfternoonEndsHour = 18;
    // The engine's choices (DZChoicesJSON): the sleep timer's minutes, the crossfade steps.
    public static readonly int[] SleepMinutes = System.Array.ConvertAll(System.Array.FindAll(DeezerCore.Choices("sleep"), m => m > 0), m => (int)m);
    public static readonly int[] CrossfadePresetsMs = System.Array.ConvertAll(DeezerCore.Choices("crossfade"), m => (int)m);
    // Deleting the web profile: the previous instance's msedgewebview2 can hold it for a moment.
    public const int WipeTries = 10;
    public const int WipeRetryMs = 200;
    // A label that does not fit scrolls at MarqueeSpeed px/s after MarqueeRampMs, holds at the end,
    // returns at MarqueeReturnSpeed px/s (at most MarqueeMaxReturnMs) and fades between the two.
    public const float MarqueeSpeed = 45f;
    public const float MarqueeReturnSpeed = 240f;
    public const int MarqueeRampMs = 350;
    public const int MarqueeHoldMs = 1100;
    public const int MarqueeMaxReturnMs = 800;
    public const int MarqueeFadeMs = 150;
    // Motion (Ui/Motion.cs). The mark draws in: outer arc, inner arc after a delay, disc and
    // triangle with an overshoot, dot last; its dot turns once on a track change in the title bar.
    public const int MarkOuterMs = 450;
    public const int MarkInnerMs = 400;
    public const int MarkInnerDelayMs = 100;
    public const int MarkDiscMs = 400;
    public const int MarkDotMs = 300;
    public const int MarkDotDelayMs = 300;
    public const int MarkSpinMs = 1100;
    // A play/pause glyph swap, a like, a mode button's turn, next and previous moving and back.
    public const int GlyphSwapMs = 150;
    public const int LikeMs = 400;
    public const int TurnMs = 350;
    public const int NudgeMs = 240;
    // The now-playing bars: one bounce of the first bar; the others run a little slower.
    public const int BarsMs = 900;
    public const int BarsStepMs = 170;
}

// Motion amounts: a pressed button's scale and its spring, the like pop and ring, the turns.
internal static class Moves
{
    public const float PressScale = 0.86f;
    public const float PressDamping = 0.5f;
    public const float SwapFrom = 0.6f;
    public const float LikeFrom = 0.6f;
    public const float LikePeak = 1.25f;
    public const float RingFrom = 0.5f;
    public const float RingTo = 1.5f;
    public const float RingWidth = 2;
    public const float Nudge = 4;
    // Shuffle, repeat and the settings gear turn once around, so they rest upright.
    public const float FullTurn = 360;
    // A tile's cover grows this much under the pointer; the now-playing bars rest at BarsRest.
    public const float CoverZoom = 1.04f;
    public const float BarsRest = 0.45f;
    public const int BarsBeats = 4;
    // The mark's arcs draw in fast out, slow in (a cubic Bezier's two points), as on Android.
    public static readonly Vector2 FastOutSlowInIn = new(0.4f, 0f);
    public static readonly Vector2 FastOutSlowInOut = new(0.2f, 1f);
    // The mark's disc and triangle grow past their size and settle (a cubic Bezier's two points).
    public static readonly Vector2 OvershootIn = new(0.34f, 1.56f);
    public static readonly Vector2 OvershootOut = new(0.64f, 1f);
}

// What a cover's wash lies on and the text it must keep readable (CoverTint), per theme: the
// window's surface and primary text.
internal static class WashOn
{
    public const string DarkSurface = "#202020", DarkText = "#ffffff";
    public const string LightSurface = "#f3f3f3", LightText = "#1b1b1b";
    // Where the player bar's wash has faded out, as a share of its width.
    public const double BarFadeEnd = 0.6;
}

// The tray icon's menu, drawn by the app (Tray): sizes in pixels at 100 %, colors as GDI's
// 0x00BBGGRR for the menu, the hovered item, the text and disabled text, dark and light.
internal static class TrayMenu
{
    public const int Font = 14, Item = 32, Pad = 12, Inset = 4, Radius = 6, Separator = 9;
    public static readonly uint[] Dark = [0x2c2c2c, 0x3d3d3d, 0xffffff, 0x7a7a7a];
    public static readonly uint[] Light = [0xf9f9f9, 0xebebeb, 0x1b1b1b, 0x9e9e9e];
    public const uint DarkLine = 0x454545, LightLine = 0xe0e0e0;
}

// The mark of assets/icon.svg in its 120-unit box: the circle, the outer arc and the faint inner
// arc (start angle and clockwise sweep in degrees), the faint dot, the disc and the play triangle.
// Its colors are App.xaml's MarkColor, MarkLineColor and MarkFaintColor.
internal static class Mark
{
    public const float Box = 120;
    public const float Circle = 54;
    public const float OuterRadius = 42;
    public const float OuterWidth = 9;
    public const float OuterStart = -15;
    public const float OuterSweep = 310;
    public const float InnerRadius = 29.5f;
    public const float InnerWidth = 5;
    public const float InnerStart = 80;
    public const float InnerSweep = 135;
    public const float DotX = 92.17f;
    public const float DotY = 33;
    public const float DotRadius = 5;
    public const float Disc = 21;
    // A Composition ellipse's outline starts at 12 o'clock, the SVG's angles at 3 o'clock.
    public const float EllipseStart = -90;
    // The triangle: three corners, each rounded by a quadratic curve through the corner point.
    public static readonly float[] Triangle = [57.43f, 50.06f, 70.57f, 57.94f, 74, 60, 70.57f, 62.06f, 57.43f, 69.94f, 54, 72, 54, 68, 54, 52, 54, 48, 57.43f, 50.06f];
}
