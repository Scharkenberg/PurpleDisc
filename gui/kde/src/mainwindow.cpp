#include "mainwindow.h"
#include "symbols.h"
#include "type.h"
#include "recapdeck.h"
#include "logindialog.h"
#include "mpris.h"
#include "settingsdialog.h"

#include <QAction>
#include <QThreadPool>
#include <QAbstractItemView>
#include <QApplication>
#include <QClipboard>
#include <QCollator>
#include <QFormLayout>
#include <QProgressBar>
#include <QShortcut>
#include <QBrush>
#include <QCheckBox>
#include <QCloseEvent>
#include <QHideEvent>
#include <QShowEvent>
#include <QColor>
#include <QDesktopServices>
#include <QDialog>
#include <QDialogButtonBox>
#include <QDir>
#include <QDockWidget>
#include <QFile>
#include <QFileInfo>
#include <QFont>
#include <QFrame>
#include <QHBoxLayout>
#include <QHeaderView>
#include <QIcon>
#include <QImage>
#include <QInputDialog>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QKeySequence>
#include <QLabel>
#include <QLineEdit>
#include <QComboBox>
#include <QListView>
#include <QListWidget>
#include <QLocale>
#include <QDate>
#include <QDateTime>
#include <QMenu>
#include <QMenuBar>
#include <QMessageBox>
#include <QPainter>
#include <QPainterPath>
#include <QPen>
#include <QPixmap>
#include <QRadioButton>
#include <QButtonGroup>
#include <QPointer>
#include <QProxyStyle>
#include <QProcess>
#include <QPushButton>
#include <QRandomGenerator>
#include <QScrollArea>
#include <QSignalBlocker>
#include <QSlider>
#include <QSplitter>
#include <QStackedWidget>
#include <QStatusBar>
#include <QStringList>
#include <QStyle>
#include <QSystemTrayIcon>
#include <QTableWidget>
#include <QTableWidgetItem>
#include <QTime>
#include <QTimer>
#include <QScrollBar>
#include <QToolButton>
#include <QUrl>
#include <QVBoxLayout>
#include <QtConcurrent>
#include <QDBusConnection>
#include <QDBusInterface>
#include <QDBusMessage>
#include <QGraphicsOpacityEffect>
#include <QPropertyAnimation>
#include <QStandardPaths>
#include <QCursor>
#include <QEvent>
#include <QToolTip>
#include <QFileDialog>
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <utility>

// The Go engine's C API. Built by build.sh into lib/libdeezercore.{a,h}.
extern "C" {
#include "libdeezercore.h"
}

namespace {

// Puts the volume slider it filters back to 100% on a double click.
class FullOnDoubleClick : public QObject {
public:
    using QObject::QObject;

protected:
    bool eventFilter(QObject *o, QEvent *e) override {
        if (e->type() != QEvent::MouseButtonDblClick)
            return false;
        static_cast<QSlider *>(o)->setValue(100);
        return true;
    }
};

// A slider style that makes a left-click on the groove jump straight to that
// position (absolute set), instead of paging one step toward it. Applied to the
// seek slider so a click seeks directly to the clicked point (drag still works,
// driven by the existing sliderPressed/Released handlers).
class DirectJumpSliderStyle : public QProxyStyle {
public:
    using QProxyStyle::QProxyStyle;
    int styleHint(StyleHint hint, const QStyleOption *opt, const QWidget *w,
                  QStyleHintReturn *ret) const override {
        if (hint == SH_Slider_AbsoluteSetButtons)
            return Qt::LeftButton;
        return QProxyStyle::styleHint(hint, opt, w, ret);
    }
};

const char *kAccent = "#A238FF"; // Deezer "Electric Violet"

// Marks a lyrics row that spells the line above it in Latin letters.
constexpr int kLatinRole = Qt::UserRole + 1;

// --- small helpers ---------------------------------------------------------

// Pass a QByteArray's bytes to a non-const char* C parameter. The DZ* calls
// copy the string into Go memory during the call, so the QByteArray must simply
// outlive the call (it does — it is a named local in every caller).
char *cstr(const QByteArray &b) { return const_cast<char *>(b.constData()); }

// Take ownership of a malloc'd C string from a DZ*JSON call, copy it into a
// QByteArray and release the C buffer with DZFree.
QByteArray takeJson(char *s) {
    QByteArray b;
    if (s) {
        b = QByteArray(s);
        DZFree(s);
    }
    return b;
}

QString timeText(qint64 ms) {
    const qint64 s = qMax<qint64>(0, ms) / 1000;
    return QString::asprintf("%lld:%02lld", s / 60, s % 60);
}

// A blank picture of size at the screen's own pixels.
QPixmap screenPix(int size) {
    const qreal dpr = qApp->devicePixelRatio();
    QPixmap pm(qRound(size * dpr), qRound(size * dpr));
    pm.setDevicePixelRatio(dpr);
    return pm;
}
QPixmap placeholderPix(int size) {
    QPixmap pm = screenPix(size);
    pm.fill(QColor("#2A1840")); // deep purple placeholder until art arrives
    return pm;
}
QIcon placeholderIcon() { return QIcon(placeholderPix(40)); }

Track parseTrack(const QJsonObject &o) {
    Track t;
    t.id         = o.value("id").toString();
    t.name       = o.value("name").toString();
    t.durationMs = static_cast<qint64>(o.value("durationMs").toDouble());
    t.artistLine = o.value("artistLine").toString();
    t.albumName  = o.value("albumName").toString();
    t.artworkUrl = o.value("artworkUrl").toString();
    t.albumId    = o.value("albumId").toString();
    t.isExplicit = o.value("explicit").toBool();
    t.addedAt    = static_cast<qint64>(o.value("addedAt").toDouble());
    t.isLive       = o.value("live").toBool();
    t.unavailable  = o.value("unavailable").toBool();
    t.reconnecting = o.value("reconnecting").toBool();
    t.station      = o.value("station").toString();
    // First artist's id — used to open the artist view from a track.
    // DZNowPlayingJSON now exposes "artistId" directly (covers both local and
    // remote/Connect tracks); fall back to artists[0].id for full track objects
    // that carry the nested artists array (browse, search, playlist results).
    t.artistId = o.value("artistId").toString();
    if (t.artistId.isEmpty()) {
        const QJsonArray as = o.value("artists").toArray();
        if (!as.isEmpty())
            t.artistId = as.first().toObject().value("id").toString();
    }
    return t;
}

// Track title with a leading explicit-content "E" badge (a circled E, which Inter has, matching
// the other Purple Disc front-ends) when the track is flagged explicit.
QString badgedTitle(const Track &t) {
    return t.isExplicit ? QStringLiteral("Ⓔ ") + t.name : t.name;
}
ArtistInfo parseArtistInfo(const QJsonObject &o) {
    ArtistInfo a;
    a.id         = o.value("id").toString();
    a.name       = o.value("name").toString();
    a.artworkUrl = o.value("artworkUrl").toString();
    a.nbFans     = o.value("nbFans").toInt();
    return a;
}
LyricsData parseLyrics(const QByteArray &json) {
    LyricsData d;
    const QJsonObject o = QJsonDocument::fromJson(json).object();
    d.isSynced = o.value("isSynced").toBool();
    d.plain    = o.value("plain").toString();
    d.source   = o.value("source").toString();
    if (o.contains("error"))
        d.kind = o.value("kind").toString();
    for (const QJsonValue &v : o.value("synced").toArray()) {
        const QJsonObject lo = v.toObject();
        LyricsLine ln;
        ln.timeMs = static_cast<qint64>(lo.value("timeMs").toDouble());
        ln.text   = lo.value("text").toString();
        ln.latin  = lo.value("latin").toString();
        d.lines.push_back(ln);
    }
    for (const QJsonValue &v : o.value("plainLatin").toArray())
        d.plainLatin.push_back(v.toString());
    return d;
}
Album parseAlbum(const QJsonObject &o) {
    Album a;
    a.id         = o.value("id").toString();
    a.name       = o.value("name").toString();
    a.artworkUrl = o.value("artworkUrl").toString();
    const QJsonArray as = o.value("artists").toArray();
    if (!as.isEmpty())
        a.artistLine = as.first().toObject().value("name").toString();
    return a;
}
Playlist parsePlaylist(const QJsonObject &o) {
    Playlist p;
    p.id         = o.value("id").toString();
    p.name       = o.value("name").toString();
    p.owner      = o.value("owner").toString();
    p.trackCount = o.value("trackCount").toInt();
    p.artworkUrl = o.value("artworkUrl").toString();
    return p;
}
Podcast parsePodcast(const QJsonObject &o) {
    Podcast p;
    p.id           = o.value("id").toString();
    p.name         = o.value("name").toString();
    p.description  = o.value("description").toString();
    p.artworkUrl   = o.value("artworkUrl").toString();
    p.episodeCount = o.value("episodeCount").toInt();
    return p;
}
Episode parseEpisode(const QJsonObject &o) {
    Episode e;
    e.id          = o.value("id").toString();
    e.title       = o.value("title").toString();
    e.description = o.value("description").toString();
    e.artworkUrl  = o.value("artworkUrl").toString();
    e.durationMs  = static_cast<qint64>(o.value("durationMs").toDouble());
    e.releaseDate = o.value("releaseDate").toString();
    return e;
}

QVector<Track> parseTracks(const QByteArray &json) {
    QVector<Track> out;
    const QJsonObject obj = QJsonDocument::fromJson(json).object();
    for (const QJsonValue &v : obj.value("tracks").toArray())
        out.push_back(parseTrack(v.toObject()));
    return out;
}

// Serialize one Track to the shared wire shape consumed by DZQueueSet /
// DZQueueInsertNext (and re-parsed by parseTrack). Kept in one place so the
// whole-queue push and the single-track "Play next" insert always agree.
QJsonObject trackToJsonObj(const Track &t) {
    QJsonObject o;
    o["id"]         = t.id;
    o["name"]       = t.name;
    o["durationMs"] = static_cast<double>(t.durationMs);
    o["artistLine"] = t.artistLine;
    o["artistId"]   = t.artistId;
    o["albumName"]  = t.albumName;
    o["artworkUrl"] = t.artworkUrl;
    o["explicit"]   = t.isExplicit;
    if (t.isLive) {
        o["live"] = true;
        o["station"] = t.station;
        o["unavailable"] = t.unavailable;
    }
    if (!t.artistId.isEmpty() || !t.artistLine.isEmpty()) {
        QJsonObject a;
        a["id"]   = t.artistId;
        a["name"] = t.artistLine;
        o["artists"] = QJsonArray{a};
    }
    return o;
}

// The engine queue as a QVector<Track>: DZQueueJSON returns {"version","index","tracks":[...]}
// in the shared track shape.
QVector<Track> parseQueue(const QByteArray &json) {
    QVector<Track> out;
    for (const QJsonValue &v : QJsonDocument::fromJson(json).object().value("tracks").toArray())
        out.push_back(parseTrack(v.toObject()));
    return out;
}

// DZDiscoverDevices returns a JSON array (not an object) of device records.
QVector<ConnectDevice> parseDevices(const QByteArray &json) {
    QVector<ConnectDevice> out;
    for (const QJsonValue &v : QJsonDocument::fromJson(json).array()) {
        const QJsonObject o = v.toObject();
        ConnectDevice d;
        d.name    = o.value("name").toString();
        d.addr    = o.value("addr").toString();
        d.client  = o.value("client").toString();
        d.version = o.value("version").toString();
        out.push_back(d);
    }
    return out;
}

// Friendly device type from a client id (mirrors the engine + the other GUIs).
QString deviceTypeLabel(const QString &client) {
    if (client == QLatin1String("tui"))     return QCoreApplication::translate("MainWindow", "Terminal");
    if (client == QLatin1String("darwin") || client == QLatin1String("macos"))
        return QStringLiteral("macOS");
    if (client == QLatin1String("windows")) return QStringLiteral("Windows");
    if (client == QLatin1String("linux") || client == QLatin1String("gnome") ||
        client == QLatin1String("kde"))
        return QStringLiteral("Linux");
    if (client.isEmpty())                   return QStringLiteral("Purple Disc");
    return client;
}

// The user's config folder: $XDG_CONFIG_HOME, else ~/.config, as the engine and GNOME read it.
static QString configHome() {
    return QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation);
}

// The saved session every app shares: the engine's ($DEEZER_ARL first, then arl.txt).
QString loadARL() { return QString::fromUtf8(takeJson(DZSavedArl(1))).trimmed(); }

// Where a captured/entered ARL is written so the next launch auto-logs-in. Must
// match the path loadARL() reads (<config>/purpledisc/arl.txt).
QString arlConfigPath() {
    return configHome() + "/purpledisc/arl.txt";
}

// The app icon: prefer the embedded official logo (Qt resource), then the
// installed theme icon, then a drawn Deezer-purple disc as a last resort.
QIcon drawAppIcon() {
    // Every size of the set, so a title bar or a small panel takes the one drawn for it (the
    // small cut at 24 px and below) rather than the 256 px one scaled down.
    QIcon embedded;
    for (int size : {16, 22, 24, 32, 48, 64, 128, 256})
        embedded.addFile(QStringLiteral(":/icons/%1.png").arg(size), QSize(size, size));
    if (!embedded.availableSizes().isEmpty())
        return embedded;
    QIcon themed = QIcon::fromTheme(QStringLiteral("dev.scharkenberg.PurpleDisc"));
    if (!themed.isNull())
        return themed;
    QPixmap pm(64, 64);
    pm.fill(Qt::transparent);
    QPainter p(&pm);
    p.setRenderHint(QPainter::Antialiasing);
    p.setBrush(QColor(kAccent));
    p.setPen(Qt::NoPen);
    p.drawEllipse(2, 2, 60, 60);
    QFont f = p.font();
    f.setPointSize(30);
    f.setBold(true);
    p.setFont(f);
    p.setPen(Qt::white);
    p.drawText(pm.rect(), Qt::AlignCenter, QStringLiteral("♪")); // ♪
    p.end();
    return QIcon(pm);
}

QToolButton *mediaButton(const QString &icon) {
    auto *b = new QToolButton;
    b->setIcon(symbol(icon));
    b->setAutoRaise(true);
    b->setIconSize(QSize(22, 22));
    return b;
}

// ---- the material of the plates that float (the player bar, cards, banners, menus, dialogs) ----
// As the phone's glass: a fine grain, a soft sheen at the top and a hairline rim lit from above.

// The grain: a tile of light and dark specks, a few percent opaque, made once.
const QPixmap &grainTile() {
    static const QPixmap tile = [] {
        QImage img(96, 96, QImage::Format_ARGB32);
        QRandomGenerator r(7);
        for (int y = 0; y < img.height(); ++y)
            for (int x = 0; x < img.width(); ++x) {
                const int v = int(r.bounded(256)) - 128;
                const int c = v < 0 ? 0 : 255;
                img.setPixel(x, y, qRgba(c, c, c, std::abs(v) * 16 / 128)); // at most 6%
            }
        return QPixmap::fromImage(img);
    }();
    return tile;
}

// The grain, sheen and rim over a plate already painted in path.
void paintMaterial(QPainter &p, const QPainterPath &path, bool dark) {
    const QRectF r = path.boundingRect();
    p.save();
    p.setClipPath(path);
    p.drawTiledPixmap(r.toAlignedRect(), grainTile());
    p.restore();
    QLinearGradient sheen(r.topLeft(), r.bottomLeft());
    sheen.setColorAt(0, QColor(255, 255, 255, dark ? 9 : 23));
    sheen.setColorAt(0.45, QColor(255, 255, 255, 0));
    p.fillPath(path, sheen);
    QLinearGradient rim(r.topLeft(), r.bottomLeft());
    rim.setColorAt(0, QColor(255, 255, 255, dark ? 40 : 110));
    rim.setColorAt(0.4, QColor(128, 128, 128, 36));
    rim.setColorAt(1, QColor(0, 0, 0, dark ? 32 : 18));
    p.setPen(QPen(QBrush(rim), 1));
    p.setBrush(Qt::NoBrush);
    p.drawPath(path);
}

// A plate: the window's color a step off the page, a wash from the left (the cover's color, on
// the player bar), then the material.
class Glass : public QFrame {
public:
    using QFrame::QFrame;
    void setWash(const QColor &c) { m_wash = c; update(); }

protected:
    void paintEvent(QPaintEvent *) override {
        QPainter p(this);
        p.setRenderHint(QPainter::Antialiasing);
        QPainterPath path;
        path.addRoundedRect(QRectF(rect()).adjusted(0.5, 0.5, -0.5, -0.5), 12, 12);
        const QColor base = palette().color(QPalette::Window);
        const bool dark = base.lightness() < 128;
        p.fillPath(path, dark ? base.lighter(122) : base.darker(104));
        if (m_wash.alpha() > 0) {
            QLinearGradient g(rect().topLeft(), rect().topRight());
            g.setColorAt(0, m_wash);
            g.setColorAt(0.6, Qt::transparent);
            p.fillPath(path, g);
        }
        paintMaterial(p, path, dark);
    }

private:
    QColor m_wash = Qt::transparent;
};

// Every dialog's material: painted over its background, under its children.
class DialogGlass : public QObject {
public:
    using QObject::QObject;

protected:
    bool eventFilter(QObject *o, QEvent *e) override {
        if (e->type() == QEvent::Paint && !o->property("glassPlate").toBool()) // a plate has its own
            if (auto *w = qobject_cast<QWidget *>(o)) {
                QPainter p(w);
                QPainterPath path;
                path.addRect(QRectF(w->rect()).adjusted(0.5, 0.5, -0.5, -0.5));
                paintMaterial(p, path, w->palette().color(QPalette::Window).lightness() < 128);
            }
        return false;
    }
};

// The system's style with the material over its menus (the grain, sheen and rim inside the
// menu's own rounded panel) and on every dialog.
class GlassStyle : public QProxyStyle {
public:
    void polish(QWidget *w) override {
        QProxyStyle::polish(w);
        static auto *glass = new DialogGlass(qApp);
        if (qobject_cast<QDialog *>(w))
            w->installEventFilter(glass); // installed once: a second install moves it, it does not add one
    }
    using QProxyStyle::polish;

    void drawPrimitive(PrimitiveElement pe, const QStyleOption *opt, QPainter *p, const QWidget *w) const override {
        QProxyStyle::drawPrimitive(pe, opt, p, w);
        if (pe != PE_PanelMenu)
            return;
        p->save();
        p->setRenderHint(QPainter::Antialiasing);
        QPainterPath path;
        path.addRoundedRect(QRectF(opt->rect).adjusted(1.5, 1.5, -1.5, -1.5), 5, 5);
        paintMaterial(*p, path, opt->palette.color(QPalette::Window).lightness() < 128);
        p->restore();
    }
};

// A dialog on a glass plate: its layout goes on the plate (returned).
QVBoxLayout *glassDialog(QDialog *d) {
    d->setProperty("glassPlate", true); // DialogGlass leaves it to the plate
    auto *outer = new QVBoxLayout(d);
    outer->setContentsMargins(0, 0, 0, 0);
    auto *plate = new Glass;
    outer->addWidget(plate);
    auto *v = new QVBoxLayout(plate);
    v->setContentsMargins(18, 16, 18, 14);
    return v;
}

// A banner over the pages: a title, a line, Open and Close (✕), on a glass plate.
QFrame *makeBanner(const QString &title, const QString &line, QObject *ctx, const std::function<void()> &open,
                   const std::function<void()> &close) {
    auto *bar = new Glass;
    auto *h = new QHBoxLayout(bar);
    h->setContentsMargins(14, 8, 8, 8);
    auto *text = new QLabel(QStringLiteral("<b>%1</b><br>%2").arg(title.toHtmlEscaped(), line.toHtmlEscaped()));
    text->setWordWrap(true);
    h->addWidget(text, 1);
    auto *openBtn = new QPushButton(QCoreApplication::translate("MainWindow", "Open"));
    QObject::connect(openBtn, &QPushButton::clicked, ctx, open);
    h->addWidget(openBtn);
    auto *closeBtn = new QToolButton;
    closeBtn->setIcon(symbol(QStringLiteral("close")));
    closeBtn->setToolTip(QCoreApplication::translate("MainWindow", "Close"));
    closeBtn->setAutoRaise(true);
    QObject::connect(closeBtn, &QToolButton::clicked, ctx, close);
    h->addWidget(closeBtn);
    return bar;
}

// A month's name in the user's language, standalone ("November").
QString monthName(int month) { return QLocale().standaloneMonthName(qBound(1, month, 12)); }

// A horizontal rail of cards (icon mode, one row).
QListWidget *makeRail(int icon) {
    auto *rail = new QListWidget;
    rail->setViewMode(QListView::IconMode);
    rail->setFlow(QListView::LeftToRight);
    rail->setWrapping(false);
    rail->setIconSize(QSize(icon, icon));
    rail->setGridSize(QSize(icon + 32, icon + 58));
    rail->setResizeMode(QListView::Fixed);
    rail->setMovement(QListView::Static);
    rail->setWordWrap(true);
    rail->setFixedHeight(icon + 82);
    rail->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    rail->setHorizontalScrollBarPolicy(Qt::ScrollBarAsNeeded);
    return rail;
}

} // namespace

// appIcon is declared in mainwindow.h for main.cpp too: defined outside the unnamed namespace.
QIcon appIcon() { return drawAppIcon(); }

// ---------------------------------------------------------------------------

MainWindow::MainWindow(QWidget *parent) : QMainWindow(parent) {
    setWindowTitle("Purple Disc");
    setWindowIcon(appIcon());
    setMinimumSize(900, 600);
    QApplication::setStyle(new GlassStyle); // the material on the menus; set before any widget

    // Identify this front-end on the LAN for Purple Disc Connect (discovery +
    // /whoami). Must run before DZInit; "kde" maps to a "Linux" device type.
    {
        QByteArray client = "kde";
        QByteArray device = "Purple Disc (KDE)";
        DZSetClientInfo(cstr(client), cstr(device));
    }

    // Load persisted settings (config dir lives alongside arl.txt).
    const QString cfg = settingsPath();
    QDir().mkpath(QFileInfo(cfg).absolutePath());
    m_closeToTray = SettingsDialog::loadCloseToTray(cfg);
    m_trackNotify = SettingsDialog::loadTrackNotify(cfg);

    // The "Up next" dock is added to the QMainWindow before the menu so the View
    // menu can expose its toggle action.
    buildQueueDock();
    buildMenu();
    buildSidebar();

    m_stack = new QStackedWidget;
    m_stack->addWidget(buildHomePage());            // index 0
    m_stack->addWidget(buildTracksPage());          // index 1
    m_stack->addWidget(buildPlaylistsPage());       // index 2
    m_stack->addWidget(buildSearchPage());          // index 3
    m_stack->addWidget(buildLyricsPage());          // index 4
    m_stack->addWidget(buildArtistPage());          // index 5
    m_stack->addWidget(buildChartsPage());          // index 6
    m_stack->addWidget(buildPodcastsPage());        // index 7
    m_stack->addWidget(buildPodcastEpisodesPage()); // index 8
    m_stack->addWidget(buildHistoryPage());         // index 9
    m_stack->addWidget(buildStatsPage());           // index 10
    m_stack->addWidget(buildMonthsPage());          // index 11
    m_stack->addWidget(buildTogetherPage());        // index 12
    m_stack->addWidget(buildAlbumsPage());          // index 13
    m_stack->addWidget(buildFavoritesPage());       // index 14: the favorite albums or artists

    auto *split = new QSplitter(Qt::Horizontal);
    split->addWidget(m_sidebar);
    split->addWidget(m_stack);
    split->setStretchFactor(1, 1);
    split->setSizes({200, 800});

    auto *central = new QWidget;
    auto *v = new QVBoxLayout(central);
    v->setContentsMargins(0, 0, 0, 0);
    v->setSpacing(0);
    v->addWidget(split, 1);
    v->addWidget(buildTransport());
    m_centralLayout = v; // update banner inserts itself at row 0, above the splitter

    // The whole app lives in a top-level stack so the No-Internet retry page can
    // take over the window (without tearing down the live widgets) on an offline
    // login, then hand back to the app on a successful retry (see showNoInternet).
    m_rootStack = new QStackedWidget;
    m_rootStack->addWidget(central);   // index 0: the app
    setCentralWidget(m_rootStack);

    // One GUI-thread poll drives the seek bar, the play/pause icon and auto-advance; each
    // poll schedules the next (pollDelay). Only cheap, non-blocking DZ* reads happen here.
    m_poll = new QTimer(this);
    m_poll->setSingleShot(true);
    connect(m_poll, &QTimer::timeout, this, [this] {
        tick();
        if (!m_loggedIn)
            return;
        if (const int d = pollDelay(); d > 0)
            m_poll->start(d);
        else
            waitForChange();
    });

    setupMpris();   // session-bus media controls / now-playing
    setupTray();    // background playback + close-to-tray
    checkForUpdates(); // once per launch, background, non-intrusive (no login needed)

    statusBar()->showMessage(tr("Logging in…"));
    // Defer to the event loop: startLogin() may exec() the modal login dialog,
    // and running that nested loop from inside the constructor (before the main
    // window is shown / app.exec() runs) blocks construction so no window ever
    // appears. singleShot(0) fires it after the window is up.
    QTimer::singleShot(0, this, &MainWindow::startLogin);
    nameIconButtons(this); // a screen reader says an icon button's tooltip
}

// Worker lambdas capture `this` and post results back with
// QMetaObject::invokeMethod(this, ...), but this window is a stack object in
// purpledisc_run destroyed the moment app.exec() returns — drain both pools
// before the memory (and, in the dlopen'd launcher case, the code) goes away.
// Results already queued to the dead event loop are purged by ~QObject.
MainWindow::~MainWindow() {
    m_artPool.waitForDone();
    m_queuePool.waitForDone();
    QThreadPool::globalInstance()->waitForDone();
}

// ---- OS integration: MPRIS, tray, settings --------------------------------

QString MainWindow::settingsPath() const {
    // Live next to arl.txt under the app config dir (<config>/purpledisc).
    return configHome() + "/purpledisc/settings.ini";
}

// Register on the session bus and wire every MPRIS command to MainWindow's own
// existing transport handlers — no playback logic is duplicated here.
void MainWindow::setupMpris() {
    m_mpris = new MprisController(this);
    if (!m_mpris->registerOnBus()) {
        // No usable session bus (e.g. headless) — degrade silently.
        return;
    }
    m_mpris->setPositionSource([] { return qint64(DZPositionMS()); });
    connect(m_mpris, &MprisController::playPauseRequested, this, &MainWindow::togglePause);
    connect(m_mpris, &MprisController::nextRequested,      this, &MainWindow::next);
    connect(m_mpris, &MprisController::prevRequested,      this, &MainWindow::prev);
    // Transport commands become blocking HTTP requests (15 s timeout) when
    // routed to a Connect device — keep them off the GUI thread like every
    // other blocking DZ call.
    connect(m_mpris, &MprisController::playRequested,  this,
            [this] { command([] { DZResume(); }); });
    connect(m_mpris, &MprisController::pauseRequested, this,
            [this] { command([] { DZPause(); }); });
    connect(m_mpris, &MprisController::stopRequested,  this,
            [this] { command([] { DZStop(); }); });
    connect(m_mpris, &MprisController::seekRequested, this, [this](qlonglong offUs) {
        // MPRIS Seek is relative (µs); the engine seeks to an absolute ms, within the track.
        qint64 target = qMax<qint64>(0, DZPositionMS() + offUs / 1000);
        if (m_mpris->lengthMs() > 0 && target > m_mpris->lengthMs()) {
            next(); // past the end: the next track, as the specification says
            return;
        }
        command([target] { DZSeek(target); });
        m_mpris->notifySeeked(target);
    });
    connect(m_mpris, &MprisController::setPositionRequested, this, [this](qlonglong posUs) {
        const qint64 ms = qMax<qint64>(0, posUs / 1000);
        command([ms] { DZSeek(ms); });
        m_mpris->notifySeeked(ms);
    });
    connect(m_mpris, &MprisController::volumeChangeRequested, this, [this](double v) {
        m_vol->setValue(static_cast<int>(qRound(qBound(0.0, v, 1.0) * 100)));
    });
    connect(m_mpris, &MprisController::raiseRequested, this, [this] {
        showNormal();
        raise();
        activateWindow();
    });
    connect(m_mpris, &MprisController::quitRequested, this, &MainWindow::quitApp);
}

// A tray icon keeps the app reachable while the window is hidden and playback
// continues in the background. Only created when a system tray is available.
void MainWindow::setupTray() {
    if (!QSystemTrayIcon::isSystemTrayAvailable())
        return;
    m_tray = new QSystemTrayIcon(appIcon(), this);
    m_tray->setToolTip(QStringLiteral("Purple Disc"));

    auto *menu = new QMenu(this);
    auto *restore = menu->addAction(tr("Show Purple Disc"));
    connect(restore, &QAction::triggered, this, [this] {
        showNormal();
        raise();
        activateWindow();
    });
    menu->addSeparator();
    auto *quit = menu->addAction(tr("Quit"));
    connect(quit, &QAction::triggered, this, &MainWindow::quitApp);
    m_tray->setContextMenu(menu);

    connect(m_tray, &QSystemTrayIcon::activated, this,
            [this](QSystemTrayIcon::ActivationReason reason) {
                if (reason == QSystemTrayIcon::Trigger ||
                    reason == QSystemTrayIcon::DoubleClick) {
                    if (isVisible()) {
                        hide();
                    } else {
                        showNormal();
                        raise();
                        activateWindow();
                    }
                }
            });
    m_tray->show();
}

void MainWindow::openSettings() {
    // Enumerate output devices (local hardware enumeration — not network) and the
    // engine's currently selected device, then hand both to the dialog.
    QVector<AudioDevice> devices;
    QString curDevice;
    if (m_loggedIn) {
        const QJsonObject obj =
            QJsonDocument::fromJson(takeJson(DZAudioDevicesJSON())).object();
        for (const QJsonValue &v : obj.value("devices").toArray()) {
            const QJsonObject d = v.toObject();
            AudioDevice dev;
            dev.id        = d.value("id").toString();
            dev.name      = d.value("name").toString();
            dev.isDefault = d.value("isDefault").toBool();
            devices.push_back(dev);
        }
        if (char *c = DZCurrentAudioDevice()) {
            curDevice = QString::fromUtf8(c);
            DZFree(c);
        }
    }

    SettingsDialog dlg(settingsPath(), devices, curDevice, m_premium, this);
    connect(&dlg, &SettingsDialog::qualityChanged, this, &MainWindow::applyQuality);
    connect(&dlg, &SettingsDialog::replayGainChanged, this, &MainWindow::applyReplayGain);
    connect(&dlg, &SettingsDialog::closeToTrayChanged, this,
            [this](bool on) { m_closeToTray = on; });
    connect(&dlg, &SettingsDialog::trackNotifyChanged, this, [this](bool on) { m_trackNotify = on; });
    connect(&dlg, &SettingsDialog::outputDeviceChanged, this, &MainWindow::applyAudioDevice);
    connect(&dlg, &SettingsDialog::gaplessChanged, this, &MainWindow::applyGapless);
    connect(&dlg, &SettingsDialog::privateChanged, this, &MainWindow::setPrivate);
    connect(&dlg, &SettingsDialog::crossfadeChanged, this, &MainWindow::applyCrossfade);
    connect(&dlg, &SettingsDialog::offlineModeChanged, this, [this](bool on) {
        DZSetOfflineMode(on ? 1 : 0);
        if (!on && m_offline)
            startLogin(); // signed in offline: off signs in again
    });
    connect(&dlg, &SettingsDialog::offlineMusicRequested, this, [this](QWidget *p) { openOfflineMusic(p); });
    connect(&dlg, &SettingsDialog::downloadsRequested, this, [this](QWidget *p) { openDownloads(p); });
    bool out = false;
    connect(&dlg, &SettingsDialog::signOutRequested, this, [&out] { out = true; });
    dlg.exec();
    if (out)
        signOut();
}

// Sign out: the engine's session ends (off the UI thread: it may wait for a Connect device),
// the saved session goes and, once the session has ended, the sign-in shows. The sign-in helper's web profile keeps no
// cookies (Qt's default profile is off the record), so there are none to clear.
void MainWindow::signOut() {
    if (QMessageBox::question(this, tr("Sign out"), tr("Sign out this device?")) != QMessageBox::Yes)
        return;
    m_loggedIn = false;
    DZForgetArl();
    resetAccountView(); // the account's lists, queue, now playing and banners go with it
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self] {
        DZLogout();
        QMetaObject::invokeMethod(qApp, [self] { if (self) self->promptLogin(); }, Qt::QueuedConnection);
    });
}

// Phone Remote: a modal dialog with an enable toggle. When on, shows a 512×512
// QR PNG (from DZWebRemoteQRPNG — rendered via QPixmap::loadFromData, the same
// path used for cover-art bytes), the 6-digit pairing code (large, monospace,
// accent color) and the URL (selectable text). All values come from
// DZWebRemoteInfoJSON, which is re-read on every toggle so the display is always
// current. Disabled by default; LAN-only; no data leaves the local network.
void MainWindow::openPhoneRemote() {
    QDialog dlg(this);
    dlg.setWindowTitle(tr("Phone remote"));
    dlg.setMinimumWidth(360);
    auto *v = new QVBoxLayout(&dlg);
    v->setSpacing(10);

    auto *toggle = new QCheckBox(tr("Enable phone remote"));
    v->addWidget(toggle);

    // Container for QR / code / URL — shown only when the remote is enabled.
    auto *remoteBox = new QWidget;
    auto *rv = new QVBoxLayout(remoteBox);
    rv->setContentsMargins(0, 8, 0, 0);
    rv->setSpacing(8);

    // QR image: 200×200 display of the 512×512 PNG from DZWebRemoteQRPNG.
    auto *qrLabel = new QLabel;
    qrLabel->setAlignment(Qt::AlignHCenter | Qt::AlignVCenter);
    qrLabel->setFixedSize(200, 200);
    rv->addWidget(qrLabel, 0, Qt::AlignHCenter);

    // Six-digit pairing code: large, monospace, Deezer accent.
    auto *codeLabel = new QLabel;
    codeLabel->setAlignment(Qt::AlignHCenter);
    {
        QFont f = codeLabel->font();
        f.setFamily(QStringLiteral("Monospace"));
        f.setStyleHint(QFont::Monospace);
        f.setFixedPitch(true);
        f.setPointSize(f.pointSize() + 10);
        f.setBold(true);
        codeLabel->setFont(f);
    }
    codeLabel->setStyleSheet(QString("color:%1;").arg(kAccent));
    rv->addWidget(codeLabel, 0, Qt::AlignHCenter);

    // URL text: selectable so the user can copy it manually.
    auto *urlLabel = new QLabel;
    urlLabel->setAlignment(Qt::AlignHCenter);
    urlLabel->setTextInteractionFlags(Qt::TextSelectableByMouse);
    urlLabel->setWordWrap(true);
    rv->addWidget(urlLabel, 0, Qt::AlignHCenter);

    auto *hint = new QLabel(
        tr("Scan with your phone (same Wi-Fi), then enter the code."));
    hint->setAlignment(Qt::AlignHCenter);
    hint->setWordWrap(true);
    rv->addWidget(hint, 0, Qt::AlignHCenter);

    v->addWidget(remoteBox);

    auto *bb = new QDialogButtonBox(QDialogButtonBox::Close);
    v->addWidget(bb);
    connect(bb, &QDialogButtonBox::rejected, &dlg, &QDialog::reject);

    // Read DZWebRemoteInfoJSON + DZWebRemoteQRPNG and update all widgets.
    // Called on open (to reflect the engine's current state) and on every toggle.
    auto refreshInfo = [&]() {
        const QByteArray infoJson = takeJson(DZWebRemoteInfoJSON());
        const QJsonObject info = QJsonDocument::fromJson(infoJson).object();
        const bool on = info.value("enabled").toBool();
        remoteBox->setVisible(on);
        if (on) {
            codeLabel->setText(info.value("code").toString());
            urlLabel->setText(info.value("url").toString());
            // Load the QR PNG directly from raw bytes — same path as cover-art
            // loading (DZFetch → QImage::fromData), just without the network fetch.
            int qrLen = 0;
            unsigned char *qrData = DZWebRemoteQRPNG(&qrLen);
            if (qrData && qrLen > 0) {
                const QByteArray pngBytes(reinterpret_cast<const char *>(qrData), qrLen);
                QPixmap qrPix;
                if (qrPix.loadFromData(pngBytes, "PNG") && !qrPix.isNull()) {
                    const qreal dpr = qrLabel->devicePixelRatioF();
                    qrPix = qrPix.scaled(QSize(200, 200) * dpr, Qt::KeepAspectRatio, Qt::SmoothTransformation);
                    qrPix.setDevicePixelRatio(dpr);
                    qrLabel->setPixmap(qrPix);
                }
                DZFreeBytes(qrData);
            }
        }
        dlg.adjustSize();
    };

    // Seed the toggle from the engine's current state. Connect the signal only
    // after seeding so the handler doesn't fire on the programmatic setChecked.
    {
        const QByteArray j = takeJson(DZWebRemoteInfoJSON());
        toggle->setChecked(
            QJsonDocument::fromJson(j).object().value("enabled").toBool());
    }
    connect(toggle, &QCheckBox::toggled, &dlg, [&](bool on) {
        DZWebRemoteSetEnabled(on ? 1 : 0);
        refreshInfo();
    });
    refreshInfo(); // initial render (seeds QR/code/URL or hides the box)

    dlg.exec();
}

// Once-per-launch GitHub release check. Called directly from the constructor —
// safe because the actual work runs on a QtConcurrent worker thread, so this
// returns immediately and never blocks startup. Never downloads or installs
// anything. Silent on a network failure or when already up to date; only
// surfaces a banner when a newer release actually exists. Doesn't need a
// logged-in client.
void MainWindow::checkForUpdates() {
    QThreadPool::globalInstance()->start([this] {
        const QByteArray j = takeJson(DZCheckUpdateJSON());
        QMetaObject::invokeMethod(this, [this, j] {
            const QJsonObject o = QJsonDocument::fromJson(j).object();
            if (!o.value("hasUpdate").toBool())
                return; // up to date, draft/prerelease, or the check failed
            showUpdateBanner(o.value("latest").toString(),
                            o.value("url").toString(),
                            o.value("notes").toString());
        });
    });
}

// A small dismissible bar across the top of the window: "Purple Disc <latest>
// available" plus a Download button that opens the GitHub release page in the
// user's browser (QDesktopServices — no in-app download/install). Inserted at
// the top of the central layout, above the sidebar/content splitter.
void MainWindow::showUpdateBanner(const QString &latest, const QString &url,
                                  const QString &notes) {
    if (m_updateBanner || !m_centralLayout)
        return; // already showing, or the window isn't built yet

    auto *bar = new QFrame;
    bar->setStyleSheet(QString(
        "QFrame{background:%1;} QLabel{color:white;} "
        "QPushButton{background:white;color:%1;border-radius:6px;padding:3px 12px;} "
        "QToolButton{color:white;border:none;font-weight:bold;padding:0 4px;}")
        .arg(kAccent));
    auto *h = new QHBoxLayout(bar);
    h->setContentsMargins(14, 6, 8, 6);

    auto *label = new QLabel(tr("Purple Disc %1 available").arg(latest));
    h->addWidget(label);
    h->addStretch(1);

    if (!notes.isEmpty()) {
        auto *notesBtn = new QPushButton(tr("Release notes"));
        connect(notesBtn, &QPushButton::clicked, this, [this, latest, notes] {
            QMessageBox::information(this, QStringLiteral("Purple Disc %1").arg(latest), notes);
        });
        h->addWidget(notesBtn);
    }

    auto *download = new QPushButton(tr("Download"));
    connect(download, &QPushButton::clicked, this,
            [url] { QDesktopServices::openUrl(QUrl(url)); });
    h->addWidget(download);

    auto *dismiss = new QToolButton;
    dismiss->setIcon(symbol(QStringLiteral("close")));
    dismiss->setAutoRaise(true);
    connect(dismiss, &QToolButton::clicked, this, [this] {
        if (m_updateBanner) {
            m_updateBanner->deleteLater();
            m_updateBanner = nullptr;
        }
    });
    h->addWidget(dismiss);

    m_centralLayout->insertWidget(0, bar);
    m_updateBanner = bar;
}

// Parse DZAccountJSON {name,offer,canHq,canHifi,premium,loggedIn} into the cached
// tier fields used by the About box, status bar, the quality entitlement note and
// the Free-account block (premium=false ⇒ can't stream on-demand).
void MainWindow::applyAccount(const QByteArray &json) {
    const QJsonObject o = QJsonDocument::fromJson(json).object();
    m_accountName  = o.value("name").toString();
    m_accountOffer = o.value("offer").toString();
    m_premium      = o.value("premium").toBool();
    m_haveAccount  = o.value("loggedIn").toBool() || !m_accountName.isEmpty();
}

void MainWindow::applyQuality(int level) {
    DZSetQuality(level);
    m_quality = DZQuality(); // capped at the account's plan
    const QString names[] = {tr("Normal (MP3 128)"), tr("High (MP3 320)"),
                             tr("HiFi (FLAC)")};
    statusBar()->showMessage(tr("Quality: %1").arg(names[m_quality]), 4000);
}

void MainWindow::applyReplayGain(bool on) {
    DZSetReplayGain(on ? 1 : 0);
    statusBar()->showMessage(on ? tr("ReplayGain: on")
                                : tr("ReplayGain: off"), 3000);
}

// Switching the output device reinitialises the audio backend, which can briefly
// block — do it off the GUI thread.
void MainWindow::applyAudioDevice(const QString &deviceId) {
    const QByteArray idb = deviceId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb] {
        const int ok = DZSetAudioDevice(cstr(idb));
        QMetaObject::invokeMethod(this, [this, ok] {
            statusBar()->showMessage(ok ? tr("Output device changed")
                                        : tr("Couldn't change output device"),
                                     3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::applyGapless(bool on) {
    m_gapless = on;
    DZSetGapless(on ? 1 : 0);
    statusBar()->showMessage(on ? tr("Gapless: on")
                                : tr("Gapless: off"), 3000);
    // Keep the next-track preload in sync with the new setting.
    preloadNext();
}

void MainWindow::applyCrossfade(int ms) {
    m_crossfadeMs = ms;
    DZSetCrossfadeMS(ms);
    statusBar()->showMessage(ms > 0
        ? tr("Crossfade: %1s").arg(ms / 1000)
        : tr("Crossfade: off"), 3000);
    preloadNext();
}

void MainWindow::quitApp() {
    m_forceQuit = true;
    if (m_tray)
        m_tray->hide();
    close();
}

// Honor the close-to-tray setting: hide to the tray and keep the engine
// playing, unless the user explicitly chose Quit.
// Out of sight (minimized, or hidden to the tray) the engine plays from a ring in C filled a
// few seconds ahead instead of entering Go at every audio callback, and runs on one thread;
// in sight again it goes back at once (DZSetBackground).
void MainWindow::syncBackground() {
    const bool bg = !isVisible() || isMinimized();
    if (bg == m_background)
        return;
    m_background = bg;
    DZSetBackground(bg ? 1 : 0);
    if (!bg)
        pollSoon();
}

void MainWindow::changeEvent(QEvent *event) {
    QMainWindow::changeEvent(event);
    if (event->type() == QEvent::WindowStateChange)
        syncBackground();
}

void MainWindow::showEvent(QShowEvent *event) {
    QMainWindow::showEvent(event);
    syncBackground();
}

void MainWindow::hideEvent(QHideEvent *event) {
    QMainWindow::hideEvent(event);
    syncBackground();
}

void MainWindow::closeEvent(QCloseEvent *event) {
    if (!m_forceQuit && m_closeToTray && m_tray) {
        hide();
        event->ignore();
        if (!m_trayHintShown) {
            m_tray->showMessage(QStringLiteral("Purple Disc"),
                                tr("Still playing in the background."),
                                appIcon(), 4000);
            m_trayHintShown = true;
        }
        return;
    }
    // DZStop is a blocking HTTP request when routed to a Connect device — run
    // it on a worker; the destructor drains the pool before the engine goes.
    QThreadPool::globalInstance()->start([] { DZStop(); });
    QMainWindow::closeEvent(event);
    qApp->quit();
}

// ---- menu -----------------------------------------------------------------

void MainWindow::buildMenu() {
    auto *file = menuBar()->addMenu(tr("&File"));
    // Reachable even when already auto-logged-in from a stored ARL — opens the
    // Deezer web-login dialog on demand (sign in / switch account).
    auto *login = file->addAction(tr("&Log in / Switch account…"));
    connect(login, &QAction::triggered, this, [this] { promptLogin(); });
    // The Family plan's members, shown with two or more; the one listening now is checked.
    m_whoMenu = file->addMenu(tr("Who's listening?"));
    m_whoMenu->menuAction()->setVisible(false);
    connect(m_whoMenu, &QMenu::aboutToShow, this, [this] {
        m_whoMenu->clear();
        for (const QJsonValue &v : QJsonDocument::fromJson(m_profiles).array()) {
            const QJsonObject p = v.toObject();
            auto *a = m_whoMenu->addAction(p.value("name").toString());
            a->setCheckable(true);
            a->setChecked(p.value("current").toBool());
            const QString id = p.value("userId").toString();
            if (!a->isChecked())
                connect(a, &QAction::triggered, this, [this, id] { switchProfile(id); });
        }
    });
    file->addSeparator();
    auto *settings = file->addAction(tr("&Settings…"));
    settings->setShortcut(QKeySequence::Preferences);
    connect(settings, &QAction::triggered, this, &MainWindow::openSettings);
    auto *phoneRemote = file->addAction(tr("Phone &Remote…"));
    connect(phoneRemote, &QAction::triggered, this, &MainWindow::openPhoneRemote);
    file->addSeparator();
    auto *quit = file->addAction(tr("&Quit"));
    quit->setShortcut(QKeySequence::Quit);
    connect(quit, &QAction::triggered, this, &MainWindow::quitApp);

    auto *edit = menuBar()->addMenu(tr("Edit"));
    auto *search = edit->addAction(tr("Search"));
    search->setShortcut(QKeySequence::Find);
    connect(search, &QAction::triggered, this, [this] {
        // A list the engine keeps (the tracks page, the history): its own filter.
        if (m_stack->currentIndex() == 1 && !m_listKey.isEmpty()) {
            m_listFilter->setFocus();
            return;
        }
        if (m_stack->currentIndex() == 9) {
            m_historyFilter->setFocus();
            return;
        }
        // Selecting the sidebar row performs the normal page transition and
        // focuses the search field in onSidebarChanged().
        selectSidebar(4);
    });

    // Ctrl+L likes or unlikes the playing track, as in the other apps.
    auto *likeNow = edit->addAction(tr("Like"));
    likeNow->setShortcut(QKeySequence(QStringLiteral("Ctrl+L")));
    connect(likeNow, &QAction::triggered, this, &MainWindow::toggleLikeCurrent);

    auto *view = menuBar()->addMenu(tr("&View"));
    // QDockWidget's own toggle action: checked mirrors visibility, and it
    // shows/hides the dock. Give it a friendlier label + shortcut.
    QAction *q = m_queueDock->toggleViewAction();
    q->setText(tr("&Up next queue"));
    q->setShortcut(QKeySequence(QStringLiteral("Ctrl+U")));
    view->addAction(q);
    // Ctrl+Shift+L opens the playing track's lyrics, as in the other apps.
    auto *lyrics = view->addAction(tr("Lyrics"));
    lyrics->setShortcut(QKeySequence(QStringLiteral("Ctrl+Shift+L")));
    connect(lyrics, &QAction::triggered, this, &MainWindow::openLyrics);
    // The private session (off at every start): nothing played is recorded.
    m_privateAct = view->addAction(symbol(QStringLiteral("visibility_off")), tr("Private session"));
    m_privateAct->setCheckable(true);
    m_privateAct->setShortcut(QKeySequence(QStringLiteral("Ctrl+Shift+P")));
    connect(m_privateAct, &QAction::toggled, this, &MainWindow::setPrivate);
    auto *clearQueue = view->addAction(tr("Clear queue"));
    connect(clearQueue, &QAction::triggered, this, &MainWindow::queueClear);
    auto *recap = view->addAction(tr("My Deezer Year"));
    connect(recap, &QAction::triggered, this, &MainWindow::openRecap);

    // The notification center: a bell in the menu bar's corner, its badge the notifications
    // since the last look.
    m_inboxBtn = new QToolButton;
    m_inboxBtn->setAutoRaise(true);
    connect(m_inboxBtn, &QToolButton::clicked, this, &MainWindow::openInbox);
    menuBar()->setCornerWidget(m_inboxBtn, Qt::TopRightCorner);
    setInboxCount(0);

    auto *help = menuBar()->addMenu(tr("&Help"));
    auto *about = help->addAction(tr("&About Purple Disc"));
    connect(about, &QAction::triggered, this, [this] {
        QString text =
            QStringLiteral("<h3>Purple Disc for Deezer 4.0.0</h3><p>") +
            tr("A Deezer client for the desktop.") + QStringLiteral("</p>");
        // Show the signed-in account tier (from DZAccountJSON) when available.
        if (m_haveAccount && !m_accountName.isEmpty())
            text += tr("<p>Signed in as <b>%1</b> · %2</p>")
                        .arg(m_accountName.toHtmlEscaped(),
                             m_accountOffer.toHtmlEscaped());
        text += tr("<p>By <b>Scharkenberg</b>, based on OpenDeezer by Cycl0o0.<br>Licensed under <b>AGPL-3.0</b>.</p>");
        text += QStringLiteral("<p><small>Code from FAAD2 is copyright (c) Nero AG, www.nero.com (GPL-2.0-or-later).</small></p>"); // fixed legal text, not translated
        QMessageBox::about(this, tr("About Purple Disc"), text);
    });
}

// ---- sidebar --------------------------------------------------------------

static QString engineText(const QByteArray &key); // the engine's sentence, below
static int keptSort(const QByteArray &list);       // a list's kept sort, below

void MainWindow::buildSidebar() {
    m_sidebar = new QListWidget;
    m_sidebar->setMaximumWidth(240);
    m_sidebar->setIconSize(QSize(18, 18));
    // The groups every host shares: Home and Search, Library (what the account keeps), Discover
    // (what Deezer offers). Each row carries its page's number (Qt::UserRole); a heading is a
    // row that cannot be selected, which keyboard moves skip.
    auto page = [this](const QString &icon, const QString &text, int id) {
        auto *it = new QListWidgetItem(symbol(icon), text);
        it->setData(Qt::UserRole, id);
        m_sidebar->addItem(it);
    };
    auto heading = [this](const QString &text) {
        auto *it = new QListWidgetItem(text.toUpper());
        it->setFlags(Qt::NoItemFlags);
        QFont f = m_sidebar->font();
        f.setBold(true);
        f.setPointSizeF(f.pointSizeF() * 0.85);
        it->setFont(f);
        it->setData(Qt::UserRole, -1);
        it->setData(Qt::AccessibleDescriptionRole, text);
        m_sidebar->addItem(it);
    };
    page(QStringLiteral("home"), tr("Home"), 0);
    page(QStringLiteral("search"), tr("Search"), 4);
    heading(tr("Library"));
    page(QStringLiteral("favorite"), tr("Liked Songs"), 1);
    page(QStringLiteral("queue_music"), tr("Playlists"), 3);
    page(QStringLiteral("album"), tr("Albums"), 11);
    page(QStringLiteral("artist"), tr("Artists"), 12);
    page(QStringLiteral("podcasts"), tr("Podcasts"), 6);
    page(QStringLiteral("download"), tr("Offline"), 13);
    page(QStringLiteral("history"), tr("Recently played"), 7);
    page(QStringLiteral("star"), engineText("recapsTitle"), 9);
    heading(tr("Discover"));
    page(QStringLiteral("bolt"), QStringLiteral("Flow"), 2);
    page(QStringLiteral("bar_chart"), tr("Charts"), 5);
    page(QStringLiteral("radio"), tr("Live radio"), 8);
    page(QStringLiteral("group"), tr("Music Together"), 10);
    // The sidebar stops at 240 px: a label cut there shows itself in full on hover.
    for (int i = 0; i < m_sidebar->count(); ++i)
        m_sidebar->item(i)->setToolTip(m_sidebar->item(i)->text());
    connect(m_sidebar, &QListWidget::currentRowChanged, this, &MainWindow::onSidebarChanged);
}

// Selects the sidebar row of a page (its Qt::UserRole number).
void MainWindow::selectSidebar(int pageId) {
    for (int i = 0; i < m_sidebar->count(); ++i)
        if (m_sidebar->item(i)->data(Qt::UserRole).toInt() == pageId) {
            m_sidebar->setCurrentRow(i);
            return;
        }
}

void MainWindow::onSidebarChanged(int row) {
    QListWidgetItem *item = row >= 0 ? m_sidebar->item(row) : nullptr;
    // Another page: a list, a chart, a podcast still loading for the page left does not take over.
    ++m_listGen;
    ++m_pageGen;
    switch (item ? item->data(Qt::UserRole).toInt() : -1) {
    case 0:                                 // Home
        m_stack->setCurrentIndex(0);
        loadHome();
        break;
    case 1:                                 // Liked Songs
        m_stack->setCurrentIndex(1);
        loadFavorites();
        break;
    case 2:                                 // Flow — shares the track table
        m_stack->setCurrentIndex(1);
        loadFlow();
        break;
    case 3:                                 // Playlists
        m_stack->setCurrentIndex(2);
        loadPlaylists();
        break;
    case 4:                                 // Search
        m_stack->setCurrentIndex(3);
        if (m_searchEdit)
            m_searchEdit->setFocus();
        break;
    case 5:                                 // Charts
        m_stack->setCurrentIndex(6);
        loadCharts();
        break;
    case 6:                                 // Podcasts: the favorite ones until a search
        m_stack->setCurrentIndex(7);
        if (m_podcastSearchEdit) {
            m_podcastSearchEdit->setFocus();
            if (m_podcastSearchEdit->text().trimmed().isEmpty())
                loadFavoritePodcasts();
        }
        break;
    case 7:                                 // Recently played + listening stats
        m_stack->setCurrentIndex(9);
        loadHistory();
        break;
    case 8:                                 // Live radio — shares the track table
        m_stack->setCurrentIndex(1);
        loadRadio();
        break;
    case 9:                                 // My Deezer Month
        m_stack->setCurrentIndex(11);
        loadMonths();
        break;
    case 10:                                // Music Together
        m_stack->setCurrentIndex(12);
        loadGroups();
        break;
    case 11:                                // the favorite albums
    case 12:                                // the favorite artists
        m_stack->setCurrentIndex(14);
        loadFavoriteList(item->data(Qt::UserRole).toInt() == 11 ? QStringLiteral("album") : QStringLiteral("artist"));
        break;
    case 13:                                // Offline: the music kept on this computer
        openOfflineMusic(this);
        break;
    default:
        break;
    }
}

// ---- pages ----------------------------------------------------------------

// Home: the Discovery Home landing page. Wrapped in a QScrollArea so it scrolls
// when the window is short. Built once; data is populated by loadHome() each time
// the page becomes visible (the greeting is also refreshed for the time of day).
QWidget *MainWindow::buildHomePage() {
    auto *scroll = new QScrollArea;
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);

    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    v->setContentsMargins(20, 20, 20, 20);
    v->setSpacing(18);

    // --- Time-based greeting (large, bold) ---
    {
        const int h = QTime::currentTime().hour();
        const QString greet = h < 12 ? tr("Good morning")
                            : h < 18 ? tr("Good afternoon")
                                     : tr("Good evening");
        m_homeGreeting = new QLabel(greet);
        setType(m_homeGreeting, Type::Page);
        m_homeGreeting->setStyleSheet(QString("color:%1;").arg(kAccent));
    }
    v->addWidget(m_homeGreeting);

    // --- Quick-pick row: Liked Songs · Flow · Charts · Podcasts ---
    // Each button triggers the same sidebar action the nav items already use, so
    // the sidebar selection stays in sync.
    {
        auto *sectionLabel = new QLabel(tr("Quick pick"));
        setType(sectionLabel, Type::Section);
        v->addWidget(sectionLabel);

        struct QuickCard { const char *icon; QString label; int sidebarRow; };
        const QuickCard kQuickCards[] = {
            { "favorite", tr("Liked Songs"), 1 },
            { "bolt", QStringLiteral("Flow"), 2 }, // a brand, never translated
            { "bar_chart", tr("Charts"), 5 },
            { "podcasts", tr("Podcasts"), 6 },
        };
        auto *row = new QHBoxLayout;
        row->setSpacing(12);
        for (const QuickCard &c : kQuickCards) {
            auto *btn = new QPushButton(symbol(QString::fromLatin1(c.icon), Qt::white), c.label);
            btn->setIconSize(QSize(18, 18));
            btn->setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
            btn->setMinimumHeight(48);
            btn->setStyleSheet(QStringLiteral(
                "QPushButton{"
                "  background:#2A1840;"
                "  color:#FFFFFF;"
                "  border-radius:8px;"
                "  font-weight:bold;"
                "  font-size:13px;"
                "  padding:8px 14px;"
                "}"
                "QPushButton:hover{"
                "  background:#A238FF;"
                "}"));
            const int row_ = c.sidebarRow;
            connect(btn, &QPushButton::clicked, this, [this, row_] {
                selectSidebar(row_);
            });
            row->addWidget(btn);
        }
        v->addLayout(row);
    }

    // --- Flow's moods and genres (filled by loadHome), each one click as Flow, then the tuner ---
    {
        auto *scroll = new QScrollArea;
        scroll->setFrameShape(QFrame::NoFrame);
        scroll->setWidgetResizable(true);
        scroll->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        scroll->setFixedHeight(46);
        m_homeFlows = new QWidget;
        new QHBoxLayout(m_homeFlows);
        m_homeFlows->layout()->setContentsMargins(0, 0, 0, 0);
        scroll->setWidget(m_homeFlows);
        v->addWidget(scroll);
    }

    // --- Deezer's web features: the music quizzes and the AI playlist, as two glass tiles ---
    {
        auto *row = new QHBoxLayout;
        row->setSpacing(12);
        struct Tile { const char *kind; const char *icon; QString title, text; };
        const Tile tiles[] = {
            {"quiz", "quiz", tr("Music quizzes"), tr("Test your music knowledge!")},
            {"aiplaylist", "wand_stars", tr("Playlist with AI"), tr("Generate a playlist with words")},
        };
        for (const Tile &t : tiles) {
            auto *plate = new Glass;
            auto *pv = new QVBoxLayout(plate);
            pv->setContentsMargins(4, 4, 4, 4);
            auto *btn = new QPushButton(symbol(QString::fromLatin1(t.icon)), t.title + QLatin1Char('\n') + t.text);
            btn->setIconSize(QSize(24, 24));
            btn->setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Preferred);
            btn->setStyleSheet(QStringLiteral("QPushButton{text-align:left;padding:8px 10px;font-weight:600;border:none;border-radius:6px;}"
                                              "QPushButton:hover{background:rgba(128,128,128,0.15);}"));
            const QString kind = QString::fromLatin1(t.kind), title = t.title;
            connect(btn, &QPushButton::clicked, this, [this, kind, title] { openWeb(kind, QString(), title); });
            pv->addWidget(btn);
            row->addWidget(plate, 1);
        }
        v->addLayout(row);
    }

    // --- Pinned, Recently played and Top albums (filled by loadHome) ---
    m_homeMore = new QWidget;
    auto *more = new QVBoxLayout(m_homeMore);
    more->setContentsMargins(0, 0, 0, 0);
    more->setSpacing(18);
    v->addWidget(m_homeMore);

    // --- New releases rail: an album opens on activate ---
    {
        auto *sectionLabel = new QLabel(tr("New releases"));
        setType(sectionLabel, Type::Section);
        v->addWidget(sectionLabel);
        m_homeReleasesRail = makeRail(110);
        connect(m_homeReleasesRail, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
            const int idx = it->data(Qt::UserRole).toInt();
            if (idx >= 0 && idx < m_homeReleases.size())
                openAlbum(m_homeReleases[idx]);
        });
        v->addWidget(m_homeReleasesRail);
    }

    // --- Top Tracks horizontal rail ---
    // Single-row, left-to-right, horizontal scroll; activating an item plays it.
    {
        auto *sectionLabel = new QLabel(tr("Top tracks"));
        setType(sectionLabel, Type::Section);
        v->addWidget(sectionLabel);

        m_homeTracksRail = new QListWidget;
        m_homeTracksRail->setViewMode(QListView::IconMode);
        m_homeTracksRail->setFlow(QListView::LeftToRight);
        m_homeTracksRail->setWrapping(false);
        m_homeTracksRail->setIconSize(QSize(80, 80));
        m_homeTracksRail->setGridSize(QSize(112, 138));
        m_homeTracksRail->setResizeMode(QListView::Fixed);
        m_homeTracksRail->setMovement(QListView::Static);
        m_homeTracksRail->setWordWrap(true);
        m_homeTracksRail->setFixedHeight(162);
        m_homeTracksRail->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        m_homeTracksRail->setHorizontalScrollBarPolicy(Qt::ScrollBarAsNeeded);
        connect(m_homeTracksRail, &QListWidget::itemActivated, this,
                [this](QListWidgetItem *it) {
                    const int idx = it->data(Qt::UserRole).toInt();
                    if (idx >= 0 && idx < m_homeTracks.size())
                        playFrom(m_homeTracks, idx);
                });
        v->addWidget(m_homeTracksRail);
    }

    // --- Your Playlists horizontal rail ---
    // Same icon-card style as the Playlists page; activating one opens it.
    {
        auto *sectionLabel = new QLabel(tr("Your playlists"));
        setType(sectionLabel, Type::Section);
        v->addWidget(sectionLabel);

        m_homePlaylistsRail = new QListWidget;
        m_homePlaylistsRail->setViewMode(QListView::IconMode);
        m_homePlaylistsRail->setFlow(QListView::LeftToRight);
        m_homePlaylistsRail->setWrapping(false);
        m_homePlaylistsRail->setIconSize(QSize(110, 110));
        m_homePlaylistsRail->setGridSize(QSize(142, 168));
        m_homePlaylistsRail->setResizeMode(QListView::Fixed);
        m_homePlaylistsRail->setMovement(QListView::Static);
        m_homePlaylistsRail->setWordWrap(true);
        m_homePlaylistsRail->setFixedHeight(192);
        m_homePlaylistsRail->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        m_homePlaylistsRail->setHorizontalScrollBarPolicy(Qt::ScrollBarAsNeeded);
        connect(m_homePlaylistsRail, &QListWidget::itemActivated, this,
                [this](QListWidgetItem *it) {
                    const int idx = it->data(Qt::UserRole).toInt();
                    if (idx >= 0 && idx < m_homePlaylists.size())
                        openPlaylist(m_homePlaylists[idx]);
                });
        v->addWidget(m_homePlaylistsRail);
    }

    v->addStretch(1);
    scroll->setWidget(w);
    return scroll;
}

// Load Home data from DZHomeJSON off the GUI thread, then populate the two rails.
// The greeting label is also refreshed for the current time of day on each visit.
void MainWindow::loadHome() {
    if (!m_loggedIn)
        return;
    // Refresh the greeting in case the time of day has changed since construction.
    if (m_homeGreeting) {
        const int h = QTime::currentTime().hour();
        m_homeGreeting->setText(h < 12 ? tr("Good morning")
                              : h < 18 ? tr("Good afternoon")
                                       : tr("Good evening"));
    }
    statusBar()->showMessage(tr("Loading…"));
    QThreadPool::globalInstance()->start([this] {
        const QByteArray j = takeJson(DZHomeJSON());
        const QByteArray releases = takeJson(DZNewReleasesJSON()), moods = takeJson(DZFlowMoodsJSON());
        const QByteArray pinned = takeJson(DZPinnedJSON()), recent = takeJson(DZHistoryRecentJSON(30));
        QMetaObject::invokeMethod(this, [this, j, releases, moods, pinned, recent] {
            const QJsonObject obj = QJsonDocument::fromJson(j).object();
            const int gen = ++m_artGen;
            m_pinnedJson = pinned;
            fillHomeMore(QJsonDocument::fromJson(pinned).object(), QJsonDocument::fromJson(recent),
                         obj.value("topAlbums").toArray(), gen);

            // Flow's moods and genres as chips, each group under Deezer's name for it, then the tuner.
            auto *flows = static_cast<QHBoxLayout *>(m_homeFlows->layout());
            while (QLayoutItem *item = flows->takeAt(0)) {
                delete item->widget();
                delete item;
            }
            m_flowMoods.clear();
            QString group;
            for (const QJsonValue &v : QJsonDocument::fromJson(moods).array()) {
                const QJsonObject m = v.toObject();
                const QString id = m.value("id").toString(), title = m.value("title").toString(), g = m.value("group").toString();
                m_flowMoods.push_back({id, title, g});
                if (!g.isEmpty() && g != group) {
                    auto *gl = new QLabel(g);
                    gl->setEnabled(false); // the theme's secondary text
                    flows->addWidget(gl);
                    group = g;
                }
                auto *chip = new QPushButton(title.isEmpty() ? id : title);
                chip->setStyleSheet(QStringLiteral("QPushButton{border-radius:13px;padding:4px 14px;}"));
                connect(chip, &QPushButton::clicked, this, [this, id, title] { playFlowMood(id, title); });
                flows->addWidget(chip);
            }
            if (!m_flowMoods.isEmpty()) {
                auto *tune = new QToolButton;
                tune->setIcon(symbol(QStringLiteral("tune")));
                tune->setAutoRaise(true);
                tune->setToolTip(tr("Tune this Flow"));
                connect(tune, &QToolButton::clicked, this, &MainWindow::openFlowTuner);
                flows->addWidget(tune);
            }
            flows->addStretch(1);

            // New releases — an album opens on activate.
            m_homeReleases.clear();
            for (const QJsonValue &v : QJsonDocument::fromJson(releases).object().value("albums").toArray())
                m_homeReleases.push_back(parseAlbum(v.toObject()));
            m_homeReleasesRail->clear();
            if (m_homeReleases.isEmpty())
                m_homeReleasesRail->addItem(new QListWidgetItem(tr("Not available right now.")));
            for (int i = 0; i < m_homeReleases.size(); ++i) {
                const Album &a = m_homeReleases[i];
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), a.name + "\n" + a.artistLine);
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, i);
                m_homeReleasesRail->addItem(it);
                if (!a.artworkUrl.isEmpty())
                    fetchImage(a.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }

            // Top Tracks rail — play on activate (reuses playFrom + cover-art path).
            m_homeTracks.clear();
            for (const QJsonValue &v : obj.value("topTracks").toArray())
                m_homeTracks.push_back(parseTrack(v.toObject()));
            m_homeTracksRail->clear();
            if (m_homeTracks.isEmpty()) {
                m_homeTracksRail->addItem(
                    new QListWidgetItem(tr("No tracks available.")));
            } else {
                for (int i = 0; i < m_homeTracks.size(); ++i) {
                    const Track &t = m_homeTracks[i];
                    auto *it = new QListWidgetItem(
                        QIcon(placeholderPix(80)),
                        t.name + "\n" + t.artistLine);
                    it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                    it->setData(Qt::UserRole, i);
                    m_homeTracksRail->addItem(it);
                    if (!t.artworkUrl.isEmpty())
                        fetchImage(t.artworkUrl, gen, QSize(80, 80), [it](const QImage &img) {
                            it->setIcon(QIcon(QPixmap::fromImage(img)));
                        });
                }
            }

            // Your Playlists rail — open on activate (reuses openPlaylist path).
            m_homePlaylists.clear();
            for (const QJsonValue &v : obj.value("playlists").toArray())
                m_homePlaylists.push_back(parsePlaylist(v.toObject()));
            m_homePlaylistsRail->clear();
            if (m_homePlaylists.isEmpty()) {
                m_homePlaylistsRail->addItem(
                    new QListWidgetItem(tr("No playlists available.")));
            } else {
                for (int i = 0; i < m_homePlaylists.size(); ++i) {
                    const Playlist &p = m_homePlaylists[i];
                    auto *it = new QListWidgetItem(
                        QIcon(placeholderPix(110)),
                        p.name + "\n" + p.owner);
                    it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                    it->setData(Qt::UserRole, i);
                    m_homePlaylistsRail->addItem(it);
                    if (!p.artworkUrl.isEmpty())
                        fetchImage(p.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                            it->setIcon(QIcon(QPixmap::fromImage(img)));
                        });
                }
            }

            statusBar()->showMessage(tr("Home"), 3000);
        }, Qt::QueuedConnection);
    });
}

QTableWidget *MainWindow::makeTrackTable() {
    auto *t = new QTableWidget(0, 5);
    t->setHorizontalHeaderLabels({tr("Title"), tr("Artist"), tr("Album"), tr("Duration"), QString()});
    t->verticalHeader()->setVisible(false);
    t->verticalHeader()->setDefaultSectionSize(48);
    t->setIconSize(QSize(40, 40));
    t->setEditTriggers(QAbstractItemView::NoEditTriggers);
    t->setSelectionBehavior(QAbstractItemView::SelectRows);
    t->setSelectionMode(QAbstractItemView::SingleSelection);
    t->setShowGrid(false);
    t->setWordWrap(false);
    auto *h = t->horizontalHeader();
    h->setSectionResizeMode(0, QHeaderView::Stretch);
    h->setSectionResizeMode(1, QHeaderView::ResizeToContents);
    h->setSectionResizeMode(2, QHeaderView::ResizeToContents);
    h->setSectionResizeMode(3, QHeaderView::ResizeToContents);
    h->setSectionResizeMode(4, QHeaderView::ResizeToContents);
    return t;
}

QWidget *MainWindow::buildTracksPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *head = new QHBoxLayout;
    m_tracksHeader = new QLabel(tr("Liked Songs"));
    setType(m_tracksHeader, Type::Page);
    head->addWidget(m_tracksHeader);
    head->addStretch(1);
    // "Download album"/"Download playlist" — visible only while an album or a
    // playlist is displayed (see updateListDownloadButton), premium-gated like
    // the single-track download.
    m_downloadListBtn = new QPushButton(tr("Download album"));
    m_downloadListBtn->setVisible(false);
    connect(m_downloadListBtn, &QPushButton::clicked, this,
            &MainWindow::downloadCurrentList);
    head->addWidget(m_downloadListBtn);
    // The album's or playlist's More menu: queue, playlist, favorite, link, other versions, a quiz.
    m_listMoreBtn = new QToolButton;
    m_listMoreBtn->setIcon(symbol(QStringLiteral("more_horiz")));
    m_listMoreBtn->setToolTip(tr("More options"));
    m_listMoreBtn->setAutoRaise(true);
    m_listMoreBtn->setVisible(false);
    connect(m_listMoreBtn, &QToolButton::clicked, this, [this] {
        const bool album = !m_currentAlbumId.isEmpty();
        itemMenu(album ? QStringLiteral("album") : QStringLiteral("playlist"), album ? m_currentAlbumId : m_currentPlaylistId,
                 album ? m_currentAlbumName : m_currentPlaylistName, QString(),
                 m_listMoreBtn->mapToGlobal(QPoint(0, m_listMoreBtn->height())));
    });
    head->addWidget(m_listMoreBtn);
    v->addLayout(head);

    // The list's filter and sort (the engine's, over the list as it last fetched it): shown on
    // liked tracks, a playlist and an album; rows play in the order shown.
    auto *arrange = new QHBoxLayout;
    m_listFilter = new QLineEdit;
    m_listFilter->setPlaceholderText(tr("Search in this list"));
    m_listFilter->setClearButtonEnabled(true);
    m_listSort = new QComboBox;
    m_listSort->addItems({tr("Default order"), tr("Title A–Z"), tr("Artist A–Z"), tr("Album A–Z"), tr("Recently added"), tr("Length")});
    m_listSort->setToolTip(tr("Sort"));
    // The table refills once the typing pauses, not on every key.
    auto *listPause = new QTimer(this);
    listPause->setSingleShot(true);
    listPause->setInterval(250);
    connect(listPause, &QTimer::timeout, this, &MainWindow::filterTracksPage);
    connect(m_listFilter, &QLineEdit::textChanged, listPause, qOverload<>(&QTimer::start));
    connect(m_listSort, &QComboBox::currentIndexChanged, this, &MainWindow::filterTracksPage);
    arrange->addWidget(m_listFilter, 1);
    arrange->addWidget(m_listSort);
    v->addLayout(arrange);

    m_trackTable = makeTrackTable();
    // cellActivated fires on Enter + (single/double)-click per the KDE setting.
    connect(m_trackTable, &QTableWidget::cellActivated, this,
            [this](int row, int col) { if (col != 4) playFrom(m_tableTracks, row); }); // col 4: the heart
    installTrackMenu(m_trackTable, &m_tableTracks);
    v->addWidget(m_trackTable, 1);
    return w;
}

QWidget *MainWindow::buildPlaylistsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *head = new QHBoxLayout;
    auto *title = new QLabel(tr("Your playlists"));
    setType(title, Type::Page);
    head->addWidget(title);
    head->addStretch(1);
    auto *newBtn = new QPushButton(QStringLiteral("＋ ") + tr("New playlist"));
    connect(newBtn, &QPushButton::clicked, this, &MainWindow::createPlaylist);
    head->addWidget(newBtn);
    auto *importBtn = new QPushButton(engineText("importPlaylist"));
    connect(importBtn, &QPushButton::clicked, this, &MainWindow::importPlaylist);
    head->addWidget(importBtn);
    v->addLayout(head);

    m_playlistGrid = new QListWidget;
    m_playlistGrid->setViewMode(QListView::IconMode);
    m_playlistGrid->setIconSize(QSize(120, 120));
    m_playlistGrid->setGridSize(QSize(150, 180));
    m_playlistGrid->setResizeMode(QListView::Adjust);
    m_playlistGrid->setMovement(QListView::Static);
    m_playlistGrid->setWordWrap(true);
    connect(m_playlistGrid, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_playlists.size())
            openPlaylist(m_playlists[idx]);
    });
    // Right-click: open / rename / delete a playlist.
    m_playlistGrid->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_playlistGrid, &QWidget::customContextMenuRequested, this,
            [this](const QPoint &pos) {
                QListWidgetItem *it = m_playlistGrid->itemAt(pos);
                if (!it)
                    return;
                const int idx = it->data(Qt::UserRole).toInt();
                if (idx < 0 || idx >= m_playlists.size())
                    return;
                const Playlist p = m_playlists[idx];
                itemMenu(QStringLiteral("playlist"), p.id, p.name, QString(),
                         m_playlistGrid->viewport()->mapToGlobal(pos), true);
            });
    v->addWidget(m_playlistGrid, 1);
    return w;
}

// A search result item: kind in UserRole (0 album, 1 playlist, 2 artist), its index in the
// results in UserRole + 1.
void MainWindow::openSearchItem(QListWidgetItem *it) {
    const int kind = it->data(Qt::UserRole).toInt();
    const int idx  = it->data(Qt::UserRole + 1).toInt();
    // the account's recently picked (Deezer keeps them), then the item
    if (kind == 0 && idx < m_searchAlbums.size())
        recordPick(QStringLiteral("Album"), m_searchAlbums[idx].id);
    else if (kind == 1 && idx < m_searchPlaylists.size())
        recordPick(QStringLiteral("Playlist"), m_searchPlaylists[idx].id);
    else if (kind == 2 && idx < m_searchArtists.size())
        recordPick(QStringLiteral("Artist"), m_searchArtists[idx].id);
    if (kind == 0 && idx < m_searchAlbums.size())
        openAlbum(m_searchAlbums[idx]);
    else if (kind == 1 && idx < m_searchPlaylists.size())
        openPlaylist(m_searchPlaylists[idx]);
    else if (kind == 2 && idx < m_searchArtists.size())
        openArtist(m_searchArtists[idx].id);
    else if (kind == 3 && idx < m_searchStations.size())
        playFrom(m_searchStations, idx); // the stations found as the queue
}

// Deezer's top result ({"type","id"}) drawn as its kind's row from the results' own copy:
// the track's row (playing from its place in the results) or the album's, playlist's or
// artist's item; nothing when the results do not hold it.
void MainWindow::showBest(const QJsonObject &best, int gen) {
    const QString type = best.value("type").toString(), id = best.value("id").toString();
    m_bestTracks.clear();
    m_bestIndex = -1;
    m_bestList->clear();
    if (type == QLatin1String("Track")) {
        for (int i = 0; i < m_searchTracks.size() && m_bestIndex < 0; ++i)
            if (m_searchTracks[i].id == id)
                m_bestIndex = i;
        if (m_bestIndex >= 0) {
            m_bestTracks.push_back(m_searchTracks[m_bestIndex]);
            fillTrackTable(m_bestTable, m_bestTracks, gen);
        }
    } else {
        const int kind = type == QLatin1String("Album") ? 0 : type == QLatin1String("Playlist") ? 1 : type == QLatin1String("Artist") ? 2 : -1;
        for (int i = 0; i < m_searchResults->count(); ++i) {
            QListWidgetItem *it = m_searchResults->item(i);
            const int idx = it->data(Qt::UserRole + 1).toInt();
            const QString itemId = kind == 0 ? m_searchAlbums.value(idx).id : kind == 1 ? m_searchPlaylists.value(idx).id
                                 : kind == 2 ? m_searchArtists.value(idx).id : QString();
            if (it->data(Qt::UserRole).toInt() == kind && itemId == id) {
                QListWidgetItem *c = it->clone();
                m_bestList->addItem(c);
                const QString art = kind == 0 ? m_searchAlbums.value(idx).artworkUrl : kind == 1 ? m_searchPlaylists.value(idx).artworkUrl
                                  : m_searchArtists.value(idx).artworkUrl;
                if (!art.isEmpty())
                    fetchImage(art, gen, QSize(110, 110), [c](const QImage &img) {
                        c->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
                break;
            }
        }
    }
    const bool track = m_bestIndex >= 0, item = m_bestList->count() > 0;
    m_bestLabel->setVisible(track || item);
    m_bestTable->setVisible(track);
    m_bestList->setVisible(item);
}

QWidget *MainWindow::buildSearchPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *top = new QHBoxLayout;
    m_searchEdit = new QLineEdit;
    m_searchEdit->setPlaceholderText(tr("Search Deezer…"));
    auto *btn = new QPushButton(tr("Search"));
    top->addWidget(m_searchEdit, 1);
    top->addWidget(btn);
    v->addLayout(top);

    // What the results show (every kind, or one), then the results; with the field empty, the
    // recent searches instead.
    m_searchKind = new QComboBox;
    m_searchKind->addItems({tr("All"), tr("Songs"), tr("Albums"), tr("Artists"), tr("Playlists"), tr("Stations")});
    m_searchKind->setToolTip(tr("Show"));
    m_searchKind->setAccessibleName(tr("Show"));
    top->insertWidget(1, m_searchKind);
    connect(m_searchKind, &QComboBox::currentIndexChanged, this, &MainWindow::applySearchFilter);
    v->addWidget(buildSearchHistory());
    m_searchBody = new QWidget;
    auto *bv = new QVBoxLayout(m_searchBody);
    bv->setContentsMargins(0, 0, 0, 0);
    v->addWidget(m_searchBody, 1);
    m_bestLabel = new QLabel(tr("Top result"));
    m_bestTable = makeTrackTable();
    m_bestTable->horizontalHeader()->setVisible(false);
    m_bestTable->setFixedHeight(m_bestTable->verticalHeader()->defaultSectionSize() + 4);
    connect(m_bestTable, &QTableWidget::cellActivated, this,
            [this](int, int col) { if (col != 4 && m_bestIndex >= 0) playFromSearch(m_bestIndex); });
    installTrackMenu(m_bestTable, &m_bestTracks);
    m_bestList = new QListWidget;
    m_bestList->setViewMode(QListView::IconMode);
    m_bestList->setIconSize(QSize(110, 110));
    m_bestList->setGridSize(QSize(140, 165));
    m_bestList->setFixedHeight(175);
    m_bestList->setMovement(QListView::Static);
    m_bestList->setWordWrap(true);
    connect(m_bestList, &QListWidget::itemActivated, this, &MainWindow::openSearchItem);
    for (QWidget *b : {static_cast<QWidget *>(m_bestLabel), static_cast<QWidget *>(m_bestTable), static_cast<QWidget *>(m_bestList)}) {
        b->setVisible(false);
        bv->addWidget(b);
    }

    m_searchTracksLabel = new QLabel(tr("Tracks"));
    bv->addWidget(m_searchTracksLabel);
    m_searchTrackTable = makeTrackTable();
    connect(m_searchTrackTable, &QTableWidget::cellActivated, this,
            [this](int row, int col) { if (col != 4) playFromSearch(row); });
    installTrackMenu(m_searchTrackTable, &m_searchTracks);
    bv->addWidget(m_searchTrackTable, 2);

    m_searchResultsLabel = new QLabel(tr("Albums & Playlists"));
    bv->addWidget(m_searchResultsLabel);
    m_searchResults = new QListWidget;
    m_searchResults->setViewMode(QListView::IconMode);
    m_searchResults->setIconSize(QSize(110, 110));
    m_searchResults->setGridSize(QSize(140, 165));
    m_searchResults->setResizeMode(QListView::Adjust);
    m_searchResults->setMovement(QListView::Static);
    m_searchResults->setWordWrap(true);
    connect(m_searchResults, &QListWidget::itemActivated, this, &MainWindow::openSearchItem);
    bv->addWidget(m_searchResults, 1);
    // Right-click on an album, playlist or artist (here and in the top result): its menu.
    for (QListWidget *lw : {m_searchResults, m_bestList}) {
        lw->setContextMenuPolicy(Qt::CustomContextMenu);
        connect(lw, &QWidget::customContextMenuRequested, this, [this, lw](const QPoint &pos) {
            QListWidgetItem *it = lw->itemAt(pos);
            if (!it)
                return;
            const int kind = it->data(Qt::UserRole).toInt();
            const int idx = it->data(Qt::UserRole + 1).toInt();
            const QPoint at = lw->viewport()->mapToGlobal(pos);
            if (kind == 0 && idx < m_searchAlbums.size())
                itemMenu(QStringLiteral("album"), m_searchAlbums[idx].id, m_searchAlbums[idx].name, QString(), at);
            else if (kind == 1 && idx < m_searchPlaylists.size())
                itemMenu(QStringLiteral("playlist"), m_searchPlaylists[idx].id, m_searchPlaylists[idx].name, QString(), at);
            else if (kind == 2 && idx < m_searchArtists.size())
                itemMenu(QStringLiteral("artist"), m_searchArtists[idx].id, m_searchArtists[idx].name, QString(), at);
            else if (kind == 3 && idx < m_searchStations.size())
                itemMenu(QStringLiteral("livestream"), m_searchStations[idx].id, m_searchStations[idx].name, QString(), at);
        });
    }

    connect(btn, &QPushButton::clicked, this, &MainWindow::runSearch);
    connect(m_searchEdit, &QLineEdit::returnPressed, this, &MainWindow::runSearch);
    connect(m_searchEdit, &QLineEdit::textChanged, this, [this](const QString &t) {
        if (t.trimmed().isEmpty())
            showSearchHistory(); // an empty field: what was searched before
    });
    m_searchBody->setVisible(false);
    return w;
}

// ---- transport bar --------------------------------------------------------

QWidget *MainWindow::buildTransport() {
    auto *bar = new Glass;
    bar->setObjectName(QStringLiteral("transportBar"));
    m_transport = bar;
    bar->setFixedHeight(76);
    auto *h = new QHBoxLayout(bar);
    h->setContentsMargins(10, 8, 10, 8);

    m_cover = new QLabel;
    m_cover->setFixedSize(56, 56);
    m_cover->setScaledContents(true);
    m_cover->setPixmap(placeholderPix(56));
    h->addWidget(m_cover);

    // Small "E" badge — visible only when the current track is flagged explicit.
    m_explicitBadge = new QLabel(QStringLiteral("E"));
    m_explicitBadge->setStyleSheet(
        "QLabel{background:#666666;color:#FFFFFF;border-radius:6px;"
        "padding:0px 3px;font-size:10px;font-weight:bold;}");
    m_explicitBadge->setAlignment(Qt::AlignCenter);
    m_explicitBadge->setFixedHeight(16);
    m_explicitBadge->setVisible(false);
    h->addWidget(m_explicitBadge);

    // "Preview" badge — visible only while the engine is streaming a 30-second
    // preview instead of the full track (polled from DZIsPreview in tick()).
    m_previewBadge = new QLabel(tr("Preview"));
    m_previewBadge->setStyleSheet(
        "QLabel{background:#A238FF;color:#FFFFFF;border-radius:6px;"
        "padding:0px 4px;font-size:10px;font-weight:bold;}");
    m_previewBadge->setAlignment(Qt::AlignCenter);
    m_previewBadge->setFixedHeight(16);
    m_previewBadge->setVisible(false);
    h->addWidget(m_previewBadge);

    // "Offline" badge — visible only when the current track is saved for offline
    // playback (its id is in m_offlineIds; see refreshOfflineIndicators).
    // The private session's mark.
    m_privateMark = new QLabel;
    m_privateMark->setPixmap(symbol(QStringLiteral("visibility_off")).pixmap(16, 16));
    m_privateMark->setToolTip(tr("Private session: nothing is recorded"));
    m_privateMark->setAccessibleName(tr("Private session: nothing is recorded"));
    m_privateMark->setVisible(false);
    m_offlineBadge = new QLabel(tr("Offline"));
    m_offlineBadge->setStyleSheet(
        "QLabel{background:#1DB954;color:#FFFFFF;border-radius:6px;"
        "padding:0px 4px;font-size:10px;font-weight:bold;}");
    m_offlineBadge->setAlignment(Qt::AlignCenter);
    m_offlineBadge->setFixedHeight(16);
    m_offlineBadge->setVisible(false);
    h->addWidget(m_offlineBadge);
    h->addWidget(m_privateMark);

    m_nowPlaying = new QLabel(tr("Not playing"));
    m_nowPlaying->setMinimumWidth(180);
    // Right-click the now-playing title to save the current track for offline.
    m_nowPlaying->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_nowPlaying, &QWidget::customContextMenuRequested, this,
            [this](const QPoint &pos) {
                if (!m_hasCurrent || m_currentIsEpisode)
                    return;
                trackMenu(m_current, TrackMenuAt::Bar, m_nowPlaying->mapToGlobal(pos));
            });
    h->addWidget(m_nowPlaying, 0);

    // The codec chip ("MP3", "FLAC") after the title, so the artist keeps its room; a click
    // opens the stream's details, read as the menu opens.
    m_formatChip = new QToolButton;
    m_formatChip->setAutoRaise(true);
    m_formatChip->setPopupMode(QToolButton::InstantPopup);
    m_formatChip->setStyleSheet(
        "QToolButton{border-radius:6px;padding:0px 4px;font-size:10px;font-weight:bold;"
        "background:palette(midlight);}"
        "QToolButton::menu-indicator{image:none;width:0px;}");
    m_formatChip->setFixedHeight(16);
    m_formatChip->setVisible(false);
    auto *formatMenu = new QMenu(m_formatChip);
    connect(formatMenu, &QMenu::aboutToShow, this, [this, formatMenu] { fillFormatMenu(formatMenu); });
    m_formatChip->setMenu(formatMenu);
    h->addWidget(m_formatChip);

    // Lyrics / Artist detail for the current track, sitting next to its title.
    auto *lyricsBtn = new QToolButton;
    lyricsBtn->setIcon(symbol(QStringLiteral("lyrics")));
    lyricsBtn->setText(QString());
    lyricsBtn->setIconSize(QSize(22, 22));
    lyricsBtn->setAutoRaise(true);
    lyricsBtn->setToolTip(tr("Lyrics"));
    connect(lyricsBtn, &QToolButton::clicked, this, &MainWindow::openLyrics);
    h->addWidget(lyricsBtn);

    auto *artistBtn = new QToolButton;
    artistBtn->setIcon(symbol(QStringLiteral("artist")));
    artistBtn->setText(QString());
    artistBtn->setIconSize(QSize(22, 22));
    artistBtn->setAutoRaise(true);
    artistBtn->setToolTip(tr("Artist"));
    connect(artistBtn, &QToolButton::clicked, this, &MainWindow::openArtistForCurrent);
    h->addWidget(artistBtn);

    // Heart toggle: like/unlike the current track (DZAddFavorite/DZRemoveFavorite).
    m_likeBtn = new QToolButton;
    m_likeBtn->setAutoRaise(true);
    m_likeBtn->setCheckable(true);
    m_likeBtn->setIconSize(QSize(22, 22));
    connect(m_likeBtn, &QToolButton::clicked, this, [this] {
        toggleLikeCurrent();
        fadeIn(m_likeBtn, 0.3); // the heart fades back in as it changes
    });
    setLikeButton(false);
    h->addWidget(m_likeBtn);

    m_prevBtn = mediaButton(QStringLiteral("skip_previous"));
    m_playBtn = mediaButton(QStringLiteral("play_arrow"));
    m_nextBtn = mediaButton(QStringLiteral("skip_next"));
    connect(m_prevBtn, &QToolButton::clicked, this, &MainWindow::prev);
    connect(m_playBtn, &QToolButton::clicked, this, &MainWindow::togglePause);
    connect(m_nextBtn, &QToolButton::clicked, this, &MainWindow::next);
    h->addWidget(m_prevBtn);
    h->addWidget(m_playBtn);
    h->addWidget(m_nextBtn);

    m_posLabel = new QLabel("0:00");
    h->addWidget(m_posLabel);
    m_seek = new QSlider(Qt::Horizontal);
    m_seek->setRange(0, 1);
    // Click anywhere on the groove to jump straight there (drag still seeks via
    // the sliderPressed/Released handlers below). Parented to the slider so the
    // proxy style is destroyed with it.
    auto *seekStyle = new DirectJumpSliderStyle;
    seekStyle->setParent(m_seek);
    m_seek->setStyle(seekStyle);
    h->addWidget(m_seek, 1);
    m_durLabel = new QLabel("0:00");
    h->addWidget(m_durLabel);

    connect(m_seek, &QSlider::sliderPressed, this, [this] { m_seeking = true; });
    connect(m_seek, &QSlider::sliderReleased, this, [this] {
        m_seeking = false;
        // DZSeek is a blocking HTTP request when routed to a Connect device.
        const qint64 pos = m_seek->value();
        command([pos] { DZSeek(pos); });
        if (m_mpris)
            m_mpris->notifySeeked(pos); // discontinuous jump
    });
    connect(m_seek, &QSlider::valueChanged, this, [this](int v) {
        if (m_seeking)
            m_posLabel->setText(timeText(v));
    });

    m_shuffleBtn = new QToolButton;
    m_shuffleBtn->setIcon(symbol(QStringLiteral("shuffle")));
    m_shuffleBtn->setText(QString());
    m_shuffleBtn->setIconSize(QSize(22, 22));
    m_shuffleBtn->setCheckable(true);
    m_shuffleBtn->setAutoRaise(true);
    m_shuffleBtn->setToolTip(tr("Shuffle"));
    connect(m_shuffleBtn, &QToolButton::toggled, this, [this](bool on) {
        m_shuffle = on;
        command([on] { DZSetShuffle(on ? 1 : 0); });
    });
    h->addWidget(m_shuffleBtn);

    m_repeatBtn = new QToolButton;
    m_repeatBtn->setIcon(symbol(QStringLiteral("repeat")));
    m_repeatBtn->setText(QString());
    m_repeatBtn->setIconSize(QSize(22, 22));
    m_repeatBtn->setCheckable(true);
    m_repeatBtn->setChecked(false);
    m_repeatBtn->setAutoRaise(true);
    m_repeatBtn->setToolTip(tr("Repeat: off"));
    connect(m_repeatBtn, &QToolButton::clicked, this, [this] {
        // Click cycles off -> all -> one; paint the new state and command the
        // engine. tick() reconciles the button back to engine truth afterwards.
        applyRepeatButton((m_repeat + 1) % 3);
        const int mode = m_repeat;
        command([mode] { DZSetRepeat(mode); });
    });
    h->addWidget(m_repeatBtn);

    // An episode's speed, shown while one plays: a click steps 0.5× to 2×.
    m_speedBtn = new QToolButton;
    m_speedBtn->setAutoRaise(true);
    m_speedBtn->setVisible(false);
    connect(m_speedBtn, &QToolButton::clicked, this, [this] {
        static const double speeds[] = {0.5, 0.75, 1, 1.25, 1.5, 2};
        const double now = DZPlaybackSpeed();
        double next = speeds[0];
        for (int i = 0; i < 6; ++i)
            if (speeds[i] == now)
                next = speeds[(i + 1) % 6];
        DZSetPlaybackSpeed(next);
        syncSpeed();
    });
    h->addWidget(m_speedBtn);

    // Purple Disc Connect: cast playback to another Purple Disc device on the LAN.
    m_connectBtn = new QToolButton;
    m_connectBtn->setIcon(symbol(QStringLiteral("cast")));
    m_connectBtn->setText(QString());
    m_connectBtn->setIconSize(QSize(22, 22));
    m_connectBtn->setAutoRaise(true);
    m_connectBtn->setToolTip(tr("Connect to a device"));
    connect(m_connectBtn, &QToolButton::clicked, this, &MainWindow::openConnectPicker);
    h->addWidget(m_connectBtn);

    // Up-Next: show/hide the queue editor dock. Mirrors (and drives) the dock's
    // own toggle action so the button's checked state tracks visibility.
    auto *queueBtn = new QToolButton;
    queueBtn->setIcon(symbol(QStringLiteral("queue_music")));
    queueBtn->setText(QString());
    queueBtn->setIconSize(QSize(22, 22));
    queueBtn->setAutoRaise(true);
    queueBtn->setCheckable(true);
    queueBtn->setChecked(m_queueDock->isVisible());
    queueBtn->setToolTip(tr("Up next"));
    connect(queueBtn, &QToolButton::clicked, this,
            [this] { m_queueDock->setVisible(!m_queueDock->isVisible()); });
    // Keep the button in sync when the dock is closed via its own title-bar X
    // or the View menu.
    connect(m_queueDock->toggleViewAction(), &QAction::toggled, queueBtn,
            &QToolButton::setChecked);
    h->addWidget(queueBtn);

    {
        auto *volLabel = new QLabel;
        volLabel->setPixmap(
            symbol(QStringLiteral("volume_up")).pixmap(16, 16));
        volLabel->setToolTip(tr("Volume"));
        h->addWidget(volLabel);
    }
    m_vol = new QSlider(Qt::Horizontal);
    m_vol->setRange(0, 100);
    m_vol->setValue(100);
    m_vol->setFixedWidth(110);
    connect(m_vol, &QSlider::valueChanged, this, &MainWindow::setVolume);
    // The percent shows while dragged; a double click goes back to 100% (the curve is cubic:
    // 80% is already -6 dB).
    connect(m_vol, &QSlider::sliderMoved, this, [this](int v) {
        QToolTip::showText(QCursor::pos(), QLocale().toString(v) + QLocale().percent(), m_vol);
    });
    m_vol->installEventFilter(new FullOnDoubleClick(m_vol));
    h->addWidget(m_vol);

    // Deezer-purple accent, scoped to the accent widgets only so the rest of the
    // app keeps the native Breeze style.
    const QString sliderQss = QString("QSlider::sub-page:horizontal{background:%1;border-radius:2px;}"
                                      "QSlider::handle:horizontal{background:%1;width:12px;"
                                      "margin:-4px 0;border-radius:6px;}")
                                  .arg(kAccent);
    m_seek->setStyleSheet(sliderQss);
    m_vol->setStyleSheet(sliderQss);
    m_playBtn->setStyleSheet(QString("QToolButton{color:%1;}").arg(kAccent));
    const QString toggleQss = QString("QToolButton:checked{color:%1;font-weight:bold;}").arg(kAccent);
    m_shuffleBtn->setStyleSheet(toggleQss);
    m_repeatBtn->setStyleSheet(toggleQss);
    // The bar floats as a plate over the window's edge.
    auto *holder = new QWidget;
    auto *hold = new QVBoxLayout(holder);
    hold->setContentsMargins(8, 2, 8, 8);
    hold->addWidget(bar);
    return holder;
}

// ---- login ----------------------------------------------------------------

void MainWindow::startLogin() {
    const QString arl = loadARL();
    if (arl.isEmpty()) {
        // No stored ARL — offer the webview / manual-entry login dialog.
        promptLogin();
        return;
    }
    const QByteArray ab = arl.toUtf8();
    // DZInit blocks on the network — never on the GUI thread.
    QThreadPool::globalInstance()->start([this, ab] {
        const int ok = DZInit(cstr(ab));
        const int kind = ok ? 0 : DZLoginErrorKind();
        // Plan + entitlements (cheap cached read once logged in); offline, the music kept here.
        QByteArray acct;
        bool kept = false;
        if (ok)
            acct = takeJson(DZAccountJSON());
        else if (kind == 2)
            kept = !QJsonDocument::fromJson(takeJson(DZOfflineCollectionsJSON())).object().value("collections").toArray().isEmpty();
        QMetaObject::invokeMethod(this, [this, ok, kind, acct, kept] {
            if (ok) {
                finishLogin(acct);
            } else if (kind == 2 && kept) {
                // No internet, music kept offline: the engine started offline; the app opens on
                // that music with a banner whose Retry signs in again.
                finishLogin(QByteArray());
                setOffline(true);
            } else if (kind == 2) {
                // The machine is offline — the stored ARL may well be fine, so
                // don't push the user to re-authenticate. Show a blocking
                // No-Internet page whose Retry re-runs this login.
                showNoInternet();
            } else if (kind == 4) {
                statusBar()->showMessage(engineText("errornoaudio")); // the sign-in is fine, the device is not
            } else {
                // The stored ARL is stale — fall back to the login dialog so the
                // user can re-authenticate without editing files by hand.
                statusBar()->showMessage(tr("Session expired — sign in again"), 4000);
                promptLogin();
            }
        }, Qt::QueuedConnection);
    });
}

// The Family plan's members (a network read, off the UI thread); the menu shows with two or more.
void MainWindow::refreshProfiles() {
    m_profiles.clear();
    if (m_whoMenu)
        m_whoMenu->menuAction()->setVisible(false);
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self] {
        const QByteArray j = takeJson(DZProfilesJSON());
        QMetaObject::invokeMethod(qApp, [self, j] {
            if (!self)
                return;
            self->m_profiles = j;
            if (self->m_whoMenu)
                self->m_whoMenu->menuAction()->setVisible(QJsonDocument::fromJson(j).array().size() > 1);
        }, Qt::QueuedConnection);
    });
}

// Signs in again as another member of the Family plan; the app comes up as after a sign-in. On
// a failure the engine is signed in again as before, which is said.
void MainWindow::switchProfile(const QString &userId) {
    statusBar()->showMessage(tr("Logging in…"));
    const QByteArray id = userId.toUtf8();
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self, id] {
        const bool ok = DZSwitchProfile(cstr(id)) == 1;
        const int kind = DZLoginErrorKind();
        const QByteArray acct = kind == 0 ? takeJson(DZAccountJSON()) : QByteArray();
        QMetaObject::invokeMethod(qApp, [self, ok, kind, acct] {
            if (!self)
                return;
            if (kind == 0)
                self->finishLogin(acct);
            if (!ok)
                self->statusBar()->showMessage(tr("Could not switch to this profile. You are still in the previous one."), 6000);
        }, Qt::QueuedConnection);
    });
}

// Show the Deezer login dialog (embedded webview with automatic arl capture, or
// manual ARL entry). The dialog verifies + persists the ARL with DZInit itself,
// so on Accepted the engine is already logged in; we just bring the app up.
void MainWindow::promptLogin() {
    statusBar()->showMessage(tr("Log in to continue"));
    LoginDialog dlg(arlConfigPath(), this);
    if (dlg.exec() == QDialog::Accepted) {
        finishLogin(takeJson(DZAccountJSON()));
    } else {
        statusBar()->showMessage(tr("Not logged in"));
    }
}

// Post-login bring-up shared by the auto-login (stored ARL) and dialog paths.
// The engine is already logged in by the time this runs; acct is DZAccountJSON.
void MainWindow::finishLogin(const QByteArray &acct) {
    m_loggedIn = true;
    const QString before = m_accountName;
    applyAccount(acct);          // tier + HiFi/HQ entitlements
    if (!before.isEmpty() && before != m_accountName)
        resetAccountView();      // another account: nothing of the last one stays on screen
    setOffline(false);
    checkRecap();
    checkNews();
    // A Free account streams standard-quality (128 kbps) tracks through the same UI (a
    // preview-only track shows the transport badge); m_premium gates the Download action
    // and drives the Free hint shown below.
    // Any account (re-)logged in: make sure the app UI is the visible page.
    if (m_rootStack)
        m_rootStack->setCurrentIndex(0);
    m_lastFinished = DZFinishedCount();
    m_vol->setValue(static_cast<int>(qRound(DZVolume() * 100)));
    // Quality, ReplayGain, gapless, crossfade and the output device are the engine's, kept for
    // every app (the terminal app, the web remote and the control API change them too): read
    // here, never written back from this app's own copy.
    m_gapless = (DZGapless() != 0);
    m_crossfadeMs = DZCrossfadeMS();
    m_quality = DZQuality();
    refreshConnectButton();      // reflect any active PurpleDisc Connect device
    seedFavorites();             // authoritative liked-ids mirror for truthful hearts
    refreshProfiles();           // File › Who's listening? on a Family plan
    m_queueDock->show();
    refreshQueuePanel();
    pollSoon();
    // Qt makes the first sidebar row current when items are added (before login),
    // so setCurrentRow(0) is a no-op here and would NOT re-fire onSidebarChanged —
    // load Home explicitly now that the engine is authenticated.
    selectSidebar(0);
    m_stack->setCurrentIndex(0);
    loadHome();
    const QString conn = (m_haveAccount && !m_accountName.isEmpty())
        ? m_accountName + " · " + m_accountOffer
        : tr("Connected");
    statusBar()->showMessage(conn, 4000);

    // Free tier streams at standard quality (128 kbps) — surface it unobtrusively
    // as a permanent label in the status-bar corner (the per-track preview badge
    // in the transport bar still reflects any preview-only track live). Built
    // once, then toggled per login so switching to a Premium account hides it.
    if (!m_premium) {
        if (!m_freeHint) {
            m_freeHint = new QLabel(tr("Free · standard quality (128 kbps)"));
            m_freeHint->setToolTip(tr("Deezer Free streams at standard quality "
                                      "(128 kbps). Upgrade for High and HiFi "
                                      "quality, and for downloads."));
            setType(m_freeHint, Type::Caption);
            statusBar()->addPermanentWidget(m_freeHint);
        }
        m_freeHint->show();
    } else if (m_freeHint) {
        m_freeHint->hide();
    }
}

// Login failed because the machine is offline (DZLoginErrorKind() == 2). Swap
// the whole window to a blocking "No Internet" page — the live app widgets stay
// alive on stack page 0 but are unreachable until a successful retry. The Retry
// button re-runs startLogin(), which reads the stored ARL exactly as at launch
// and, on success, finishLogin() switches m_rootStack back to index 0.
void MainWindow::showNoInternet() {
    m_poll->stop();

    // Build the page once; on later offline retries just re-show it.
    if (!m_noInternetPage) {
        m_noInternetPage = new QWidget;
        auto *outer = new QVBoxLayout(m_noInternetPage);
        outer->addStretch(1);

        auto *title = new QLabel(tr("No Internet Connection"));
        title->setAlignment(Qt::AlignCenter);
        title->setWordWrap(true);
        setType(title, Type::Page);
        title->setStyleSheet(QString("color:%1;").arg(kAccent));
        outer->addWidget(title);

        outer->addSpacing(12);

        auto *body = new QLabel(tr("Check your connection and try again."));
        body->setAlignment(Qt::AlignCenter);
        body->setWordWrap(true);
        body->setMaximumWidth(560);
        // Center the constrained body within the page.
        auto *bodyRow = new QHBoxLayout;
        bodyRow->addStretch(1);
        bodyRow->addWidget(body);
        bodyRow->addStretch(1);
        outer->addLayout(bodyRow);

        outer->addSpacing(24);

        auto *retryBtn = new QPushButton(tr("Retry"));
        connect(retryBtn, &QPushButton::clicked, this, &MainWindow::startLogin);
        auto *btnRow = new QHBoxLayout;
        btnRow->addStretch(1);
        btnRow->addWidget(retryBtn);
        btnRow->addStretch(1);
        outer->addLayout(btnRow);

        outer->addStretch(1);
        // Appended after the app (0); becomes index 1 at a cold offline launch,
        // or index 2 if the Free-account block page was created first. We select
        // it by pointer below, so the exact index never matters.
        m_rootStack->addWidget(m_noInternetPage);
    }

    m_rootStack->setCurrentWidget(m_noInternetPage);
    statusBar()->showMessage(tr("No Internet Connection"));
}

// ---- browse ---------------------------------------------------------------

// The liked-ids mirror from the engine's favorites set ("track:<id>" entries), read at login
// and again whenever DZFavoritesVersion moves (tick), with the offline ids.
void MainWindow::seedFavorites() {
    if (!m_loggedIn)
        return;
    QThreadPool::globalInstance()->start([this] {
        const QByteArray j = takeJson(DZFavoriteKeysJSON());
        const QByteArray off = takeJson(DZOfflineIDsJSON());
        QMetaObject::invokeMethod(this, [this, j, off] {
            // An {"error"} reply keeps the liked set.
            const QJsonDocument liked = QJsonDocument::fromJson(j);
            if (liked.isArray()) {
                m_likedIds.clear();
                m_favKeys.clear();
                for (const QJsonValue &v : liked.array()) {
                    if (v.toString().startsWith(QLatin1String("track:")))
                        m_likedIds.insert(v.toString().mid(6));
                    else
                        m_favKeys.insert(v.toString()); // albums, artists, playlists, podcasts, stations
                }
                refreshLikeButton();
                refreshLikeIndicators();
            }
            // Offline tracks are per account: replaced by this account's.
            m_offlineIds.clear();
            for (const QJsonValue &v : QJsonDocument::fromJson(off).object().value("ids").toArray())
                m_offlineIds.insert(v.toString());
            refreshOfflineIndicators();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::loadFavorites() {
    if (!m_loggedIn)
        return;
    m_tracksHeader->setText(tr("Liked Songs"));
    m_currentPlaylistId.clear();
    m_currentAlbumId.clear();
    m_listKey = QStringLiteral("liked");
    resetListFilter();
    updateListDownloadButton();          // Liked Songs isn't a downloadable unit
    statusBar()->showMessage(tr("Loading…"));
    const int list = ++m_listGen;
    QThreadPool::globalInstance()->start([this, list] {
        const QVector<Track> tracks = parseTracks(takeJson(DZFavoritesJSON()));
        QMetaObject::invokeMethod(this, [this, tracks, list] {
            // This IS the full liked set — clear + rebuild the mirror so unlikes
            // made elsewhere (phone, web, another device) are pruned, not just
            // additions accumulated.
            m_likedIds.clear();
            for (const Track &t : tracks)
                m_likedIds.insert(t.id);
            refreshLikeButton();
            if (list != m_listGen)
                return; // another list was opened meanwhile: the table is its
            adoptList(tracks);
            statusBar()->showMessage(tr("Liked Songs — %n track(s)", "", int(tracks.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

// Flow: the user's personalized stream. Loads into the shared track table (like
// Liked Songs) and starts playing from the top.
// The Live radio page in the track table: the favorite stations first, then Deezer's rows for
// the account's country, each row's name in the album column. A row plays its station, the
// stations listed becoming the queue.
void MainWindow::loadRadio() {
    if (!m_loggedIn)
        return;
    m_tracksHeader->setText(tr("Live radio"));
    m_currentPlaylistId.clear();
    m_currentAlbumId.clear();
    m_listKey.clear();
    resetListFilter();
    updateListDownloadButton();
    statusBar()->showMessage(tr("Loading…"));
    const int list = ++m_listGen;
    QThreadPool::globalInstance()->start([this, list] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZRadioJSON())).object();
        QVector<Track> rows;
        auto add = [&rows, this](const QJsonArray &stations, const QString &row) {
            for (const QJsonValue &v : stations) {
                const QJsonObject s = v.toObject();
                Track t;
                t.id = s.value("id").toString();
                t.name = t.station = s.value("name").toString();
                t.artworkUrl = s.value("picture").toString();
                t.unavailable = !s.value("playable").toBool();
                t.artistLine = t.unavailable ? tr("This station can't be played.") : s.value("country").toString();
                t.albumName = row;
                t.isLive = true;
                if (!t.id.isEmpty())
                    rows.push_back(t);
            }
        };
        add(o.value("favorites").toArray(), tr("Favorite stations"));
        for (const QJsonValue &v : o.value("sections").toArray())
            add(v.toObject().value("stations").toArray(), v.toObject().value("title").toString());
        const QString err = o.value("error").toString();
        QMetaObject::invokeMethod(this, [this, rows, err, list] {
            if (list != m_listGen)
                return;
            const int gen = ++m_artGen;
            m_tableTracks = rows;
            fillTrackTable(m_trackTable, rows, gen);
            statusBar()->showMessage(!err.isEmpty() ? err : rows.isEmpty() ? tr("No stations here right now.") : tr("Live radio"), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::loadFlow() { playFlowMood(QString(), QStringLiteral("Flow")); }

// Flow itself (id ""), or one of its moods or genres, in the shared track table, playing.
void MainWindow::playFlowMood(const QString &id, const QString &title) {
    if (!m_loggedIn)
        return;
    m_tracksHeader->setText(title);
    m_stack->setCurrentIndex(1);
    m_currentPlaylistId.clear();
    m_currentAlbumId.clear();
    m_listKey.clear();
    resetListFilter();
    updateListDownloadButton();          // Flow isn't a downloadable unit
    statusBar()->showMessage(tr("Loading…"));
    const QByteArray mood = id.toUtf8();
    const int list = ++m_listGen;
    QThreadPool::globalInstance()->start([this, mood, title, list] {
        const QVector<Track> tracks = parseTracks(takeJson(DZFlowJSON(cstr(mood))));
        QMetaObject::invokeMethod(this, [this, tracks, title, mood, list] {
            // A late Flow reply neither fills another list nor replaces what plays.
            if (list != m_listGen)
                return;
            const int gen = ++m_artGen;
            m_tableTracks = tracks;
            fillTrackTable(m_trackTable, tracks, gen);
            statusBar()->showMessage(title + QStringLiteral(" — ") + tr("%n track(s)", "", int(tracks.size())), 3000);
            if (!tracks.isEmpty()) {
                // Flow and its moods and genres play on endlessly: the engine tops them up.
                m_radioType = mood.isEmpty() ? QByteArrayLiteral("dynamic_page_user_radio") : QByteArrayLiteral("dynamic_page_flow_config");
                m_radioSeed = QString::fromUtf8(mood);
                playFrom(tracks, 0); // Flow auto-plays
            }
        }, Qt::QueuedConnection);
    });
}

// ---- start radio (song/artist mix) ----------------------------------------

// "Start radio" from a track: DZTrackMixJSON returns the same {tracks:[...]}
// shape as Flow, so this mirrors loadFlow — fetch on a worker, then playMix.
void MainWindow::startTrackRadio(const QString &trackId) {
    if (!m_loggedIn || trackId.isEmpty())
        return;
    statusBar()->showMessage(tr("Starting radio…"));
    const QByteArray idb = trackId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb] {
        const QVector<Track> tracks = parseTracks(takeJson(DZTrackMixJSON(cstr(idb))));
        QMetaObject::invokeMethod(this, [this, tracks] { playMix(tracks); },
                                  Qt::QueuedConnection);
    });
}

// "Start radio" from an artist: DZArtistMixJSON, same {tracks:[...]} shape.
void MainWindow::startArtistRadio(const QString &artistId) {
    if (!m_loggedIn || artistId.isEmpty())
        return;
    statusBar()->showMessage(tr("Starting radio…"));
    const QByteArray idb = artistId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb] {
        const QVector<Track> tracks = parseTracks(takeJson(DZArtistMixJSON(cstr(idb))));
        QMetaObject::invokeMethod(this, [this, tracks] { playMix(tracks); },
                                  Qt::QueuedConnection);
    });
}

// Shared radio landing: show the mix in the shared track table (stack 1) and
// auto-play from the top, exactly like Flow.
void MainWindow::playMix(const QVector<Track> &tracks) {
    if (tracks.isEmpty()) {
        statusBar()->showMessage(tr("No radio available for this"), 3000);
        return;
    }
    m_tracksHeader->setText(tr("Radio"));
    ++m_listGen; // the table is the mix's now: a loader still running drops its reply
    m_currentPlaylistId.clear();
    m_currentAlbumId.clear();
    m_listKey.clear();
    resetListFilter();
    updateListDownloadButton();
    const int gen = ++m_artGen;
    m_tableTracks = tracks;
    fillTrackTable(m_trackTable, tracks, gen);
    m_stack->setCurrentIndex(1);
    playFrom(tracks, 0);
    statusBar()->showMessage(tr("Radio — %n track(s)", "", int(tracks.size())), 3000);
}

// Global charts: tracks fill the charts track table; albums, artists and
// playlists fill the grid below (each tile opens its existing detail view).
void MainWindow::loadCharts() {
    if (!m_loggedIn)
        return;
    statusBar()->showMessage(tr("Loading…"));
    const QByteArray genre = m_chartsGenre->currentData().toString().toUtf8();
    const bool needGenres = m_chartsGenre->count() == 1;
    const int page = m_pageGen, charts = ++m_chartsGen;
    QThreadPool::globalInstance()->start([this, genre, needGenres, page, charts] {
        const QByteArray j = takeJson(DZGenreChartsJSON(cstr(genre)));
        const QByteArray gj = needGenres ? takeJson(DZGenresJSON()) : QByteArray();
        QMetaObject::invokeMethod(this, [this, j, gj, page, charts] {
            if (page != m_pageGen || charts != m_chartsGen)
                return; // the page was left, or another genre asked for since
            const QJsonObject obj = QJsonDocument::fromJson(j).object();
            const int gen = ++m_artGen;
            if (m_chartsGenre->count() == 1)
                for (const QJsonValue &g : QJsonDocument::fromJson(gj).object().value("genres").toArray())
                    if (g[QStringLiteral("id")].toString() != QStringLiteral("0"))
                        m_chartsGenre->addItem(g[QStringLiteral("name")].toString(), g[QStringLiteral("id")].toString());

            m_chartsTracks.clear();
            for (const QJsonValue &v : obj.value("tracks").toArray())
                m_chartsTracks.push_back(parseTrack(v.toObject()));
            fillTrackTable(m_chartsTrackTable, m_chartsTracks, gen);

            m_chartsAlbums.clear();
            m_chartsArtists.clear();
            m_chartsPlaylists.clear();
            for (const QJsonValue &v : obj.value("albums").toArray())
                m_chartsAlbums.push_back(parseAlbum(v.toObject()));
            for (const QJsonValue &v : obj.value("artists").toArray())
                m_chartsArtists.push_back(parseArtistInfo(v.toObject()));
            for (const QJsonValue &v : obj.value("playlists").toArray())
                m_chartsPlaylists.push_back(parsePlaylist(v.toObject()));

            // kind tags in UserRole: 0 album, 1 playlist, 2 artist.
            m_chartsResults->clear();
            auto addTile = [this, gen](const QString &text, const QString &art,
                                       int kind, int idx) {
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), text);
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, kind);
                it->setData(Qt::UserRole + 1, idx);
                m_chartsResults->addItem(it);
                if (!art.isEmpty())
                    fetchImage(art, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            };
            for (int i = 0; i < m_chartsAlbums.size(); ++i)
                addTile(m_chartsAlbums[i].name + "\n" + m_chartsAlbums[i].artistLine,
                        m_chartsAlbums[i].artworkUrl, 0, i);
            for (int i = 0; i < m_chartsArtists.size(); ++i)
                addTile(m_chartsArtists[i].name + "\n" + tr("Artist"),
                        m_chartsArtists[i].artworkUrl, 2, i);
            for (int i = 0; i < m_chartsPlaylists.size(); ++i)
                addTile(m_chartsPlaylists[i].name + "\n" + m_chartsPlaylists[i].owner,
                        m_chartsPlaylists[i].artworkUrl, 1, i);

            statusBar()->showMessage(
                tr("Charts — %n track(s)", "", int(m_chartsTracks.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::loadPlaylists() {
    if (!m_loggedIn)
        return;
    statusBar()->showMessage(tr("Loading…"));
    QThreadPool::globalInstance()->start([this] {
        QVector<Playlist> ps;
        const QJsonObject obj = QJsonDocument::fromJson(takeJson(DZPlaylistsJSON())).object();
        for (const QJsonValue &v : obj.value("playlists").toArray())
            ps.push_back(parsePlaylist(v.toObject()));
        QMetaObject::invokeMethod(this, [this, ps] {
            const int gen = ++m_artGen;
            m_playlists = ps;
            m_playlistGrid->clear();
            for (int i = 0; i < ps.size(); ++i) {
                const Playlist &p = ps[i];
                auto *it = new QListWidgetItem(
                    QIcon(placeholderPix(120)),
                    p.name + "\n" + tr("%n track(s)", "", p.trackCount));
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, i);
                m_playlistGrid->addItem(it);
                if (!p.artworkUrl.isEmpty())
                    fetchImage(p.artworkUrl, gen, QSize(120, 120), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            statusBar()->showMessage(tr("%n playlist(s)", "", int(ps.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::openPlaylist(const Playlist &p) {
    statusBar()->showMessage(tr("Loading…"));
    m_tracksHeader->setText(p.owner.isEmpty() ? p.name : p.name + "   ·   " + p.owner);
    m_currentPlaylistId = p.id; // enables "Remove from this playlist" in the track menu
    m_listKey = QStringLiteral("playlist:") + p.id;
    resetListFilter();
    m_currentPlaylistName = p.name;
    m_currentAlbumId.clear();
    updateListDownloadButton(); // shows "Download playlist"
    const QByteArray id = p.id.toUtf8();
    const int list = ++m_listGen;
    const bool named = !m_currentPlaylistName.isEmpty();
    QThreadPool::globalInstance()->start([this, id, list, named] {
        const QByteArray js = takeJson(DZPlaylistTracksJSON(cstr(id)));
        const QVector<Track> tracks = parseTracks(js);
        // Opened by its id alone (a channel card, a link): the playlist's own title and owner.
        const QJsonObject head = QJsonDocument::fromJson(js).object();
        QMetaObject::invokeMethod(this, [this, tracks, list, named, head] {
            if (list != m_listGen)
                return;
            if (!named && !head.value("title").toString().isEmpty()) {
                m_currentPlaylistName = head.value("title").toString();
                const QString owner = head.value("owner").toString();
                m_tracksHeader->setText(owner.isEmpty() ? m_currentPlaylistName : m_currentPlaylistName + "   ·   " + owner);
            }
            adoptList(tracks);
            m_stack->setCurrentIndex(1); // track table page
            statusBar()->showMessage(tr("%n track(s)", "", int(tracks.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::openAlbum(const Album &a) {
    statusBar()->showMessage(tr("Loading…"));
    m_tracksHeader->setText(a.artistLine.isEmpty() ? a.name : a.name + "   ·   " + a.artistLine);
    m_currentPlaylistId.clear(); // album is not a removable-from playlist
    m_currentAlbumId = a.id;
    m_listKey = QStringLiteral("album:") + a.id;
    resetListFilter();
    m_currentAlbumName = a.name;
    updateListDownloadButton(); // shows "Download album"
    const QByteArray id = a.id.toUtf8();
    const int list = ++m_listGen;
    const bool named = !m_currentAlbumName.isEmpty();
    QThreadPool::globalInstance()->start([this, id, list, named] {
        const QByteArray js = takeJson(DZAlbumTracksJSON(cstr(id)));
        const QVector<Track> tracks = parseTracks(js);
        // Opened by its id alone (a channel card, a link): the album's own title and owner.
        const QJsonObject head = QJsonDocument::fromJson(js).object();
        QMetaObject::invokeMethod(this, [this, tracks, list, named, head] {
            if (list != m_listGen)
                return;
            if (!named && !head.value("title").toString().isEmpty()) {
                m_currentAlbumName = head.value("title").toString();
                const QString owner = head.value("owner").toString();
                m_tracksHeader->setText(owner.isEmpty() ? m_currentAlbumName : m_currentAlbumName + "   ·   " + owner);
            }
            adoptList(tracks);
            m_stack->setCurrentIndex(1); // track table page
            statusBar()->showMessage(tr("%n track(s)", "", int(tracks.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::runSearch() {
    if (!m_loggedIn)
        return;
    const QString q = m_searchEdit->text().trimmed();
    if (q.isEmpty()) {
        showSearchHistory();
        return;
    }
    statusBar()->showMessage(tr("Searching…"));
    m_searchHistoryBox->setVisible(false);
    m_searchBody->setVisible(true);
    const QByteArray qb = q.toUtf8();
    const int search = ++m_searchGen;
    QThreadPool::globalInstance()->start([this, qb, search] {
        DZAddSearchQuery(cstr(qb)); // this device's recent searches (a submitted one only)
        const QByteArray j = takeJson(DZSearchJSON(cstr(qb)));
        const QByteArray b = takeJson(DZBestResultJSON(cstr(qb)));
        const QByteArray st = takeJson(DZSearchStationsJSON(cstr(qb), 20));
        QMetaObject::invokeMethod(this, [this, j, b, st, search] {
            if (search != m_searchGen)
                return; // a later search's reply is the one shown
            const QJsonObject obj = QJsonDocument::fromJson(j).object();
            const int gen = ++m_artGen;

            m_searchTracks.clear();
            for (const QJsonValue &v : obj.value("tracks").toArray())
                m_searchTracks.push_back(parseTrack(v.toObject()));
            fillTrackTable(m_searchTrackTable, m_searchTracks, gen);

            m_searchAlbums.clear();
            m_searchArtists.clear();
            m_searchPlaylists.clear();
            for (const QJsonValue &v : obj.value("albums").toArray())
                m_searchAlbums.push_back(parseAlbum(v.toObject()));
            for (const QJsonValue &v : obj.value("artists").toArray())
                m_searchArtists.push_back(parseArtistInfo(v.toObject()));
            for (const QJsonValue &v : obj.value("playlists").toArray())
                m_searchPlaylists.push_back(parsePlaylist(v.toObject()));

            // kind tags in UserRole: 0 album, 2 artist, 1 playlist (matches the
            // itemActivated router above and the charts grid convention).
            m_searchResults->clear();
            for (int i = 0; i < m_searchAlbums.size(); ++i) {
                const Album &a = m_searchAlbums[i];
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), a.name + "\n" + a.artistLine);
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, 0);
                it->setData(Qt::UserRole + 1, i);
                m_searchResults->addItem(it);
                if (!a.artworkUrl.isEmpty())
                    fetchImage(a.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            for (int i = 0; i < m_searchArtists.size(); ++i) {
                const ArtistInfo &a = m_searchArtists[i];
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), a.name + "\n" + tr("Artist"));
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, 2);
                it->setData(Qt::UserRole + 1, i);
                m_searchResults->addItem(it);
                if (!a.artworkUrl.isEmpty())
                    fetchImage(a.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            for (int i = 0; i < m_searchPlaylists.size(); ++i) {
                const Playlist &p = m_searchPlaylists[i];
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), p.name + "\n" + p.owner);
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, 1);
                it->setData(Qt::UserRole + 1, i);
                m_searchResults->addItem(it);
                if (!p.artworkUrl.isEmpty())
                    fetchImage(p.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            // Stations found (live radio), kind 3: a station plays at once.
            m_searchStations.clear();
            for (const QJsonValue &v : QJsonDocument::fromJson(st).array()) {
                const QJsonObject s = v.toObject();
                Track t;
                t.id = s.value("id").toString();
                t.name = t.station = s.value("name").toString();
                t.artworkUrl = s.value("picture").toString();
                t.unavailable = !s.value("playable").toBool();
                t.artistLine = t.unavailable ? tr("This station can't be played.") : s.value("country").toString();
                t.albumName = tr("Stations");
                t.isLive = true;
                m_searchStations.push_back(t);
            }
            for (int i = 0; i < m_searchStations.size(); ++i) {
                const Track &s = m_searchStations[i];
                auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), s.name + "\n" + tr("Live radio"));
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, 3);
                it->setData(Qt::UserRole + 1, i);
                m_searchResults->addItem(it);
                if (!s.artworkUrl.isEmpty())
                    fetchImage(s.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            showBest(QJsonDocument::fromJson(b).object(), gen);
            applySearchFilter();
            statusBar()->clearMessage();
        }, Qt::QueuedConnection);
    });
}

// ---- favorites (like / unlike) -------------------------------------------

// Paint the like button for the given liked state.
void MainWindow::setLikeButton(bool liked) {
    m_likeBtn->setIcon(symbol(QStringLiteral("favorite"), liked ? QColor(kAccent) : QColor()));
    m_likeBtn->setText(QString());
    m_likeBtn->setChecked(liked);
    m_likeBtn->setStyleSheet(liked ? QString("QToolButton{color:%1;}").arg(kAccent)
                                   : QString());
    m_likeBtn->setToolTip(liked ? tr("Unlike")
                                : tr("Like"));
}

// A station's heart: shown at once, kept when the engine took it.
void MainWindow::toggleStationFavorite(const QString &id) {
    const QString key = itemKey("live", id);
    const bool on = !m_favKeys.contains(key);
    if (on) m_favKeys.insert(key); else m_favKeys.remove(key);
    refreshLikeIndicators();
    refreshLikeButton();
    if (on && m_hasCurrent && m_current.id == id)
        popHeart();
    const QByteArray ib = id.toUtf8();
    QThreadPool::globalInstance()->start([this, ib, on, key] {
        const bool ok = DZSetFavorite(cstr(QByteArrayLiteral("livestream")), cstr(ib), on ? 1 : 0) == 1;
        QMetaObject::invokeMethod(this, [this, ok, on, key] {
            if (!ok) {
                if (on) m_favKeys.remove(key); else m_favKeys.insert(key);
                statusBar()->showMessage(on ? tr("Couldn't add to favorites") : tr("Couldn't remove from favorites"), 3000);
            }
            refreshLikeIndicators();
            refreshLikeButton();
        }, Qt::QueuedConnection);
    });
}

// The engine's line for why an item of kind refuses action, in the app's language; empty when
// it allows it.
// The engine's sentence for key (engine.Text) in the app's language.
static QString engineText(const QByteArray &key) {
    const QByteArray loc = QLocale().name().toUtf8();
    return QString::fromUtf8(takeJson(DZText(cstr(key), cstr(loc))));
}

QString MainWindow::refusalText(const char *kind, const char *action) {
    const QByteArray k(kind), a(action);
    const QByteArray reason = takeJson(DZRefusal(cstr(k), cstr(a)));
    if (reason.isEmpty())
        return QString();
    const QByteArray loc = QLocale().name().toUtf8();
    return QString::fromUtf8(takeJson(DZRefusalText(cstr(reason), cstr(loc))));
}

// allows asks only whether the engine refuses; the sentence is made when one is shown.
bool MainWindow::allows(const char *kind, const char *action) {
    const QByteArray k(kind), a(action);
    return takeJson(DZRefusal(cstr(k), cstr(a))).isEmpty();
}

// An item's key in the favorites set: "track:<id>", "livestream:<id>" for a station, ...
QString MainWindow::itemKey(const char *kind, const QString &id) {
    const QByteArray k(kind), ib = id.toUtf8();
    return QString::fromUtf8(takeJson(DZItemKey(cstr(k), cstr(ib))));
}

// A row's heart by the engine's key for its kind: a track's like, a station's favorite.
bool MainWindow::itemLiked(const Track &t) {
    if (qstrcmp(t.kind(), "track") == 0)
        return m_likedIds.contains(t.id);
    return m_favKeys.contains(itemKey(t.kind(), t.id));
}

// The track the transport heart likes: the playing track, or the song a station plays now
// (the engine's DZHeartKey); empty when there is none. A station's own favorite is in its menu.
QString MainWindow::heartTrack() {
    if (!m_hasCurrent || m_currentIsEpisode || m_current.id.isEmpty())
        return {};
    const QByteArray k(m_current.kind()), ib = m_current.id.toUtf8();
    const QString key = QString::fromUtf8(takeJson(DZHeartKey(cstr(k), cstr(ib))));
    return key.startsWith(QLatin1String("track:")) ? key.mid(6) : QString();
}

// Refresh the heart from the local liked-state mirror for the current track.
void MainWindow::refreshLikeButton() {
    const QString id = heartTrack();
    m_likeBtn->setEnabled(!id.isEmpty());
    setLikeButton(!id.isEmpty() && m_likedIds.contains(id));
}

// Transport heart: like/unlike whatever is playing. No is-liked query exists, so
// the intended state is shown immediately and reconciled from the result.
void MainWindow::toggleLikeCurrent() {
    if (!m_hasCurrent || m_current.id.isEmpty()) {
        statusBar()->showMessage(tr("Nothing is playing"), 3000);
        return;
    }
    if (m_currentIsEpisode) {
        statusBar()->showMessage(tr("Podcast episodes can't be liked"), 3000);
        return;
    }
    const QString id = heartTrack(); // a station's: the song it plays now
    if (id.isEmpty())
        return;
    const bool like = !m_likedIds.contains(id);
    setLikeButton(like); // optimistic; reconciled by likeTrack's result
    if (like)
        popHeart();
    likeTrack(id, like);
}

// One-shot like/unlike on a worker; updates the local mirror + heart on success.
void MainWindow::likeTrack(const QString &trackId, bool like) {
    if (!m_loggedIn || trackId.isEmpty())
        return;
    const QByteArray idb = trackId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb, trackId, like] {
        const int okRes = like ? DZAddFavorite(cstr(idb)) : DZRemoveFavorite(cstr(idb));
        QMetaObject::invokeMethod(this, [this, okRes, trackId, like] {
            if (okRes) {
                if (like)
                    m_likedIds.insert(trackId);
                else
                    m_likedIds.remove(trackId);
                statusBar()->showMessage(like ? tr("Added to Liked Songs")
                                              : tr("Removed from Liked Songs"),
                                         3000);
            } else {
                statusBar()->showMessage(tr("Couldn't update Liked Songs"), 3000);
            }
            refreshLikeIndicators();
            refreshLikeButton(); // paint the true state (also reverts a failed toggle)
        }, Qt::QueuedConnection);
    });
}

// ---- download -------------------------------------------------------------

// Save a track to the download folder (premium-only): an engine job (startDownload) with its
// progress and Cancel in Settings › Downloads.
void MainWindow::download(const QString &id) { startDownload(QStringLiteral("track"), id, QString()); }

// Save the current / a chosen track for OFFLINE playback (premium-only). Unlike
// download() (which exports a file to the shared folder), this stores the track
// in the engine's offline store: DZPinOffline records the pin and fetches the
// track in the background. Runs on a worker like every blocking DZ* call; once
// the pin is taken the id joins m_offlineIds so the "downloaded" indicator
// lights up everywhere.
void MainWindow::downloadForOffline(const Track &t) {
    if (!m_loggedIn || t.id.isEmpty())
        return;
    if (!m_premium) { // belt-and-braces: the menu entries are disabled on Free plans
        statusBar()->showMessage(tr("Downloads require a paid Deezer plan"), 4000);
        return;
    }
    if (m_offlineIds.contains(t.id)) {
        statusBar()->showMessage(tr("Already available offline"), 3000);
        return;
    }
    statusBar()->showMessage(tr("Saving for offline…"));
    const QByteArray idb = t.id.toUtf8();
    const QString origId = t.id;
    QThreadPool::globalInstance()->start([this, idb, origId] {
        // takeJson frees the malloc'd result. The fetch runs engine-side.
        const QByteArray kind("track");
        const QByteArray status = takeJson(DZPinOffline(cstr(kind), cstr(idb)));
        const QString err = QJsonDocument::fromJson(status).object().value("error").toString();
        QMetaObject::invokeMethod(this, [this, err, origId] {
            if (err.isEmpty()) {
                m_offlineIds.insert(origId);
                refreshOfflineIndicators();
                statusBar()->showMessage(tr("Available offline"), 5000);
            } else {
                statusBar()->showMessage(tr("Offline download failed"), 5000);
                QMessageBox::warning(this, tr("Keep offline"), err);
            }
        }, Qt::QueuedConnection);
    });
}

// Repaint the "downloaded" markers after m_offlineIds changes: the now-playing
// badge, the title cells of every populated track table (in place — no art
// refetch) and the Up-Next panel.
void MainWindow::refreshOfflineIndicators() {
    m_offlineBadge->setVisible(m_hasCurrent && !m_currentIsEpisode &&
                               m_offlineIds.contains(m_current.id));
    auto repaint = [this](QTableWidget *tbl, const QVector<Track> &vec) {
        if (!tbl)
            return;
        const int n = qMin(tbl->rowCount(), int(vec.size()));
        for (int i = 0; i < n; ++i)
            if (auto *it = tbl->item(i, 0))
                it->setText(displayTitle(vec.at(i)));
    };
    repaint(m_trackTable,       m_tableTracks);
    repaint(m_searchTrackTable, m_searchTracks);
    repaint(m_artistTopTable,   m_artistTopTracks);
    repaint(m_chartsTrackTable, m_chartsTracks);
    repaint(m_historyTable,     m_historyTracks);
    refreshQueuePanel();
}

// A whole album or playlist to the download folder (premium-only), as one engine job.
void MainWindow::downloadAlbum(const QString &id, const QString &name) {
    startDownload(QStringLiteral("album"), id, name);
}
void MainWindow::downloadPlaylist(const QString &id, const QString &name) {
    startDownload(QStringLiteral("playlist"), id, name);
}

// Header "Download album/playlist" button: dispatch to whichever unit the shared
// track table is currently showing (album takes precedence, then playlist).
void MainWindow::downloadCurrentList() {
    if (!m_currentAlbumId.isEmpty())
        downloadAlbum(m_currentAlbumId, m_currentAlbumName);
    else if (!m_currentPlaylistId.isEmpty())
        downloadPlaylist(m_currentPlaylistId, m_currentPlaylistName);
}

// Show + label the header download button for the current view. Hidden for
// non-unit views (Liked Songs / Flow / Radio / search etc.); shown but greyed
// out with a hint on Free plans, mirroring the single-track menu entry.
void MainWindow::updateListDownloadButton() {
    if (!m_downloadListBtn)
        return;
    const bool album    = !m_currentAlbumId.isEmpty();
    const bool playlist = !m_currentPlaylistId.isEmpty();
    m_listMoreBtn->setVisible(album || playlist);
    if (!album && !playlist) {
        m_downloadListBtn->setVisible(false);
        return;
    }
    m_downloadListBtn->setText(album ? tr("Download album")
                                     : tr("Download playlist"));
    m_downloadListBtn->setVisible(true);
    m_downloadListBtn->setEnabled(m_premium);
    m_downloadListBtn->setToolTip(m_premium ? QString()
                                            : tr("Requires a paid Deezer plan"));
}

// ---- add to playlist ------------------------------------------------------

// Load the user's playlists (fresh) then show the picker on the GUI thread.
void MainWindow::addTrackToPlaylist(const Track &t, const QString &kind) {
    if (!m_loggedIn || t.id.isEmpty())
        return;
    statusBar()->showMessage(tr("Loading…"));
    QThreadPool::globalInstance()->start([this, t, kind] {
        // The account's own, kept by the engine: Deezer refuses adding to another's playlist.
        QVector<Playlist> ps;
        const QJsonObject obj =
            QJsonDocument::fromJson(takeJson(DZOwnPlaylistsJSON())).object();
        for (const QJsonValue &v : obj.value("playlists").toArray())
            ps.push_back(parsePlaylist(v.toObject()));
        QMetaObject::invokeMethod(this, [this, t, ps, kind] {
            statusBar()->clearMessage();
            showAddToPlaylistPicker(t, ps, kind);
        }, Qt::QueuedConnection);
    });
}

// kind "album" or "playlist": t.id is that list, added whole (DZAddCollectionToPlaylist).
void MainWindow::showAddToPlaylistPicker(const Track &t, const QVector<Playlist> &ps, const QString &kind) {
    const QByteArray kb = kind.toUtf8();
    // One track, or a whole list in one request: 1 when Deezer took it.
    auto add = [kb](const QByteArray &pid, const QByteArray &tid) {
        if (kb.isEmpty())
            return DZAddToPlaylist(cstr(pid), cstr(tid)) == 1 ? 1 : 0;
        const int n = DZAddCollectionToPlaylist(cstr(kb), cstr(tid), cstr(pid));
        return n > 0 ? 1 : n == 0 ? 2 : 0; // 2: the list had nothing playable to add
    };
    QDialog dlg(this);
    dlg.setWindowTitle(tr("Add to playlist"));
    auto *v = new QVBoxLayout(&dlg);
    v->addWidget(new QLabel(tr("Add \"%1\" to:").arg(t.name)));
    auto *list = new QListWidget;
    auto *newItem = new QListWidgetItem(QStringLiteral("＋  ") + tr("New playlist…"));
    newItem->setData(Qt::UserRole, -1);
    list->addItem(newItem);
    for (int i = 0; i < ps.size(); ++i) {
        if (ps[i].id == t.id)
            continue; // a playlist is not added to itself
        auto *it = new QListWidgetItem(ps[i].name);
        it->setData(Qt::UserRole, i);
        list->addItem(it);
    }
    list->setCurrentRow(0);
    v->addWidget(list, 1);
    auto *bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel);
    v->addWidget(bb);
    connect(bb, &QDialogButtonBox::accepted, &dlg, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, &dlg, &QDialog::reject);
    connect(list, &QListWidget::itemActivated, &dlg, &QDialog::accept);
    if (dlg.exec() != QDialog::Accepted)
        return;
    QListWidgetItem *sel = list->currentItem();
    if (!sel)
        return;
    const int idx = sel->data(Qt::UserRole).toInt();

    if (idx < 0) {
        // "New playlist…": prompt, create, then add the track to the new id.
        bool ok = false;
        const QString name = QInputDialog::getText(
            this, tr("New playlist"), tr("Playlist name:"),
            QLineEdit::Normal, QString(), &ok).trimmed();
        if (!ok || name.isEmpty())
            return;
        const QByteArray nb = name.toUtf8();
        const QByteArray tid = t.id.toUtf8();
        QThreadPool::globalInstance()->start([this, nb, tid, name, add] {
            const QByteArray j = takeJson(DZCreatePlaylist(cstr(nb), cstr(QByteArray())));
            const QString pid = QJsonDocument::fromJson(j).object().value("id").toString();
            int added = 0;
            if (!pid.isEmpty()) {
                const QByteArray pidb = pid.toUtf8();
                added = add(pidb, tid);
            }
            QMetaObject::invokeMethod(this, [this, name, pid, added] {
                if (pid.isEmpty())
                    statusBar()->showMessage(tr("Couldn't create playlist"), 3000);
                else
                    statusBar()->showMessage(added == 1 ? tr("Added to new playlist \"%1\"").arg(name)
                                             : added == 2 ? tr("No playable tracks")
                                                          : tr("Created \"%1\" but couldn't add the track").arg(name),
                                             3000);
            }, Qt::QueuedConnection);
        });
        return;
    }

    if (idx >= ps.size())
        return;
    const QString plName = ps[idx].name;
    const QByteArray pid = ps[idx].id.toUtf8();
    const QByteArray tid = t.id.toUtf8();
    QThreadPool::globalInstance()->start([this, pid, tid, plName, add] {
        const int added = add(pid, tid);
        QMetaObject::invokeMethod(this, [this, added, plName] {
            statusBar()->showMessage(added == 1 ? tr("Added to \"%1\"").arg(plName)
                                     : added == 2 ? tr("No playable tracks")
                                                  : tr("Couldn't add to \"%1\"").arg(plName), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::removeFromCurrentPlaylist(const Track &t, int row) {
    if (m_currentPlaylistId.isEmpty() || t.id.isEmpty())
        return;
    const QString plid = m_currentPlaylistId;
    const QByteArray pid = plid.toUtf8();
    const QByteArray tid = t.id.toUtf8();
    const QString tid2 = t.id;
    QThreadPool::globalInstance()->start([this, pid, tid, plid, tid2, row] {
        const int okRes = DZRemoveFromPlaylist(cstr(pid), cstr(tid));
        QMetaObject::invokeMethod(this, [this, okRes, plid, tid2, row] {
            if (!okRes) {
                statusBar()->showMessage(tr("Couldn't remove from playlist"), 3000);
                return;
            }
            statusBar()->showMessage(tr("Removed from playlist"), 3000);
            // Drop the row locally if the table still shows this playlist + track.
            if (m_currentPlaylistId == plid && row >= 0 && row < m_tableTracks.size() &&
                m_tableTracks[row].id == tid2) {
                m_tableTracks.removeAt(row);
                const int gen = ++m_artGen;
                fillTrackTable(m_trackTable, m_tableTracks, gen);
            }
            if (m_currentPlaylistId == plid)
                for (int i = 0; i < m_listAll.size(); ++i)
                    if (m_listAll[i].id == tid2) {
                        m_listAll.removeAt(i);
                        break;
                    }
        }, Qt::QueuedConnection);
    });
}

// ---- playlist management (create / rename / delete) -----------------------

void MainWindow::createPlaylist() {
    if (!m_loggedIn)
        return;
    bool ok = false;
    const QString name = QInputDialog::getText(
        this, tr("New playlist"), tr("Playlist name:"),
        QLineEdit::Normal, QString(), &ok).trimmed();
    if (!ok || name.isEmpty())
        return;
    const QByteArray nb = name.toUtf8();
    QThreadPool::globalInstance()->start([this, nb, name] {
        const QByteArray j = takeJson(DZCreatePlaylist(cstr(nb), cstr(QByteArray())));
        const QString id = QJsonDocument::fromJson(j).object().value("id").toString();
        QMetaObject::invokeMethod(this, [this, name, id] {
            if (id.isEmpty()) {
                statusBar()->showMessage(tr("Couldn't create playlist"), 3000);
            } else {
                statusBar()->showMessage(tr("Created \"%1\"").arg(name), 3000);
                loadPlaylists(); // refresh the grid
            }
        }, Qt::QueuedConnection);
    });
}

void MainWindow::renamePlaylist(const Playlist &p) {
    if (!m_loggedIn || p.id.isEmpty())
        return;
    bool ok = false;
    const QString name = QInputDialog::getText(
        this, tr("Rename playlist"), tr("New name:"),
        QLineEdit::Normal, p.name, &ok).trimmed();
    if (!ok || name.isEmpty() || name == p.name)
        return;
    const QByteArray idb = p.id.toUtf8();
    const QByteArray nb = name.toUtf8();
    QThreadPool::globalInstance()->start([this, idb, nb, name] {
        const int okRes = DZRenamePlaylist(cstr(idb), cstr(nb));
        QMetaObject::invokeMethod(this, [this, okRes, name] {
            statusBar()->showMessage(okRes
                ? tr("Renamed to \"%1\"").arg(name)
                : tr("Couldn't rename playlist"), 3000);
            if (okRes)
                loadPlaylists();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::deletePlaylist(const Playlist &p) {
    if (!m_loggedIn || p.id.isEmpty())
        return;
    if (QMessageBox::question(this, tr("Delete playlist"),
            tr("Delete \"%1\"? This cannot be undone.").arg(p.name))
        != QMessageBox::Yes)
        return;
    const QByteArray idb = p.id.toUtf8();
    QThreadPool::globalInstance()->start([this, idb] {
        const int okRes = DZDeletePlaylist(cstr(idb));
        QMetaObject::invokeMethod(this, [this, okRes] {
            statusBar()->showMessage(okRes ? tr("Playlist deleted")
                                           : tr("Couldn't delete playlist"),
                                     3000);
            if (okRes)
                loadPlaylists();
        }, Qt::QueuedConnection);
    });
}

// Clean up: the engine finds later copies and tracks Deezer no longer streams and words the
// question; yes removes them.
void MainWindow::cleanUpPlaylist(const Playlist &p) {
    const QByteArray idb = p.id.toUtf8();
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self, idb, p] {
        const QJsonObject r = QJsonDocument::fromJson(takeJson(DZPlaylistCleanupJSON(cstr(idb)))).object();
        QMetaObject::invokeMethod(qApp, [self, r, p] {
            if (!self)
                return;
            const QString question = r.value("question").toString();
            if (question.isEmpty()) {
                self->statusBar()->showMessage(r.value("line").toString(), 3000);
                return;
            }
            if (QMessageBox::question(self, p.name, question) != QMessageBox::Yes)
                return;
            QJsonArray ids;
            for (const char *group : {"duplicates", "unavailable"})
                for (const QJsonValue &t : r.value(QLatin1String(group)).toArray())
                    ids.append(t[QStringLiteral("id")]);
            const QByteArray idb2 = p.id.toUtf8(), idsb = QJsonDocument(ids).toJson(QJsonDocument::Compact);
            const QString removed = r.value("removed").toString();
            QThreadPool::globalInstance()->start([self, idb2, idsb, removed] {
                const int ok = DZRemoveFromPlaylistAll(cstr(idb2), cstr(idsb));
                QMetaObject::invokeMethod(qApp, [self, ok, removed] {
                    if (self)
                        self->statusBar()->showMessage(ok ? removed : tr("Try again later."), 3000);
                }, Qt::QueuedConnection);
            });
        }, Qt::QueuedConnection);
    });
}

// Import a playlist from a CSV file, named after the file; the engine's line says how it went.
void MainWindow::importPlaylist() {
    const QString path = QFileDialog::getOpenFileName(this, engineText("importPlaylist"), QString(), QStringLiteral("CSV (*.csv)"));
    if (path.isEmpty())
        return;
    QFile f(path);
    if (!f.open(QIODevice::ReadOnly)) {
        statusBar()->showMessage(f.errorString(), 3000);
        return;
    }
    const QByteArray data = f.readAll(), title = QFileInfo(path).completeBaseName().toUtf8();
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self, data, title] {
        const QJsonObject r = QJsonDocument::fromJson(takeJson(DZImportPlaylistCSV(cstr(data), cstr(title)))).object();
        QMetaObject::invokeMethod(qApp, [self, r] {
            if (!self)
                return;
            const QString line = r.value("line").toString();
            self->statusBar()->showMessage(line.isEmpty() ? tr("Try again later.") : line, 5000);
            self->loadPlaylists();
        }, Qt::QueuedConnection);
    });
}

// Export the listening history to a CSV file the user names.
void MainWindow::exportHistory() {
    const QString path = QFileDialog::getSaveFileName(this, engineText("exportHistory"), QStringLiteral("purpledisc-history.csv"), QStringLiteral("CSV (*.csv)"));
    if (path.isEmpty())
        return;
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self, path] {
        const QByteArray csv = takeJson(DZHistoryCSV());
        QFile f(path);
        const bool ok = f.open(QIODevice::WriteOnly | QIODevice::Truncate) && f.write(csv) == csv.size();
        QMetaObject::invokeMethod(qApp, [self, ok] {
            if (self)
                self->statusBar()->showMessage(ok ? engineText("saved") : tr("Try again later."), 3000);
        }, Qt::QueuedConnection);
    });
}

// ---- lyrics + artist pages ------------------------------------------------

// Right-click menu shared by every track table: jump to the row's artist, show
// its lyrics, like it, or add it to a playlist. When the shared table is showing
// a playlist, a "Remove from this playlist" entry appears too. src points at the
// QVector backing the table's rows.
void MainWindow::installTrackMenu(QTableWidget *table, QVector<Track> *src) {
    connect(table, &QTableWidget::cellClicked, this, [this, src](int row, int col) {
        if (col != 4 || row < 0 || row >= src->size() || src->at(row).id.isEmpty() || src->at(row).isEpisode)
            return;
        if (!allows(src->at(row).kind(), "like")) { // a station's heart is its favorite
            toggleStationFavorite(src->at(row).id);
            return;
        }
        const QString id = src->at(row).id;
        const bool like = !m_likedIds.contains(id);
        // Shown at once; likeTrack's result paints the true state.
        if (like)
            m_likedIds.insert(id);
        else
            m_likedIds.remove(id);
        refreshLikeIndicators();
        if (m_hasCurrent && m_current.id == id) {
            refreshLikeButton();
            if (like)
                popHeart();
        }
        if (like)
            m_likedIds.remove(id); // likeTrack adds it back once Deezer took it
        else
            m_likedIds.insert(id);
        likeTrack(id, like);
    });
    table->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(table, &QWidget::customContextMenuRequested, this,
            [this, table, src](const QPoint &pos) {
                const int row = table->rowAt(pos.y());
                if (row < 0 || row >= src->size())
                    return;
                trackMenu(src->at(row), TrackMenuAt::Table, table->viewport()->mapToGlobal(pos), row,
                          table == m_trackTable && !m_currentPlaylistId.isEmpty() &&
                              m_favKeys.contains(QStringLiteral("own:") + m_currentPlaylistId));
            });
}

void MainWindow::trackMenu(Track t, TrackMenuAt at, const QPoint &global, int row, bool inOwnPlaylist) {
    if (t.isLive) { // a station: what a station can do, the engine says
        itemMenu(QStringLiteral("livestream"), t.id, t.name, QString(), global);
        return;
    }
    QMenu menu(this);
    QAction *play = nullptr, *up = nullptr, *down = nullptr, *rem = nullptr;
    QAction *playNext = nullptr, *addQueue = nullptr;
    if (at == TrackMenuAt::Queue) {
        play = menu.addAction(tr("Play now"));
        up   = menu.addAction(tr("Move up"));
        down = menu.addAction(tr("Move down"));
        up->setEnabled(row > 0);
        down->setEnabled(row < m_queue.size() - 1);
        rem  = menu.addAction(tr("Remove from queue"));
        rem->setEnabled(row != m_queueIndex); // never yank the playing track
        menu.addSeparator();
    } else if (at == TrackMenuAt::Table) {
        playNext = menu.addAction(tr("Play next"));
        addQueue = menu.addAction(tr("Add to queue"));
        menu.addSeparator();
    }
    // The order every app uses: queue, playlist and like, download and offline, share, open.
    // What the item's kind refuses (an episode: like, playlist, download, offline, radio) is left out.
    const bool liked = m_likedIds.contains(t.id);
    const char *kind = t.kind();
    QAction *addPl = allows(kind, "playlist") ? menu.addAction(tr("Add to playlist…")) : nullptr;
    QAction *like  = allows(kind, "like") ? menu.addAction(liked ? tr("Unlike") : tr("Like")) : nullptr;
    if (like && at == TrackMenuAt::Bar)
        like->setShortcut(QKeySequence(QStringLiteral("Ctrl+L")));
    QAction *removePl = inOwnPlaylist ? menu.addAction(tr("Remove from this playlist")) : nullptr;
    QAction *moveUp = nullptr, *moveDown = nullptr;
    if (inOwnPlaylist && m_listFilter->text().trimmed().isEmpty() && row >= 0) { // the whole list, in its order
        moveUp = menu.addAction(tr("Move up"));
        moveDown = menu.addAction(tr("Move down"));
        moveUp->setEnabled(row > 0);
        moveDown->setEnabled(row < m_tableTracks.size() - 1);
    }
    menu.addSeparator();
    // Downloads are premium-only: shown always so they're found, greyed with a hint on Free.
    QAction *dl = allows(kind, "download") ? menu.addAction(tr("Download")) : nullptr;
    QAction *off = allows(kind, "offline") ? menu.addAction(tr("Keep offline")) : nullptr;
    if (off && m_offlineIds.contains(t.id)) {
        off->setEnabled(false);
        off->setText(tr("Available offline"));
    }
    if (!m_premium) {
        if (dl) {
            dl->setEnabled(false);
            dl->setToolTip(tr("Requires a paid Deezer plan"));
        }
        if (off && off->isEnabled()) {
            off->setEnabled(false);
            off->setToolTip(tr("Requires a paid Deezer plan"));
        }
        menu.setToolTipsVisible(true);
    }
    // An episode: its place and Mark as played or unplayed.
    QAction *played = nullptr;
    if (t.isEpisode) {
        played = menu.addAction(m_heardEpisodes.contains(t.id) ? tr("Mark as unplayed") : tr("Mark as played"));
    }
    menu.addSeparator();
    QAction *link = menu.addAction(tr("Copy link"));
    menu.addSeparator();
    QAction *goArtist = t.isEpisode ? nullptr : menu.addAction(tr("Go to artist"));
    if (goArtist)
        goArtist->setEnabled(!t.artistId.isEmpty());
    QAction *goAlbum = t.albumId.isEmpty() || m_listKey == QStringLiteral("album:") + t.albumId
                           ? nullptr : menu.addAction(tr("Go to album"));
    QAction *showLy = t.isEpisode ? nullptr : menu.addAction(tr("Show lyrics"));
    if (showLy && at == TrackMenuAt::Bar)
        showLy->setShortcut(QKeySequence(QStringLiteral("Ctrl+Shift+L")));
    QAction *radio = allows(kind, "radio") ? menu.addAction(tr("Start radio")) : nullptr;
    QAction *details = nullptr, *pin = nullptr, *ban = nullptr, *report = nullptr;
    if (!t.isEpisode) {
        details = menu.addAction(tr("Track details"));
        menu.addSeparator();
        pin = menu.addAction(isPinned(QStringLiteral("Track"), t.id) ? tr("Unpin from Home") : tr("Pin to Home"));
        ban = menu.addAction(tr("Don't recommend this track"));
        report = menu.addAction(tr("Report a problem"));
    }
    QAction *chosen = menu.exec(global);
    if (!chosen)
        return;
    if (!chosen->isEnabled())      return;
    if (chosen == play)            queueJumpTo(row);
    else if (chosen == up)         queueMove(row, row - 1);
    else if (chosen == down)       queueMove(row, row + 1);
    else if (chosen == rem)        queueRemoveAt(row);
    else if (chosen == playNext)   queueInsertNext(t);
    else if (chosen == addQueue)   queueAppend(t);
    else if (addPl && chosen == addPl) addTrackToPlaylist(t);
    else if (like && chosen == like) likeTrack(t.id, !liked);
    else if (chosen == removePl)   removeFromCurrentPlaylist(t, row);
    else if (moveUp && chosen == moveUp)     moveInPlaylist(row, -1);
    else if (moveDown && chosen == moveDown) moveInPlaylist(row, 1);
    else if (dl && chosen == dl)   startDownload(QStringLiteral("track"), t.id, t.name);
    else if (off && chosen == off) downloadForOffline(t);
    else if (played && chosen == played) markEpisodePlayed(t.id, !m_heardEpisodes.contains(t.id));
    else if (chosen == link)       copyLink(t.isEpisode ? QStringLiteral("episode") : QStringLiteral("track"), t.id);
    else if (goArtist && chosen == goArtist) openArtist(t.artistId);
    else if (goAlbum && chosen == goAlbum)
        openAlbum(Album{t.albumId, t.albumName, t.artistLine, t.artworkUrl});
    else if (showLy && chosen == showLy) openLyricsFor(t.id, t.name + QStringLiteral("   ·   ") + t.artistLine);
    else if (radio && chosen == radio) startTrackRadio(t.id);
    else if (details && chosen == details) showTrackDetails(t.id);
    else if (pin && chosen == pin)   togglePin(QStringLiteral("Track"), t.id);
    else if (ban && chosen == ban)   banItem(QStringLiteral("track"), t.id);
    else if (report && chosen == report) reportTrack(t.id);
}

// Only the browse pages — home(0), tracks(1), playlists(2), search(3),
// charts(6), podcasts(7), history(9) — are valid "Back" targets, never another
// detour page, so Back from lyrics/artist always lands somewhere sensible.
void MainWindow::rememberReturnPage() {
    const int cur = m_stack->currentIndex();
    if (cur == 0 || cur == 1 || cur == 2 || cur == 3 || cur == 6 || cur == 7 || cur == 9)
        m_returnPage = cur;
}

QWidget *MainWindow::buildLyricsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *top = new QHBoxLayout;
    auto *back = new QToolButton;
    back->setText(QStringLiteral("‹ ") + tr("Back"));
    back->setAutoRaise(true);
    connect(back, &QToolButton::clicked, this,
            [this] { m_stack->setCurrentIndex(m_returnPage); });
    top->addWidget(back);
    m_lyricsTitle = new QLabel(tr("Lyrics"));
    setType(m_lyricsTitle, Type::Page);
    top->addWidget(m_lyricsTitle, 1);
    v->addLayout(top);

    m_lyricsList = new QListWidget;
    m_lyricsList->setSelectionMode(QAbstractItemView::NoSelection);
    m_lyricsList->setFocusPolicy(Qt::NoFocus);
    m_lyricsList->setWordWrap(true);
    m_lyricsList->setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
    v->addWidget(m_lyricsList, 1);
    return w;
}

QWidget *MainWindow::buildArtistPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *top = new QHBoxLayout;
    auto *back = new QToolButton;
    back->setText(QStringLiteral("‹ ") + tr("Back"));
    back->setAutoRaise(true);
    connect(back, &QToolButton::clicked, this,
            [this] { m_stack->setCurrentIndex(m_returnPage); });
    top->addWidget(back);
    top->addStretch(1);
    v->addLayout(top);

    // Header: avatar + name + fan count.
    auto *head = new QHBoxLayout;
    m_artistAvatar = new QLabel;
    m_artistAvatar->setFixedSize(72, 72);
    m_artistAvatar->setScaledContents(true);
    m_artistAvatar->setPixmap(placeholderPix(72));
    head->addWidget(m_artistAvatar);
    auto *names = new QVBoxLayout;
    m_artistName = new QLabel(tr("Artist"));
    setType(m_artistName, Type::Page);
    m_artistFans = new QLabel;
    names->addWidget(m_artistName);
    names->addWidget(m_artistFans);
    names->addStretch(1);
    head->addLayout(names, 1);
    // "Start radio" for this artist (DZArtistMixJSON → playMix).
    auto *radioBtn = new QPushButton(QString::fromUtf8("\xE2\x96\xB6 ") + tr("Start radio")); // ▶
    radioBtn->setStyleSheet(QString(
        "QPushButton{background:%1;color:white;padding:6px 16px;border-radius:6px;}")
        .arg(kAccent));
    connect(radioBtn, &QPushButton::clicked, this,
            [this] { startArtistRadio(m_currentArtistId); });
    head->addWidget(radioBtn, 0, Qt::AlignTop);
    v->addLayout(head);

    v->addWidget(new QLabel(tr("Top tracks")));
    m_artistTopTable = makeTrackTable();
    connect(m_artistTopTable, &QTableWidget::cellActivated, this,
            [this](int row, int col) { if (col != 4) playFrom(m_artistTopTracks, row); });
    installTrackMenu(m_artistTopTable, &m_artistTopTracks);
    v->addWidget(m_artistTopTable, 2);

    v->addWidget(new QLabel(tr("Albums")));
    m_artistAlbumsGrid = new QListWidget;
    m_artistAlbumsGrid->setViewMode(QListView::IconMode);
    m_artistAlbumsGrid->setIconSize(QSize(110, 110));
    m_artistAlbumsGrid->setGridSize(QSize(140, 165));
    m_artistAlbumsGrid->setResizeMode(QListView::Adjust);
    m_artistAlbumsGrid->setMovement(QListView::Static);
    m_artistAlbumsGrid->setWordWrap(true);
    connect(m_artistAlbumsGrid, &QListWidget::itemActivated, this,
            [this](QListWidgetItem *it) {
                const int idx = it->data(Qt::UserRole).toInt();
                if (idx >= 0 && idx < m_artistAlbums.size())
                    openAlbum(m_artistAlbums[idx]);
            });
    v->addWidget(m_artistAlbumsGrid, 1);

    v->addWidget(new QLabel(tr("Related artists")));
    m_artistRelatedGrid = new QListWidget;
    m_artistRelatedGrid->setViewMode(QListView::IconMode);
    m_artistRelatedGrid->setIconSize(QSize(110, 110));
    m_artistRelatedGrid->setGridSize(QSize(140, 165));
    m_artistRelatedGrid->setResizeMode(QListView::Adjust);
    m_artistRelatedGrid->setMovement(QListView::Static);
    m_artistRelatedGrid->setWordWrap(true);
    connect(m_artistRelatedGrid, &QListWidget::itemActivated, this,
            [this](QListWidgetItem *it) {
                const int idx = it->data(Qt::UserRole).toInt();
                if (idx >= 0 && idx < m_artistRelated.size())
                    openArtist(m_artistRelated[idx].id);
            });
    v->addWidget(m_artistRelatedGrid, 1);

    // The next concerts (Deezer's page on activate) beside the biography; hidden without either.
    m_artistAbout = new QWidget;
    auto *about = new QHBoxLayout(m_artistAbout);
    about->setContentsMargins(0, 0, 0, 0);
    auto *concerts = new QVBoxLayout;
    concerts->addWidget(new QLabel(tr("Concerts")));
    m_artistConcerts = new QListWidget;
    connect(m_artistConcerts, &QListWidget::itemActivated, this, [](QListWidgetItem *it) {
        QDesktopServices::openUrl(QUrl(QStringLiteral("https://www.deezer.com/concert/") + it->data(Qt::UserRole).toString()));
    });
    concerts->addWidget(m_artistConcerts);
    about->addLayout(concerts, 1);
    auto *bio = new QVBoxLayout;
    bio->addWidget(new QLabel(tr("Biography")));
    auto *bioScroll = new QScrollArea;
    bioScroll->setWidgetResizable(true);
    bioScroll->setFrameShape(QFrame::NoFrame);
    m_artistBio = new QLabel;
    m_artistBio->setWordWrap(true);
    m_artistBio->setTextFormat(Qt::RichText); // Deezer's biography carries a few HTML tags
    m_artistBio->setAlignment(Qt::AlignTop | Qt::AlignLeft);
    m_artistBio->setTextInteractionFlags(Qt::TextBrowserInteraction);
    m_artistBio->setOpenExternalLinks(true);
    bioScroll->setWidget(m_artistBio);
    bio->addWidget(bioScroll);
    about->addLayout(bio, 2);
    m_artistAbout->setMaximumHeight(170);
    m_artistAbout->setVisible(false);
    v->addWidget(m_artistAbout, 1);
    return w;
}

// ---- charts page ----------------------------------------------------------

QWidget *MainWindow::buildChartsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    auto *title = new QLabel(tr("Charts"));
    setType(title, Type::Page);
    m_chartsGenre = new QComboBox;
    m_chartsGenre->addItem(tr("All genres"), QStringLiteral("0"));
    connect(m_chartsGenre, &QComboBox::activated, this, [this] { loadCharts(); });
    auto *head = new QHBoxLayout;
    head->addWidget(title);
    head->addStretch();
    head->addWidget(m_chartsGenre);
    v->addLayout(head);

    v->addWidget(new QLabel(tr("Top tracks")));
    m_chartsTrackTable = makeTrackTable();
    connect(m_chartsTrackTable, &QTableWidget::cellActivated, this,
            [this](int row, int col) { if (col != 4) playFrom(m_chartsTracks, row); });
    installTrackMenu(m_chartsTrackTable, &m_chartsTracks);
    v->addWidget(m_chartsTrackTable, 2);

    v->addWidget(new QLabel(tr("Albums, Artists & Playlists")));
    m_chartsResults = new QListWidget;
    m_chartsResults->setViewMode(QListView::IconMode);
    m_chartsResults->setIconSize(QSize(110, 110));
    m_chartsResults->setGridSize(QSize(140, 165));
    m_chartsResults->setResizeMode(QListView::Adjust);
    m_chartsResults->setMovement(QListView::Static);
    m_chartsResults->setWordWrap(true);
    connect(m_chartsResults, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int kind = it->data(Qt::UserRole).toInt();      // 0 album, 1 playlist, 2 artist
        const int idx  = it->data(Qt::UserRole + 1).toInt();
        if (kind == 0 && idx < m_chartsAlbums.size())
            openAlbum(m_chartsAlbums[idx]);
        else if (kind == 1 && idx < m_chartsPlaylists.size())
            openPlaylist(m_chartsPlaylists[idx]);
        else if (kind == 2 && idx < m_chartsArtists.size())
            openArtist(m_chartsArtists[idx].id);
    });
    v->addWidget(m_chartsResults, 1);
    return w;
}

// ---- podcasts pages -------------------------------------------------------

QWidget *MainWindow::buildPodcastsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    auto *title = new QLabel(tr("Podcasts"));
    setType(title, Type::Page);
    v->addWidget(title);

    auto *top = new QHBoxLayout;
    m_podcastSearchEdit = new QLineEdit;
    m_podcastSearchEdit->setPlaceholderText(tr("Search podcasts…"));
    auto *btn = new QPushButton(tr("Search"));
    top->addWidget(m_podcastSearchEdit, 1);
    top->addWidget(btn);
    v->addLayout(top);

    m_podcastGrid = new QListWidget;
    m_podcastGrid->setViewMode(QListView::IconMode);
    m_podcastGrid->setIconSize(QSize(110, 110));
    m_podcastGrid->setGridSize(QSize(150, 180));
    m_podcastGrid->setResizeMode(QListView::Adjust);
    m_podcastGrid->setMovement(QListView::Static);
    m_podcastGrid->setWordWrap(true);
    connect(m_podcastGrid, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_podcasts.size())
            openPodcast(m_podcasts[idx]);
    });
    // Right-click: the podcast's favorite (its heart) and its link.
    m_podcastGrid->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_podcastGrid, &QWidget::customContextMenuRequested, this, [this](const QPoint &pos) {
        QListWidgetItem *it = m_podcastGrid->itemAt(pos);
        if (!it)
            return;
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_podcasts.size())
            itemMenu(QStringLiteral("podcasts"), m_podcasts[idx].id, m_podcasts[idx].name, QString(),
                     m_podcastGrid->viewport()->mapToGlobal(pos));
    });
    v->addWidget(m_podcastGrid, 1);

    connect(btn, &QPushButton::clicked, this, &MainWindow::runPodcastSearch);
    connect(m_podcastSearchEdit, &QLineEdit::returnPressed, this, &MainWindow::runPodcastSearch);
    return w;
}

QWidget *MainWindow::buildPodcastEpisodesPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *top = new QHBoxLayout;
    auto *back = new QToolButton;
    back->setText(QStringLiteral("‹ ") + tr("Back"));
    back->setAutoRaise(true);
    connect(back, &QToolButton::clicked, this,
            [this] { m_stack->setCurrentIndex(7); }); // back to the shows grid
    top->addWidget(back);
    m_podcastTitle = new QLabel(tr("Episodes"));
    setType(m_podcastTitle, Type::Page);
    top->addWidget(m_podcastTitle, 1);
    v->addLayout(top);

    m_episodeList = new QListWidget;
    m_episodeList->setIconSize(QSize(48, 48));
    m_episodeList->setWordWrap(true);
    m_episodeList->setSelectionMode(QAbstractItemView::SingleSelection);
    connect(m_episodeList, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_episodes.size())
            playEpisode(m_episodes[idx]);
    });
    // Right-click an episode: Mark as played or unplayed, its link.
    m_episodeList->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_episodeList, &QWidget::customContextMenuRequested, this, [this](const QPoint &pos) {
        QListWidgetItem *it = m_episodeList->itemAt(pos);
        const int idx = it ? it->data(Qt::UserRole).toInt() : -1;
        if (idx < 0 || idx >= m_episodes.size())
            return;
        const Episode e = m_episodes[idx];
        QMenu menu(this);
        const bool heard = m_heardEpisodes.contains(e.id);
        QAction *mark = menu.addAction(heard ? tr("Mark as unplayed") : tr("Mark as played"));
        QAction *link = menu.addAction(tr("Copy link"));
        QAction *chosen = menu.exec(m_episodeList->viewport()->mapToGlobal(pos));
        if (chosen == mark)
            markEpisodePlayed(e.id, !heard);
        else if (chosen == link)
            copyLink(QStringLiteral("episode"), e.id);
    });
    v->addWidget(m_episodeList, 1);
    return w;
}

// ---- history page (recently played + listening stats) ---------------------

QWidget *MainWindow::buildHistoryPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);

    auto *title = new QLabel(tr("Recently played"));
    setType(title, Type::Page);
    auto *head = new QHBoxLayout;
    head->addWidget(title);
    head->addStretch(1);
    auto *statsBtn = new QPushButton(tr("Stats"));
    connect(statsBtn, &QPushButton::clicked, this, [this] { m_stack->setCurrentIndex(10); loadStats(); });
    head->addWidget(statsBtn);
    v->addLayout(head);

    // The history's filter and sort (the engine's).
    auto *arrange = new QHBoxLayout;
    m_historyFilter = new QLineEdit;
    m_historyFilter->setPlaceholderText(tr("Search in this list"));
    m_historyFilter->setClearButtonEnabled(true);
    m_historySort = new QComboBox;
    m_historySort->addItems({tr("Default order"), tr("Title A–Z"), tr("Artist A–Z"), tr("Album A–Z"), tr("Recently added"), tr("Length")});
    m_historySort->setToolTip(tr("Sort"));
    auto *historyPause = new QTimer(this);
    historyPause->setSingleShot(true);
    historyPause->setInterval(250);
    connect(historyPause, &QTimer::timeout, this, &MainWindow::filterHistoryPage);
    connect(m_historyFilter, &QLineEdit::textChanged, historyPause, qOverload<>(&QTimer::start));
    connect(m_historySort, &QComboBox::currentIndexChanged, this, &MainWindow::filterHistoryPage);
    arrange->addWidget(m_historyFilter, 1);
    arrange->addWidget(m_historySort);
    v->addLayout(arrange);

    // Recently played — a normal track table (plays by id via playFrom), so it
    // gets the shared track context menu ("Start radio", "Show lyrics", …) too.
    m_historyTable = makeTrackTable();
    connect(m_historyTable, &QTableWidget::cellActivated, this,
            [this](int row, int col) {
                if (col == 4 || row < 0 || row >= m_historyTracks.size())
                    return;
                const Track &t = m_historyTracks[row];
                if (t.isEpisode) {
                    // Podcast episode: replay via the standalone episode path.
                    // The engine enriches title/show/artwork + reports the real
                    // duration once the stream is prepared, so 0 duration is fine.
                    Episode e;
                    e.id    = t.id;
                    e.title = t.name;
                    playEpisode(e, t.artistLine); // artistLine = the show name
                } else {
                    playFrom(m_historyTracks, row);
                }
            });
    installTrackMenu(m_historyTable, &m_historyTracks);
    v->addWidget(m_historyTable, 2);

    return w;
}

// Load the machine-local listening history (DZHistoryRecentJSON) off the GUI thread into the
// history table; its filter and sort then go through the engine (filterHistoryPage).
static QVector<Track> historyTracks(const QByteArray &json) {
    QVector<Track> out;
    for (const QJsonValue &v : QJsonDocument::fromJson(json).array()) {
        const QJsonObject o = v.toObject();
        Track t;
        t.id         = o.value("trackId").toString();
        t.name       = o.value("title").toString();
        t.artistLine = o.value("artist").toString();
        t.albumName  = o.value("album").toString();
        // The engine's kind: an episode replays as an episode, a station as a station.
        const QString kind = o.value("kind").toString();
        t.isEpisode  = kind == QLatin1String("episode");
        t.isLive     = kind == QLatin1String("live");
        if (t.isLive)
            t.station = t.name;
        if (!t.id.isEmpty())
            out.push_back(t);
    }
    return out;
}

void MainWindow::loadHistory() {
    if (!m_loggedIn)
        return;
    statusBar()->showMessage(tr("Loading…"));
    QThreadPool::globalInstance()->start([this] {
        const QByteArray recentJson = takeJson(DZHistoryRecentJSON(100));
        QMetaObject::invokeMethod(this, [this, recentJson] {
            m_historyTracks = historyTracks(recentJson);
            m_historyAll = m_historyTracks;
            const QSignalBlocker b1(m_historyFilter), b2(m_historySort);
            m_historyFilter->clear();
            m_historySort->setCurrentIndex(keptSort(QByteArrayLiteral("history")));
            if (m_historySort->currentIndex() > 0)
                filterHistoryPage();
            else
                fillTrackTable(m_historyTable, m_historyTracks, ++m_artGen);
            statusBar()->showMessage(
                tr("Recently played — %n track(s)", "", int(m_historyTracks.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

static const char *const kListSorts[] = {"", "title", "artist", "album", "added", "length"};

// The index of the sort the engine keeps for list (DZListSort, shared by every host), 0 for none.
static int keptSort(const QByteArray &list) {
    const QByteArray kept = takeJson(DZListSort(cstr(list)));
    for (int i = 1; i < 6; ++i)
        if (kept == kListSorts[i])
            return i;
    return 0;
}

// A list just loaded: the rows the filter orders from now on (a filter typed before the reply
// applies to this list, not the last one), shown through the filter or in the kept sort.
void MainWindow::adoptList(const QVector<Track> &tracks) {
    m_listAll = tracks;
    m_listAllTaken = true;
    m_tableTracks = tracks;
    if (!m_listFilter->text().trimmed().isEmpty()) {
        filterTracksPage();
        return;
    }
    fillTrackTable(m_trackTable, tracks, ++m_artGen);
    applyKeptSort(); // the sort the list was left with, on any host
}

// A list just loaded in a kept sort shows in it.
void MainWindow::applyKeptSort() {
    if (m_listSort->currentIndex() > 0)
        filterTracksPage();
}

// rows in the order of the engine's ids (DZFilterListIDs): each id takes the first row with it not
// taken yet; an id no row has (one the page dropped since the engine's fetch) is skipped.
static QVector<Track> inOrder(const QVector<Track> &rows, const QByteArray &idsJson) {
    QHash<QString, QList<int>> at;
    for (int i = 0; i < rows.size(); ++i)
        at[rows[i].id].append(i);
    QHash<QString, int> used;
    QVector<Track> out;
    for (const QJsonValue &v : QJsonDocument::fromJson(idsJson).array()) {
        const QString k = v.toString();
        const auto it = at.constFind(k);
        if (it == at.cend())
            continue;
        int &n = used[k];
        if (n < it->size())
            out.append(rows[(*it)[n++]]);
    }
    return out;
}

// The tracks page's list through its filter and sort: the engine's order (DZFilterListIDs) over
// the rows the page loaded, taken as they were before the first filter.
void MainWindow::filterTracksPage() {
    if (m_listKey.isEmpty())
        return;
    if (!m_listAllTaken) {
        m_listAll = m_tableTracks;
        m_listAllTaken = true;
    }
    const QByteArray key = m_listKey.toUtf8(), text = m_listFilter->text().toUtf8();
    const QByteArray sort(kListSorts[qBound(0, m_listSort->currentIndex(), 5)]);
    DZSetListSort(cstr(key), cstr(sort)); // kept for the next time, on every host
    const QByteArray ids = takeJson(DZFilterListIDs(cstr(key), cstr(text), cstr(sort)));
    m_tableTracks = inOrder(m_listAll, ids);
    fillTrackTable(m_trackTable, m_tableTracks, ++m_artGen);
    showNoMatch(m_listFilter, m_tableTracks.isEmpty());
}

// A filter that kept nothing: what was typed (the field's clear button is the way back).
void MainWindow::showNoMatch(QLineEdit *field, bool none) {
    if (none && !field->text().trimmed().isEmpty())
        statusBar()->showMessage(tr("Nothing matches \"%1\".").arg(field->text().trimmed()));
}

// A list just opened: no filter, the sort it was left with; shown on lists the engine keeps.
void MainWindow::resetListFilter() {
    m_listAllTaken = false; // the list to load is the one the next filter orders
    const QSignalBlocker b1(m_listFilter), b2(m_listSort);
    m_listFilter->clear();
    m_listSort->setCurrentIndex(m_listKey.isEmpty() ? 0 : keptSort(m_listKey.toUtf8()));
    m_listFilter->setVisible(!m_listKey.isEmpty());
    m_listSort->setVisible(!m_listKey.isEmpty());
}

// The history's rows through its filter and sort.
void MainWindow::filterHistoryPage() {
    const QByteArray text = m_historyFilter->text().toUtf8(), list = QByteArrayLiteral("history");
    const QByteArray sort(kListSorts[qBound(0, m_historySort->currentIndex(), 5)]);
    DZSetListSort(cstr(list), cstr(sort));
    m_historyTracks = inOrder(m_historyAll, takeJson(DZFilterListIDs(cstr(list), cstr(text), cstr(sort))));
    fillTrackTable(m_historyTable, m_historyTracks, ++m_artGen);
    showNoMatch(m_historyFilter, m_historyTracks.isEmpty());
}

// The Stats page: the period, the listening time, the top tracks (playable), artists and albums,
// and plays by weekday and by hour as bars of blocks.
QWidget *MainWindow::buildStatsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    auto *head = new QHBoxLayout;
    auto *title = new QLabel(tr("Stats"));
    setType(title, Type::Page);
    head->addWidget(title);
    head->addStretch(1);
    m_statsPeriod = new QComboBox;
    m_statsPeriod->addItems({tr("Last 4 weeks"), tr("Last 6 months"), tr("This year"), tr("All time")});
    connect(m_statsPeriod, &QComboBox::currentIndexChanged, this, &MainWindow::loadStats);
    head->addWidget(m_statsPeriod);
    auto *exportBtn = new QPushButton(engineText("exportHistory"));
    connect(exportBtn, &QPushButton::clicked, this, &MainWindow::exportHistory);
    head->addWidget(exportBtn);
    v->addLayout(head);
    // My Deezer Year, while Deezer has a story (checkRecap).
    m_recapEntry = new QPushButton;
    m_recapEntry->setToolTip(tr("Dive into your highlight reel"));
    m_recapEntry->setEnabled(false);
    connect(m_recapEntry, &QPushButton::clicked, this, &MainWindow::openRecap);
    v->addWidget(m_recapEntry, 0, Qt::AlignLeft);
    m_statsTotal = new QLabel;
    v->addWidget(m_statsTotal);
    // The lists and bars; hidden while there is no history (the total's line says so).
    m_statsBody = new QWidget;
    auto *body = new QVBoxLayout(m_statsBody);
    body->setContentsMargins(0, 0, 0, 0);
    v->addWidget(m_statsBody, 1);
    auto *cols = new QHBoxLayout;
    auto column = [cols](const QString &name, QListWidget *&list) {
        auto *col = new QVBoxLayout;
        col->addWidget(new QLabel(name));
        list = new QListWidget;
        col->addWidget(list);
        cols->addLayout(col, 1);
    };
    column(tr("Top tracks"), m_statsTopTracks);
    column(tr("Top artists"), m_statsTopArtists);
    column(tr("Top albums"), m_statsTopAlbums);
    connect(m_statsTopTracks, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_statsTrackList.size())
            playFrom(m_statsTrackList, idx);
    });
    body->addLayout(cols, 1);
    body->addWidget(new QLabel(tr("By day of the week") + QStringLiteral(" · ") + tr("By hour of the day")));
    m_statsBars = new QListWidget;
    m_statsBars->setSelectionMode(QAbstractItemView::NoSelection);
    body->addWidget(m_statsBars, 1);
    return w;
}

// ---- My Deezer Year ----
// Deezer's yearly story in its web mode, shown by the purpledisc-login helper (QtWebEngine
// stays out of this process): it takes the arl on stdin as Deezer's cookie and hands back the
// links the story opens. Playback pauses while it shows and resumes after.

void MainWindow::checkRecap() {
    QThreadPool::globalInstance()->start([this] {
        const bool available = DZRecapAvailable() != 0, banner = DZRecapBanner() != 0;
        const int year = DZRecapYear();
        QMetaObject::invokeMethod(this, [this, available, banner, year] {
            // Always there; it opens the story while Deezer has one.
            m_recapEntry->setText(available ? tr("My Deezer Year %1").arg(year)
                                            : tr("My Deezer Year %1").arg(year) + QStringLiteral(" · ") + tr("Not available right now."));
            m_recapEntry->setEnabled(available);
            if (!banner || m_recapBanner || !m_centralLayout)
                return;
            m_recapBanner = makeBanner(tr("My Deezer Year"), tr("Curious to know which favorites made it into your recap?"), this,
                                       [this] { openRecap(); },
                                       [this] {
                                           DZDismissRecapBanner();
                                           m_recapBanner->deleteLater();
                                           m_recapBanner = nullptr;
                                       });
            m_centralLayout->insertWidget(m_updateBanner ? 1 : 0, m_recapBanner);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::openRecap() { openWeb(QStringLiteral("recap"), QString(), tr("My Deezer Year")); }

// Deezer's web pages, shown by the purpledisc-login helper inside the engine's frame page
// (DZWebFrameJSON), loaded at its "at" on the page's own host. Playback pauses while a story
// or a quiz shows (the AI playlist makes no sound) and resumes after.
void MainWindow::openWeb(const QString &kind, const QString &id, const QString &title) {
    // My Deezer Year and a month of My Deezer Month are drawn here (RecapDeck).
    if (kind == QLatin1String("recap") || kind == QLatin1String("month")) {
        const QStringList ym = id.split(QLatin1Char('-'));
        RecapDeck::Host host;
        host.picture = [this](const QString &url, QSize size, std::function<void(const QImage &)> apply) { fetchImage(url, -1, size, std::move(apply)); };
        host.open = [this](const QString &link) { openLinked(link); };
        // One deck at a time: the same page is raised; another one takes its place (two would
        // play their music together and leave playback paused after both close).
        const QString page = kind + QLatin1Char(':') + id;
        if (m_deck && m_deckPage == page) {
            m_deck->raise();
            m_deck->activateWindow();
            return;
        }
        if (m_deck)
            m_deck->close(); // deletes itself (WA_DeleteOnClose): its Closed goes before the next Opened
        auto *deck = new RecapDeck(kind == QLatin1String("month"), ym.value(0).toInt(), ym.value(1).toInt(), std::move(host), this);
        m_deck = deck;
        m_deckPage = page;
        deck->show();
        return;
    }
    if (m_webOpen)
        return; // one window, one DZRecapOpened
    m_webOpen = true;
    const QString lang = QLocale().bcp47Name();
    const bool dark = palette().color(QPalette::Window).lightness() < 128;
    const bool recap = kind == QLatin1String("recap"), pauses = kind != QLatin1String("aiplaylist");
    QThreadPool::globalInstance()->start([this, kind, id, lang, dark, recap, pauses, title] {
        const QByteArray kb = kind.toUtf8(), ib = id.toUtf8(), lb = lang.toUtf8();
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZWebFrameJSON(cstr(kb), cstr(ib), cstr(lb), dark ? 1 : 0))).object();
        const QByteArray frame = o.value("page").toString().toUtf8();
        const QString url = o.value("at").toString();
        QMetaObject::invokeMethod(this, [this, url, frame, recap, pauses, title] {
            if (frame.isEmpty() || url.isEmpty()) {
                m_webOpen = false;
                statusBar()->showMessage(recap ? tr("No My Deezer Year right now.") : tr("Not available right now."), 4000);
                return;
            }
            auto *proc = new QProcess(this);
            proc->setProgram(LoginDialog::helperPath());
            proc->setArguments({QStringLiteral("--story"), url, title});
            connect(proc, &QProcess::readyReadStandardOutput, this, [this, proc] {
                while (proc->canReadLine()) {
                    const QString line = QString::fromUtf8(proc->readLine()).trimmed();
                    if (!line.startsWith(QStringLiteral("open ")))
                        continue;
                    // What the frame page asks: close, like or open a link; else a link the story opens.
                    const QByteArray b = line.mid(5).toUtf8();
                    const QString act = QString::fromUtf8(takeJson(DZRecapAction(cstr(b))));
                    if (act == QStringLiteral("close"))
                        proc->terminate();
                    else if (act.startsWith(QStringLiteral("like ")))
                        QThreadPool::globalInstance()->start([link = act.mid(5).toUtf8()] { DZFavoriteLink(cstr(link)); });
                    else
                        openLinked(act.startsWith(QStringLiteral("open ")) ? act.mid(5) : line.mid(5));
                }
            });
            connect(proc, &QProcess::finished, this, [this, proc, pauses] {
                m_webOpen = false;
                if (pauses)
                    recapSignal(false); // off the GUI thread, after its Opened
                proc->deleteLater();
            });
            connect(proc, &QProcess::errorOccurred, this, [this, proc, recap, pauses](QProcess::ProcessError err) {
                if (err != QProcess::FailedToStart)
                    return; // finished() follows
                m_webOpen = false;
                if (pauses)
                    recapSignal(false);
                proc->deleteLater();
                statusBar()->showMessage(recap ? tr("Couldn't open My Deezer Year.") : tr("Not available right now."), 4000);
            });
            if (pauses)
                recapSignal(true);
            proc->start();
            proc->write(loadARL().toUtf8() + '\n' + frame);
            proc->closeWriteChannel();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::openLinked(const QString &link) {
    const QByteArray b = link.toUtf8();
    const QString item = QString::fromUtf8(takeJson(DZParseLink(cstr(b))));
    const int colon = item.indexOf(QLatin1Char(':'));
    const QString kind = item.left(colon), id = item.mid(colon + 1);
    if (kind == QStringLiteral("channel")) {
        RecapDeck::Host host;
        host.picture = [this](const QString &url, QSize size, std::function<void(const QImage &)> apply) { fetchImage(url, -1, size, std::move(apply)); };
        host.open = [this](const QString &l) { openLinked(l); };
        showChannel(id, std::move(host), this);
    } else if (kind == QStringLiteral("story") && (id == QStringLiteral("mdy") || id == QStringLiteral("mdy-recap")))
        openRecap();
    else if (kind == QStringLiteral("album"))
        openAlbum(Album{id, QString(), QString(), QString()});
    else if (kind == QStringLiteral("playlist"))
        openPlaylist(Playlist{id, QString(), QString(), QString(), 0});
    else if (kind == QStringLiteral("artist"))
        openArtist(id);
    else if (link.startsWith(QStringLiteral("https://")))
        QDesktopServices::openUrl(QUrl(link));
}

// ---- what Deezer offers beside the catalog ----
// My Deezer Month, the notification center, an album's other versions, Flow's tuner, track
// reports and Music Together. Every DZ* call runs on a worker.

// After sign-in: the newest month's banner while it is unlocked and not opened, the bell's count.
void MainWindow::checkNews() {
    QThreadPool::globalInstance()->start([this] {
        const QJsonArray months = QJsonDocument::fromJson(takeJson(DZMonthRecapsJSON(1))).array();
        const int unseen = QJsonDocument::fromJson(takeJson(DZNotificationsJSON())).object().value("unseen").toInt();
        QMetaObject::invokeMethod(this, [this, months, unseen] {
            setInboxCount(unseen);
            const QJsonObject m = months.at(0).toObject();
            if (!m.value("available").toBool() || m.value("seen").toBool() || m_monthBanner || !m_centralLayout)
                return;
            const QString id = QStringLiteral("%1-%2").arg(m.value("year").toInt()).arg(m.value("month").toInt());
            auto close = [this] {
                m_monthBanner->deleteLater();
                m_monthBanner = nullptr;
            };
            m_monthBanner = makeBanner(tr("%1 recap unlocked!").arg(monthName(m.value("month").toInt())), tr("Dive into your full recap"), this,
                                       [this, id, close] {
                                           close();
                                           openWeb(QStringLiteral("month"), id, tr("My Deezer Month"));
                                       },
                                       close);
            m_centralLayout->insertWidget(0, m_monthBanner);
        }, Qt::QueuedConnection);
    });
}

// The bell, with the notifications since the last look in an accent badge.
void MainWindow::setInboxCount(int unseen) {
    QPixmap pm = symbol(QStringLiteral("notifications")).pixmap(QSize(22, 22), devicePixelRatioF());
    if (unseen > 0) {
        QPainter p(&pm);
        p.setRenderHint(QPainter::Antialiasing);
        const QRectF dot(10, 0, 12, 12);
        p.setPen(Qt::NoPen);
        p.setBrush(QColor(kAccent));
        p.drawEllipse(dot);
        QFont f = p.font();
        f.setPixelSize(9);
        f.setBold(true);
        p.setFont(f);
        p.setPen(Qt::white);
        p.drawText(dot, Qt::AlignCenter, unseen > 9 ? QStringLiteral("9+") : QString::number(unseen));
    }
    m_inboxBtn->setIcon(QIcon(pm));
    m_inboxBtn->setToolTip(unseen > 0 ? tr("New notifications: %1").arg(unseen) : tr("Notifications"));
}

// The notification center, newest first, as Deezer words it: an album, playlist or artist opens
// on a click. What came since the last look keeps its dot while the menu shows; the look is recorded.
void MainWindow::openInbox() {
    if (!m_loggedIn)
        return;
    QThreadPool::globalInstance()->start([this] {
        const QJsonObject n = QJsonDocument::fromJson(takeJson(DZNotificationsJSON())).object();
        QMetaObject::invokeMethod(this, [this, n] {
            QMenu menu(this);
            const QJsonArray items = n.value("items").toArray();
            const int gen = m_artGen; // the pages' covers keep coming
            for (const QJsonValue &v : items) {
                const QJsonObject it = v.toObject();
                QStringList line;
                for (const char *k : {"subtitle", "footer"})
                    if (const QString s = it.value(QLatin1String(k)).toString(); !s.isEmpty())
                        line << s;
                const QString dot = it.value("read").toBool() ? QString() : QString::fromUtf8("\xE2\x97\x8F "); // ●
                QAction *a = menu.addAction(dot + it.value("title").toString() + (line.isEmpty() ? QString() : QStringLiteral("\n") + line.join(QStringLiteral(" · "))));
                const QString kind = it.value("kind").toString(), id = it.value("itemId").toString(), title = it.value("title").toString();
                a->setEnabled(!id.isEmpty() && (kind == QLatin1String("album") || kind == QLatin1String("playlist") || kind == QLatin1String("artist")));
                connect(a, &QAction::triggered, this, [this, kind, id, title] {
                    if (kind == QLatin1String("album"))
                        openAlbum(Album{id, title, QString(), QString()});
                    else if (kind == QLatin1String("playlist"))
                        openPlaylist(Playlist{id, title, QString(), QString(), 0});
                    else
                        openArtist(id);
                });
                const QString pic = it.value("picture").toString();
                if (!pic.isEmpty())
                    fetchImage(pic, gen, QSize(32, 32), [a = QPointer<QAction>(a)](const QImage &img) {
                        if (a)
                            a->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            if (items.isEmpty())
                menu.addAction(n.contains("error") ? tr("Not available right now.") : tr("You currently have no notifications."))->setEnabled(false);
            else
                QThreadPool::globalInstance()->start([] { DZNotificationsSeen(cstr(QByteArray())); }); // the newest of this read
            setInboxCount(0);
            menu.exec(m_inboxBtn->mapToGlobal(QPoint(0, m_inboxBtn->height())));
        }, Qt::QueuedConnection);
    });
}

// My Deezer recaps: the year's story while Deezer has one, Deezer's channel for the year, and the
// months Deezer unlocked, each opening its story. Every recap page is reachable from here.
QWidget *MainWindow::buildMonthsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    auto *title = new QLabel(engineText("recapsTitle"));
    setType(title, Type::Page);
    v->addWidget(title);
    m_monthsList = new QListWidget;
    m_monthsList->setIconSize(QSize(40, 40));
    m_monthsList->setSpacing(2);
    connect(m_monthsList, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const QString hub = it->data(Qt::UserRole + 1).toString();
        if (hub == QStringLiteral("recap")) {
            openRecap();
            return;
        }
        if (!hub.isEmpty()) {
            RecapDeck::Host host;
            host.picture = [this](const QString &url, QSize size, std::function<void(const QImage &)> apply) { fetchImage(url, -1, size, std::move(apply)); };
            host.open = [this](const QString &l) { openLinked(l); };
            showChannel(hub, std::move(host), this);
            return;
        }
        const QString id = it->data(Qt::UserRole).toString();
        if (id.isEmpty())
            return;
        if (m_monthBanner) {
            m_monthBanner->deleteLater();
            m_monthBanner = nullptr;
        }
        openWeb(QStringLiteral("month"), id, tr("My Deezer Month"));
    });
    v->addWidget(m_monthsList, 1);
    return w;
}

void MainWindow::loadMonths() {
    if (!m_loggedIn)
        return;
    ++m_artGen; // a picture in flight finds its row gone: dropped, not set on a deleted row
    m_monthsList->clear();
    m_monthsList->addItem(tr("Loading…"));
    QThreadPool::globalInstance()->start([this] {
        const QJsonArray months = QJsonDocument::fromJson(takeJson(DZMonthRecapsJSON(12))).array();
        const bool year = DZRecapAvailable() != 0;
        QMetaObject::invokeMethod(this, [this, months, year] {
            const int gen = ++m_artGen;
            m_monthsList->clear();
            for (int h = year ? 0 : 1; h < 2; ++h) {
                const QString t = engineText(h ? "recapChannel" : "recapYear"), s = engineText(h ? "recapChannelLine" : "recapYearLine");
                auto *it = new QListWidgetItem(symbol(h ? QStringLiteral("queue_music") : QStringLiteral("wand_stars")), t + QLatin1Char('\n') + s);
                QFont f = it->font();
                f.setBold(true);
                it->setFont(f);
                it->setData(Qt::UserRole + 1, h ? QStringLiteral("channels/mydeezeryear") : QStringLiteral("recap"));
                it->setData(Qt::AccessibleTextRole, t + QStringLiteral(", ") + s);
                m_monthsList->addItem(it);
            }
            if (months.isEmpty())
                m_monthsList->addItem(tr("Not available right now."));
            for (const QJsonValue &v : months) {
                const QJsonObject m = v.toObject();
                const int month = m.value("month").toInt(), year = m.value("year").toInt();
                const bool on = m.value("available").toBool();
                const QString name = monthName(month);
                const QString line = on ? m.value("message").toString() : tr("You didn't stream enough in %1").arg(name);
                const QString mark = on && !m.value("seen").toBool() ? QString::fromUtf8("  \xE2\x97\x8F") : QString(); // ●
                auto *it = new QListWidgetItem(QIcon(placeholderPix(40)), QStringLiteral("%1 %2%3\n%4").arg(name).arg(year).arg(mark, line));
                if (on)
                    it->setData(Qt::UserRole, QStringLiteral("%1-%2").arg(year).arg(month));
                else
                    it->setFlags(it->flags() & ~Qt::ItemIsEnabled);
                m_monthsList->addItem(it);
                if (const QString pic = m.value("picture").toString(); !pic.isEmpty())
                    fetchImage(pic, gen, QSize(40, 40), [it](const QImage &img) { it->setIcon(QIcon(QPixmap::fromImage(img))); });
            }
        }, Qt::QueuedConnection);
    });
}

// Music Together, Deezer's Shaker: the account's groups as glass cards, each with its mix once a
// friend joined, its group playlist, an invite link and a way out; a new group, or one joined by link.
QWidget *MainWindow::buildTogetherPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    auto *head = new QHBoxLayout;
    auto *title = new QLabel(tr("Music Together"));
    setType(title, Type::Page);
    head->addWidget(title, 1);
    auto *create = new QPushButton(tr("Create a group"));
    connect(create, &QPushButton::clicked, this, [this] { loadGroups(QStringLiteral("create")); });
    head->addWidget(create);
    v->addLayout(head);
    auto *join = new QHBoxLayout;
    m_joinEdit = new QLineEdit;
    m_joinEdit->setPlaceholderText(tr("A group's link"));
    m_joinEdit->setClearButtonEnabled(true);
    auto *joinBtn = new QPushButton(tr("Join group"));
    joinBtn->setEnabled(false);
    connect(m_joinEdit, &QLineEdit::textChanged, joinBtn, [joinBtn](const QString &s) { joinBtn->setEnabled(!s.trimmed().isEmpty()); });
    auto joinNow = [this] {
        const QString link = m_joinEdit->text().trimmed();
        if (link.isEmpty())
            return;
        m_joinEdit->clear();
        loadGroups(QStringLiteral("join"), link);
    };
    connect(joinBtn, &QPushButton::clicked, this, joinNow);
    connect(m_joinEdit, &QLineEdit::returnPressed, this, joinNow);
    join->addWidget(m_joinEdit, 1);
    join->addWidget(joinBtn);
    v->addLayout(join);
    auto *scroll = new QScrollArea;
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);
    m_groupsBox = new QWidget;
    auto *cards = new QVBoxLayout(m_groupsBox);
    cards->setSpacing(12);
    cards->addStretch(1);
    scroll->setWidget(m_groupsBox);
    v->addWidget(scroll, 1);
    return w;
}

void MainWindow::loadGroups(const QString &action, const QString &group) {
    if (!m_loggedIn)
        return;
    statusBar()->showMessage(tr("Loading…"));
    QThreadPool::globalInstance()->start([this, action, group] {
        bool ok = true;
        const QByteArray ab = action.toUtf8(), gb = group.toUtf8();
        if (action == QLatin1String("create"))
            ok = !QJsonDocument::fromJson(takeJson(DZCreateGroupJSON(cstr(QByteArray())))).object().contains("error");
        else if (!action.isEmpty())
            ok = DZGroupChange(cstr(ab), cstr(gb)) == 1;
        const QJsonArray groups = QJsonDocument::fromJson(takeJson(DZGroupsJSON())).array();
        QMetaObject::invokeMethod(this, [this, ok, groups] {
            statusBar()->showMessage(ok ? QString() : tr("Couldn't load results"), 3000);
            auto *cards = static_cast<QVBoxLayout *>(m_groupsBox->layout());
            while (cards->count() > 1) { // the stretch stays last
                QLayoutItem *item = cards->takeAt(0);
                delete item->widget();
                delete item;
            }
            if (groups.isEmpty()) {
                auto *none = new QLabel(tr("Create your first group"));
                none->setEnabled(false);
                none->setAlignment(Qt::AlignCenter);
                cards->insertWidget(0, none);
            }
            for (int i = 0; i < groups.size(); ++i) {
                const QJsonObject g = groups[i].toObject();
                const QString id = g.value("id").toString(), name = g.value("name").toString(),
                              playlist = g.value("playlist").toString(), link = g.value("link").toString();
                const bool ready = g.value("ready").toBool();
                auto *card = new Glass;
                auto *cv = new QVBoxLayout(card);
                cv->setContentsMargins(16, 12, 16, 10);
                auto *t = new QLabel(QStringLiteral("<b>%1</b>").arg(name.toHtmlEscaped()));
                cv->addWidget(t);
                QStringList members;
                for (const QJsonValue &m : g.value("members").toArray())
                    members << m.toString();
                auto *ml = new QLabel(members.join(QStringLiteral(", ")));
                ml->setEnabled(false); // the theme's secondary text
                ml->setWordWrap(true);
                cv->addWidget(ml);
                if (!ready) {
                    auto *wait = new QLabel(tr("The group mix comes once a friend joins."));
                    wait->setWordWrap(true);
                    cv->addWidget(wait);
                }
                auto *row = new QHBoxLayout;
                auto add = [row](const QString &label) {
                    auto *b = new QPushButton(label);
                    b->setFlat(true);
                    row->addWidget(b);
                    return b;
                };
                if (ready)
                    connect(add(tr("Group mix")), &QPushButton::clicked, this, [this, id] {
                        const QByteArray ib = id.toUtf8();
                        QThreadPool::globalInstance()->start([this, ib] {
                            const QVector<Track> tracks = parseTracks(takeJson(DZGroupMixJSON(cstr(ib))));
                            QMetaObject::invokeMethod(this, [this, tracks] {
                                if (tracks.isEmpty()) {
                                    statusBar()->showMessage(tr("Not available right now."), 3000);
                                    return; // the page shown keeps its title
                                }
                                playMix(tracks);
                                m_tracksHeader->setText(tr("Group mix"));
                            }, Qt::QueuedConnection);
                        });
                    });
                if (!playlist.isEmpty())
                    connect(add(tr("Group playlist")), &QPushButton::clicked, this,
                            [this, playlist, name] { openPlaylist(Playlist{playlist, name, QString(), QString(), 0}); });
                connect(add(tr("Invite friends")), &QPushButton::clicked, this, [this, link] {
                    QGuiApplication::clipboard()->setText(link);
                    statusBar()->showMessage(tr("Link copied"), 3000);
                });
                if (ready)
                    connect(add(tr("New mix")), &QPushButton::clicked, this, [this, id] { loadGroups(QStringLiteral("refresh"), id); });
                connect(add(tr("Leave the group")), &QPushButton::clicked, this, [this, id, name] {
                    if (QMessageBox::question(this, name, tr("Leave the group?")) == QMessageBox::Yes)
                        loadGroups(QStringLiteral("leave"), id);
                });
                row->addStretch(1);
                cv->addLayout(row);
                cards->insertWidget(i, card);
            }
        }, Qt::QueuedConnection);
    });
}

// A list of albums under a title (an album's other versions); an album opens on activate.
QWidget *MainWindow::buildAlbumsPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    m_albumsTitle = new QLabel;
    setType(m_albumsTitle, Type::Page);
    v->addWidget(m_albumsTitle);
    m_albumsGrid = new QListWidget;
    m_albumsGrid->setViewMode(QListView::IconMode);
    m_albumsGrid->setIconSize(QSize(120, 120));
    m_albumsGrid->setGridSize(QSize(150, 175));
    m_albumsGrid->setResizeMode(QListView::Adjust);
    m_albumsGrid->setMovement(QListView::Static);
    m_albumsGrid->setWordWrap(true);
    connect(m_albumsGrid, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int idx = it->data(Qt::UserRole).toInt();
        if (idx >= 0 && idx < m_albumsShown.size())
            openAlbum(m_albumsShown[idx]);
    });
    m_albumsGrid->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_albumsGrid, &QWidget::customContextMenuRequested, this, [this](const QPoint &pos) {
        QListWidgetItem *it = m_albumsGrid->itemAt(pos);
        const int idx = it ? it->data(Qt::UserRole).toInt() : -1;
        if (idx >= 0 && idx < m_albumsShown.size())
            itemMenu(QStringLiteral("album"), m_albumsShown[idx].id, m_albumsShown[idx].name, QString(),
                     m_albumsGrid->viewport()->mapToGlobal(pos));
    });
    v->addWidget(m_albumsGrid, 1);
    return w;
}

void MainWindow::showVersions(const QString &albumId) {
    statusBar()->showMessage(tr("Loading…"));
    const QByteArray ib = albumId.toUtf8();
    QThreadPool::globalInstance()->start([this, ib] {
        QVector<Album> albums;
        for (const QJsonValue &v : QJsonDocument::fromJson(takeJson(DZAlbumVersionsJSON(cstr(ib)))).object().value("albums").toArray())
            albums.push_back(parseAlbum(v.toObject()));
        QMetaObject::invokeMethod(this, [this, albums] {
            if (albums.isEmpty()) {
                statusBar()->showMessage(tr("Not available right now."), 3000);
                return;
            }
            statusBar()->clearMessage();
            const int gen = ++m_artGen;
            m_albumsShown = albums;
            m_albumsTitle->setText(tr("Other versions"));
            m_albumsGrid->clear();
            for (int i = 0; i < albums.size(); ++i) {
                auto *it = new QListWidgetItem(QIcon(placeholderPix(120)), albums[i].name + "\n" + albums[i].artistLine);
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, i);
                m_albumsGrid->addItem(it);
                if (!albums[i].artworkUrl.isEmpty())
                    fetchImage(albums[i].artworkUrl, gen, QSize(120, 120), [it](const QImage &img) { it->setIcon(QIcon(QPixmap::fromImage(img))); });
            }
            m_stack->setCurrentIndex(13);
        }, Qt::QueuedConnection);
    });
}

// Flow's tuner: one Flow's genres on or off, saved to the account; Reset gives the Flow Deezer's
// own genres back.
void MainWindow::openFlowTuner() {
    if (m_flowMoods.isEmpty())
        return;
    auto *d = new QDialog(this);
    d->setAttribute(Qt::WA_DeleteOnClose);
    d->setWindowTitle(tr("Tune this Flow"));
    d->resize(460, 420);
    QVBoxLayout *v = glassDialog(d);
    auto *pick = new QComboBox;
    for (const QStringList &m : std::as_const(m_flowMoods))
        pick->addItem(m.value(1), m.value(0));
    v->addWidget(pick);
    auto *text = new QLabel;
    text->setWordWrap(true);
    text->setEnabled(false); // the theme's secondary text
    v->addWidget(text);
    auto *genres = new QListWidget;
    v->addWidget(genres, 1);
    auto *buttons = new QDialogButtonBox(QDialogButtonBox::Save | QDialogButtonBox::Reset | QDialogButtonBox::Cancel);
    buttons->button(QDialogButtonBox::Reset)->setText(tr("Reset"));
    buttons->button(QDialogButtonBox::Save)->setText(tr("Save"));
    v->addWidget(buttons);
    QPointer<QDialog> alive(d);
    auto load = [this, alive, pick, text, genres] {
        const QString flow = pick->currentData().toString();
        text->setText(tr("Select genres for Flow %1").arg(pick->currentText()));
        genres->clear();
        genres->addItem(tr("Loading…"));
        const QByteArray fb = flow.toUtf8();
        QThreadPool::globalInstance()->start([this, alive, pick, genres, fb, flow] {
            const QJsonArray cs = QJsonDocument::fromJson(takeJson(DZFlowTuningJSON(cstr(fb)))).array();
            QMetaObject::invokeMethod(this, [alive, pick, genres, cs, flow] {
                if (!alive || pick->currentData().toString() != flow)
                    return; // closed, or another Flow picked since
                genres->clear();
                if (cs.isEmpty())
                    genres->addItem(tr("Not available right now."));
                for (const QJsonValue &v : cs) {
                    const QJsonObject c = v.toObject();
                    QStringList artists;
                    for (const QJsonValue &a : c.value("artists").toArray())
                        artists << a.toString();
                    auto *it = new QListWidgetItem(c.value("title").toString() + (artists.isEmpty() ? QString() : QStringLiteral("  ·  ") + artists.join(QStringLiteral(", "))));
                    it->setFlags(it->flags() | Qt::ItemIsUserCheckable);
                    it->setCheckState(c.value("on").toBool() ? Qt::Checked : Qt::Unchecked);
                    it->setData(Qt::UserRole, c.value("id").toString());
                    it->setData(Qt::UserRole + 1, c.value("on").toBool());
                    genres->addItem(it);
                }
            }, Qt::QueuedConnection);
        });
    };
    // Saved (only what changed) or reset on a worker: saved closes the tuner, reset shows the
    // Flow's own genres again.
    auto set = [this, alive, pick, genres, load](bool reset) {
        QJsonObject changed;
        for (int i = 0; i < genres->count(); ++i) {
            QListWidgetItem *it = genres->item(i);
            const bool on = it->checkState() == Qt::Checked;
            if (!it->data(Qt::UserRole).toString().isEmpty() && on != it->data(Qt::UserRole + 1).toBool())
                changed[it->data(Qt::UserRole).toString()] = on;
        }
        if (!reset && changed.isEmpty()) {
            alive->close();
            return;
        }
        const QByteArray fb = pick->currentData().toString().toUtf8(), sb = QJsonDocument(changed).toJson(QJsonDocument::Compact);
        QThreadPool::globalInstance()->start([this, alive, fb, sb, reset, load] {
            const bool ok = DZSetFlowTuning(cstr(fb), cstr(sb), reset ? 1 : 0) == 1;
            QMetaObject::invokeMethod(this, [this, alive, ok, reset, load] {
                if (!ok)
                    statusBar()->showMessage(tr("Not available right now."), 3000);
                else if (alive && reset)
                    load();
                else if (alive)
                    alive->close();
            }, Qt::QueuedConnection);
        });
    };
    connect(pick, &QComboBox::currentIndexChanged, d, load);
    connect(buttons, &QDialogButtonBox::rejected, d, &QDialog::reject);
    connect(buttons->button(QDialogButtonBox::Save), &QPushButton::clicked, d, [set] { set(false); });
    connect(buttons->button(QDialogButtonBox::Reset), &QPushButton::clicked, d, [set] { set(true); });
    load();
    d->show();
}

// Report a problem with a track to Deezer's catalog team; thanks when it went.
void MainWindow::reportTrack(const QString &trackId) {
    static const char *const problems[][2] = {
        {"WRONG_ARTIST", QT_TR_NOOP("This track wasn't recorded by the artist shown.")},
        {"AUDIO", QT_TR_NOOP("There's an audio problem.")},
        {"EXPLICIT_CONTENT", QT_TR_NOOP("Undesirable content.")},
        {"MISSING_LYRICS", QT_TR_NOOP("The lyrics are missing.")},
        {"OTHER", QT_TR_NOOP("Other")},
    };
    QDialog d(this);
    d.setWindowTitle(tr("Report a problem"));
    QVBoxLayout *v = glassDialog(&d);
    auto *group = new QButtonGroup(&d);
    for (int i = 0; i < 5; ++i) {
        auto *r = new QRadioButton(tr(problems[i][1]));
        group->addButton(r, i);
        v->addWidget(r);
    }
    auto *buttons = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel);
    buttons->button(QDialogButtonBox::Ok)->setText(tr("Report a problem"));
    buttons->button(QDialogButtonBox::Ok)->setEnabled(false);
    connect(group, &QButtonGroup::idClicked, buttons, [buttons] { buttons->button(QDialogButtonBox::Ok)->setEnabled(true); });
    connect(buttons, &QDialogButtonBox::accepted, &d, &QDialog::accept);
    connect(buttons, &QDialogButtonBox::rejected, &d, &QDialog::reject);
    v->addWidget(buttons);
    if (d.exec() != QDialog::Accepted || group->checkedId() < 0)
        return;
    const QByteArray ib = trackId.toUtf8(), pb(problems[group->checkedId()][0]);
    QThreadPool::globalInstance()->start([this, ib, pb] {
        const bool ok = DZReportTrack(cstr(ib), cstr(pb)) == 1;
        QMetaObject::invokeMethod(this, [this, ok] {
            if (ok)
                statusBar()->showMessage(tr("Thanks for your feedback!"), 3000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::loadStats() {
    static const char *const periods[] = {"4w", "6m", "year", "all"};
    const QByteArray period(periods[qBound(0, m_statsPeriod->currentIndex(), 3)]);
    const int stats = ++m_statsGen;
    QThreadPool::globalInstance()->start([this, period, stats] {
        const QByteArray json = takeJson(DZStatsJSON(cstr(period)));
        QMetaObject::invokeMethod(this, [this, json, stats] {
            if (stats != m_statsGen)
                return; // another period was picked meanwhile
            const QJsonObject s = QJsonDocument::fromJson(json).object();
            const qint64 sec = static_cast<qint64>(s.value("seconds").toDouble());
            m_statsBody->setVisible(sec > 0);
            m_statsTotal->setText(sec > 0 ? tr("Listening time: %1 h %2 min").arg(sec / 3600).arg((sec % 3600) / 60)
                                          : tr("Play something and your stats show up here."));
            m_statsTrackList.clear();
            m_statsTopTracks->clear();
            for (const QJsonValue &v : s.value("tracks").toArray()) {
                const QJsonObject o = v.toObject();
                Track t;
                t.id = o.value("trackId").toString();
                t.name = o.value("title").toString();
                t.artistLine = o.value("artist").toString();
                t.albumName = o.value("album").toString();
                auto *it = new QListWidgetItem(t.name + QStringLiteral(" — ") + t.artistLine + QStringLiteral("   ") +
                                               tr("(%n play(s))", "", o.value("plays").toInt()));
                it->setData(Qt::UserRole, int(m_statsTrackList.size()));
                m_statsTopTracks->addItem(it);
                m_statsTrackList.push_back(t);
            }
            m_statsTopArtists->clear();
            for (const QJsonValue &v : s.value("artists").toArray())
                m_statsTopArtists->addItem(v.toObject().value("artist").toString() + QStringLiteral("   ") +
                                           tr("(%n play(s))", "", v.toObject().value("plays").toInt()));
            m_statsTopAlbums->clear();
            for (const QJsonValue &v : s.value("albums").toArray())
                m_statsTopAlbums->addItem(v.toObject().value("album").toString() + QStringLiteral(" — ") +
                                          v.toObject().value("artist").toString());
            m_statsBars->clear();
            auto bars = [this](const QJsonArray &counts, const std::function<QString(int)> &label) {
                int most = 1;
                for (const QJsonValue &c : counts)
                    most = qMax(most, c.toInt());
                for (int i = 0; i < counts.size(); ++i) {
                    const int n = counts[i].toInt();
                    m_statsBars->addItem(label(i) + QStringLiteral("  ") + QString(n * 20 / most, QChar(0x2588)) +
                                         QStringLiteral("  ") + tr("(%n play(s))", "", n));
                }
            };
            bars(s.value("weekdays").toArray(), [](int i) { return QLocale().dayName(i + 1, QLocale::ShortFormat); });
            bars(s.value("hours").toArray(), [](int i) { return QStringLiteral("%1").arg(i, 2, 10, QLatin1Char('0')); });
        }, Qt::QueuedConnection);
    });
}

// The private session: the engine's flag. The Playback menu's item and the mark beside the title
// follow it, read on every tick and after a switch, so a shortcut, the web remote and sign-out show.
void MainWindow::setPrivate(bool on) {
    DZSetPrivate(on ? 1 : 0);
    syncPrivate();
}

void MainWindow::syncPrivate() {
    const bool on = DZPrivate() != 0;
    const QSignalBlocker b(m_privateAct);
    m_privateAct->setChecked(on);
    m_privateMark->setVisible(on);
}
// ---- podcasts flow --------------------------------------------------------

void MainWindow::runPodcastSearch() {
    if (!m_loggedIn)
        return;
    const QString q = m_podcastSearchEdit->text().trimmed();
    if (q.isEmpty())
        return;
    statusBar()->showMessage(tr("Searching…"));
    const QByteArray qb = q.toUtf8();
    const int search = ++m_podcastGen;
    QThreadPool::globalInstance()->start([this, qb, search] {
        const QByteArray j = takeJson(DZSearchPodcastsJSON(cstr(qb)));
        QMetaObject::invokeMethod(this, [this, j, search] {
            if (search != m_podcastGen)
                return; // a later search (or the favorites) is the one shown
            showPodcasts(QJsonDocument::fromJson(j).object());
        }, Qt::QueuedConnection);
    });
}

// The podcasts' grid from a {"podcasts":[...]} reply: a search's or the favorite ones.
void MainWindow::showPodcasts(const QJsonObject &obj) {
    {
        {
            const int gen = ++m_artGen;
            m_podcasts.clear();
            for (const QJsonValue &v : obj.value("podcasts").toArray())
                m_podcasts.push_back(parsePodcast(v.toObject()));
            m_podcastGrid->clear();
            for (int i = 0; i < m_podcasts.size(); ++i) {
                const Podcast &p = m_podcasts[i];
                // A favorite podcast carries the heart, as liked tracks do; right-click toggles it.
                const QString heart = m_favKeys.contains(QStringLiteral("podcast:") + p.id) ? QStringLiteral("♥ ") : QString();
                auto *it = new QListWidgetItem(
                    QIcon(placeholderPix(110)),
                    heart + p.name + "\n" + tr("%n episode(s)", "", p.episodeCount));
                it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
                it->setData(Qt::UserRole, i);
                m_podcastGrid->addItem(it);
                if (!p.artworkUrl.isEmpty())
                    fetchImage(p.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            statusBar()->showMessage(
                tr("%n podcast(s)", "", int(m_podcasts.size())), 3000);
        }
    }
}

void MainWindow::openPodcast(const Podcast &p) {
    m_currentPodcastName = p.name;
    m_podcastTitle->setText(p.name);
    m_stack->setCurrentIndex(8); // podcast episodes page
    m_episodes.clear();
    ++m_artGen; // clear() deletes the old items; drop their in-flight art now
    m_episodeList->clear();
    m_episodeList->addItem(new QListWidgetItem(tr("Loading…")));
    statusBar()->showMessage(tr("Loading…"));
    const QByteArray idb = p.id.toUtf8();
    const int open = ++m_podcastGen;
    QThreadPool::globalInstance()->start([this, idb, open] {
        const QByteArray j = takeJson(DZPodcastEpisodesJSON(cstr(idb)));
        const QJsonObject marks = QJsonDocument::fromJson(takeJson(DZEpisodeBookmarksJSON())).object();
        QMetaObject::invokeMethod(this, [this, j, open, marks] {
            if (open != m_podcastGen || m_stack->currentIndex() != 8)
                return; // another show, or the page was left
            readEpisodeMarks(marks);
            const QJsonObject obj = QJsonDocument::fromJson(j).object();
            const int gen = ++m_artGen;
            m_episodes.clear();
            for (const QJsonValue &v : obj.value("episodes").toArray())
                m_episodes.push_back(parseEpisode(v.toObject()));
            m_episodeList->clear();
            for (int i = 0; i < m_episodes.size(); ++i) {
                const Episode &e = m_episodes[i];
                QString sub = e.releaseDate;
                if (e.durationMs > 0) {
                    if (!sub.isEmpty())
                        sub += QStringLiteral("   ·   ");
                    sub += timeText(e.durationMs);
                }
                // where it was left: played, or the time left from the account's bookmark
                if (m_heardEpisodes.contains(e.id))
                    sub += QStringLiteral("   ·   ") + tr("Played");
                else if (const qint64 at = m_episodeOffsets.value(e.id) * 1000; at > 0 && e.durationMs > at)
                    sub += QStringLiteral("   ·   ") + tr("%1 left").arg(timeText(e.durationMs - at));
                auto *it = new QListWidgetItem(QIcon(placeholderPix(48)),
                                               sub.isEmpty() ? e.title
                                                             : e.title + "\n" + sub);
                it->setData(Qt::UserRole, i);
                m_episodeList->addItem(it);
                if (!e.artworkUrl.isEmpty())
                    fetchImage(e.artworkUrl, gen, QSize(48, 48), [it](const QImage &img) {
                        it->setIcon(QIcon(QPixmap::fromImage(img)));
                    });
            }
            if (m_episodes.isEmpty())
                m_episodeList->addItem(new QListWidgetItem(tr("No episodes.")));
            statusBar()->showMessage(
                tr("%n episode(s)", "", int(m_episodes.size())), 3000);
        }, Qt::QueuedConnection);
    });
}

// Episodes play as episodes (DZPlayItem "episode"), so they sit outside the queue: clearing it makes next/prev and
// auto-advance no-ops while the episode plays.
void MainWindow::playEpisode(const Episode &e, const QString &showName) {
    if (!m_loggedIn || e.id.isEmpty())
        return;
    m_queue.clear();
    m_queueIndex = -1;
    syncQueueToEngine(); // clear the engine queue too (episodes sit outside it)
    Track t;
    t.id         = e.id;
    t.name       = e.title;
    t.artistLine = showName.isEmpty() ? m_currentPodcastName : showName;
    t.artworkUrl = e.artworkUrl;
    t.durationMs = e.durationMs;
    m_current    = t;
    m_hasCurrent = true;
    m_currentIsEpisode = true;
    setNowPlaying(t);
    m_seek->setRange(0, static_cast<int>(qMax<qint64>(1, e.durationMs)));
    m_seek->setValue(0);
    m_posLabel->setText("0:00");
    m_durLabel->setText(timeText(e.durationMs));
    const QByteArray id = e.id.toUtf8();
    const qint64 dur = e.durationMs;
    command([id, dur] { DZPlayItem(cstr(QByteArrayLiteral("episode")), cstr(id), dur); });
}

// ---- lyrics flow ----------------------------------------------------------

// Transport "Lyrics" button: the lyrics follow whatever is playing.
void MainWindow::openLyrics() {
    // When routed via Connect, the remote device owns the queue — ask the engine
    // for the authoritative now-playing rather than relying on m_current, which
    // might lag behind or reflect the last local track.
    if (char *c = DZConnectedDevice()) {
        const bool remote = (*c != '\0');
        DZFree(c);
        if (remote) {
            const QByteArray npJson = takeJson(DZNowPlayingJSON());
            Track np;
            if (!npJson.isEmpty())
                np = parseTrack(QJsonDocument::fromJson(npJson).object());
            if (np.id.isEmpty()) {
                statusBar()->showMessage(
                    tr("Nothing is playing on the remote device"), 3000);
                return;
            }
            if (const QString why = refusalText(np.isLive ? "live" : "track", "lyrics"); !why.isEmpty()) {
                statusBar()->showMessage(why, 3000);
                return;
            }
            m_lyricsFollowsPlayback = true;
            rememberReturnPage();
            m_stack->setCurrentIndex(4);
            loadLyrics(np.id,
                       np.name + QStringLiteral("   ·   ") + np.artistLine);
            return;
        }
    }
    // Local path: use the known current track.
    if (!m_hasCurrent) {
        statusBar()->showMessage(tr("Nothing is playing"), 3000);
        return;
    }
    if (const QString why = refusalText(m_current.isLive ? "live" : "track", "lyrics"); !why.isEmpty()) {
        statusBar()->showMessage(why, 3000);
        return;
    }
    m_lyricsFollowsPlayback = true;
    rememberReturnPage();
    m_stack->setCurrentIndex(4);
    loadLyrics(m_current.id,
               m_current.name + QStringLiteral("   ·   ") + m_current.artistLine);
}

// Context-menu "Show lyrics": a specific, possibly-not-playing track. These do
// not auto-refresh when the playing track changes.
void MainWindow::openLyricsFor(const QString &trackId, const QString &title) {
    if (!m_loggedIn || trackId.isEmpty())
        return;
    m_lyricsFollowsPlayback = false;
    rememberReturnPage();
    m_stack->setCurrentIndex(4);
    loadLyrics(trackId, title);
}

// Fetch (or serve from cache) the lyrics for a track and render them.
void MainWindow::loadLyrics(const QString &trackId, const QString &title) {
    m_lyricsRequestedId = trackId;
    m_lyricsTitle->setText(title);

    // A placeholder, then a worker (the engine keeps lyrics it read; else DZLyricsJSON is network).
    m_lyricsList->clear();
    m_lyricsTimes.clear();
    m_lyricsActiveRow = -1;
    m_lyricsIsSynced  = false;
    m_lyricsList->addItem(new QListWidgetItem(tr("Loading…")));

    const int gen = ++m_lyricsGen;
    const QByteArray idb = trackId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb, trackId, title, gen] {
        const LyricsData d = parseLyrics(takeJson(DZLyricsJSON(cstr(idb))));
        QMetaObject::invokeMethod(this, [this, trackId, title, d, gen] {
            if (gen != m_lyricsGen)
                return; // a newer lyrics request superseded this one
            renderLyrics(trackId, title, d);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::renderLyrics(const QString &trackId, const QString &title,
                              const LyricsData &d) {
    m_lyricsTitle->setText(title);
    m_lyricsList->clear();
    m_lyricsTimes.clear();
    m_lyricsActiveRow = -1;
    m_lyricsIsSynced  = d.isSynced && !d.lines.isEmpty();

    // A failure or a refusal: the engine's sentence for its kind, never its error text.
    if (!d.kind.isEmpty()) {
        const QByteArray loc = QLocale().name().toUtf8(), kind = d.kind.toUtf8();
        QString text = (d.kind == "offer" || d.kind == "live")
            ? QString::fromUtf8(takeJson(DZRefusalText(cstr(kind), cstr(loc))))
            : engineText("error" + kind);
        if (d.kind == "offer" && DZLyricsOther() == 0)
            text += "\n" + engineText("lyricsOfferHint");
        m_lyricsList->addItem(new QListWidgetItem(text));
        return;
    }
    // A line in another script is followed by its Latin spelling: a row of its own, smaller,
    // marked so the highlight stays on the sung line.
    auto addLatin = [this](const QString &latin, qint64 timeMs, bool synced) {
        auto *item = new QListWidgetItem(latin);
        item->setTextAlignment(Qt::AlignHCenter | Qt::AlignVCenter);
        QFont f = m_lyricsList->font();
        if (f.pointSizeF() > 0)
            f.setPointSizeF(f.pointSizeF() * 0.85);
        else if (f.pixelSize() > 0)
            f.setPixelSize(qMax(1, f.pixelSize() * 85 / 100));
        item->setFont(f);
        item->setData(kLatinRole, true);
        m_lyricsList->addItem(item);
        if (synced)
            m_lyricsTimes.push_back(timeMs);
    };
    // Lyrics from the second source end with a line saying so.
    auto addSource = [this, &d] {
        if (d.source != "lrclib")
            return;
        auto *src = new QListWidgetItem(engineText("lyricsSource"));
        src->setFlags(Qt::NoItemFlags);
        src->setTextAlignment(Qt::AlignHCenter | Qt::AlignVCenter);
        m_lyricsList->addItem(src);
    };

    if (m_lyricsIsSynced) {
        for (const LyricsLine &ln : d.lines) {
            auto *item = new QListWidgetItem(
                ln.text.isEmpty() ? QStringLiteral(" ") : ln.text);
            item->setTextAlignment(Qt::AlignHCenter | Qt::AlignVCenter);
            m_lyricsList->addItem(item);
            m_lyricsTimes.push_back(ln.timeMs);
            if (!ln.latin.isEmpty())
                addLatin(ln.latin, ln.timeMs, true);
        }
        addSource();
        updateLyricsHighlight(DZPositionMS()); // set the active line right away
        return;
    }

    const QString plain = d.plain.trimmed();
    if (plain.isEmpty()) {
        m_lyricsList->addItem(new QListWidgetItem(engineText("lyricsNone")));
        return;
    }
    // With Latin spellings, the lines as the engine counts them (untrimmed), so each finds its own.
    const QStringList lines = d.plainLatin.isEmpty() ? plain.split('\n') : d.plain.split('\n');
    for (int i = 0; i < lines.size(); ++i) {
        auto *item = new QListWidgetItem(lines[i]);
        item->setTextAlignment(Qt::AlignHCenter | Qt::AlignVCenter);
        m_lyricsList->addItem(item);
        if (i < d.plainLatin.size() && !d.plainLatin[i].isEmpty())
            addLatin(d.plainLatin[i], 0, false);
    }
    addSource();
}

// Highlight the last synced line whose start time has passed, and scroll to it.
// Driven by the existing UI tick (same timer that advances the seek bar).
void MainWindow::updateLyricsHighlight(qint64 posMs) {
    if (!m_lyricsIsSynced || m_lyricsTimes.isEmpty())
        return;
    int active = -1;
    for (int i = 0; i < m_lyricsTimes.size(); ++i) {
        if (m_lyricsTimes[i] <= posMs)
            active = i;
        else
            break;
    }
    if (active > 0 && active < m_lyricsList->count() && m_lyricsList->item(active)->data(kLatinRole).toBool())
        --active; // the sung line, not its Latin spelling under it
    if (active == m_lyricsActiveRow)
        return;

    if (m_lyricsActiveRow >= 0 && m_lyricsActiveRow < m_lyricsList->count()) {
        QListWidgetItem *old = m_lyricsList->item(m_lyricsActiveRow);
        QFont f = old->font();
        f.setBold(false);
        old->setFont(f);
        old->setForeground(QBrush()); // restore palette default
    }
    m_lyricsActiveRow = active;
    if (active >= 0 && active < m_lyricsList->count()) {
        QListWidgetItem *it = m_lyricsList->item(active);
        QFont f = it->font();
        f.setBold(true);
        it->setFont(f);
        it->setForeground(QBrush(QColor(kAccent)));
        m_lyricsList->scrollToItem(it, QAbstractItemView::PositionAtCenter);
    }
}

// ---- artist flow ----------------------------------------------------------

void MainWindow::openArtistForCurrent() {
    // When routed via Connect, the remote device owns the queue — ask the engine
    // for the authoritative now-playing (which now carries "artistId") rather than
    // relying on m_current, which might lag or reflect the last local track.
    if (char *c = DZConnectedDevice()) {
        const bool remote = (*c != '\0');
        DZFree(c);
        if (remote) {
            const QByteArray npJson = takeJson(DZNowPlayingJSON());
            Track np;
            if (!npJson.isEmpty())
                np = parseTrack(QJsonDocument::fromJson(npJson).object());
            if (np.id.isEmpty()) {
                statusBar()->showMessage(
                    tr("Nothing is playing on the remote device"), 3000);
                return;
            }
            if (np.artistId.isEmpty()) { // a station has none: it says so (no refusal asked, as GNOME)
                statusBar()->showMessage(
                    tr("Artist unavailable for this track"), 3000);
                return;
            }
            openArtist(np.artistId);
            return;
        }
    }
    // Local path: use the known current track.
    if (!m_hasCurrent) {
        statusBar()->showMessage(tr("Nothing is playing"), 3000);
        return;
    }
    if (m_current.artistId.isEmpty()) {
        statusBar()->showMessage(
            tr("Artist unavailable for this track"), 3000);
        return;
    }
    openArtist(m_current.artistId);
}

void MainWindow::openArtist(const QString &artistId) {
    if (!m_loggedIn || artistId.isEmpty())
        return;
    m_currentArtistId = artistId; // drives the artist-page "Start radio" button
    rememberReturnPage();
    m_stack->setCurrentIndex(5);
    statusBar()->showMessage(tr("Loading…"));

    // Reset the page to a loading state.
    m_artistName->setText(tr("Loading…"));
    m_artistFans->clear();
    m_artistAvatar->setPixmap(placeholderPix(72));
    m_artistTopTracks.clear();
    m_artistTopTable->clearContents();
    m_artistTopTable->setRowCount(0);
    m_artistAlbums.clear();
    m_artistAlbumsGrid->clear();
    m_artistRelated.clear();
    m_artistRelatedGrid->clear();
    m_artistAbout->setVisible(false);

    ++m_artGen;                     // covers of the page left stop
    const int gen = ++m_artistGen;  // the page's own: other loaders' covers do not drop it
    const QByteArray idb = artistId.toUtf8();
    QThreadPool::globalInstance()->start([this, idb, gen] {
        // The profile with the biography and concerts in it, as its "about" member.
        QJsonObject profile = QJsonDocument::fromJson(takeJson(DZArtistProfileJSON(cstr(idb)))).object();
        if (!profile.contains("error"))
            profile["about"] = QJsonDocument::fromJson(takeJson(DZArtistAboutJSON(cstr(idb)))).object();
        const QByteArray j = QJsonDocument(profile).toJson(QJsonDocument::Compact);
        QMetaObject::invokeMethod(this, [this, j, gen] {
            renderArtist(j, gen);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::renderArtist(const QByteArray &json, int gen) {
    if (gen != m_artistGen || m_stack->currentIndex() != 5)
        return; // a newer load (another artist / list reload) took over
    const QJsonObject obj = QJsonDocument::fromJson(json).object();
    if (obj.contains("error")) {
        m_artistName->setText(tr("Artist unavailable"));
        statusBar()->showMessage(tr("Couldn't load artist"), 3000);
        return;
    }

    const ArtistInfo info = parseArtistInfo(obj.value("artist").toObject());
    m_artistName->setText(info.name.isEmpty() ? tr("Artist") : info.name);
    m_artistFans->setText(info.nbFans > 0
        ? tr("%n fan(s)", "", info.nbFans)
        : QString());
    m_artistAvatar->setPixmap(placeholderPix(72));
    if (!info.artworkUrl.isEmpty())
        fetchImage(info.artworkUrl, gen, QSize(72, 72), [this](const QImage &img) {
            m_artistAvatar->setPixmap(QPixmap::fromImage(img));
        });

    // Top tracks — playable through the shared play path.
    m_artistTopTracks.clear();
    for (const QJsonValue &v : obj.value("top").toArray())
        m_artistTopTracks.push_back(parseTrack(v.toObject()));
    fillTrackTable(m_artistTopTable, m_artistTopTracks, gen);

    // Albums — open through the existing album-tracks path.
    m_artistAlbums.clear();
    m_artistAlbumsGrid->clear();
    for (const QJsonValue &v : obj.value("albums").toArray())
        m_artistAlbums.push_back(parseAlbum(v.toObject()));
    for (int i = 0; i < m_artistAlbums.size(); ++i) {
        const Album &a = m_artistAlbums[i];
        auto *it = new QListWidgetItem(QIcon(placeholderPix(110)),
                                       a.name + "\n" + a.artistLine);
        it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
        it->setData(Qt::UserRole, i);
        m_artistAlbumsGrid->addItem(it);
        if (!a.artworkUrl.isEmpty())
            fetchImage(a.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                it->setIcon(QIcon(QPixmap::fromImage(img)));
            });
    }

    // Related artists — clicking opens that artist's page (recurses).
    m_artistRelated.clear();
    m_artistRelatedGrid->clear();
    for (const QJsonValue &v : obj.value("related").toArray())
        m_artistRelated.push_back(parseArtistInfo(v.toObject()));
    for (int i = 0; i < m_artistRelated.size(); ++i) {
        const ArtistInfo &ar = m_artistRelated[i];
        auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), ar.name);
        it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
        it->setData(Qt::UserRole, i);
        m_artistRelatedGrid->addItem(it);
        if (!ar.artworkUrl.isEmpty())
            fetchImage(ar.artworkUrl, gen, QSize(110, 110), [it](const QImage &img) {
                it->setIcon(QIcon(QPixmap::fromImage(img)));
            });
    }

    // Concerts and biography.
    const QJsonObject about = obj.value("about").toObject();
    m_artistConcerts->clear();
    for (const QJsonValue &v : about.value("concerts").toArray()) {
        const QJsonObject c = v.toObject();
        QStringList place;
        for (const char *k : {"venue", "city", "country"})
            if (const QString s = c.value(QLatin1String(k)).toString(); !s.isEmpty())
                place << s;
        const QDateTime when = QDateTime::fromString(c.value("date").toString(), Qt::ISODateWithMs);
        const QString day = when.isValid() ? QLocale().toString(when.date(), QLocale::ShortFormat) : c.value("date").toString().left(10);
        auto *it = new QListWidgetItem(c.value("name").toString() + QStringLiteral("\n") + day + QStringLiteral(" · ") + place.join(QStringLiteral(", ")));
        it->setData(Qt::UserRole, c.value("id").toString());
        m_artistConcerts->addItem(it);
    }
    const QString bio = about.value("bio").toString();
    m_artistBio->setText(bio);
    m_artistAbout->setVisible(m_artistConcerts->count() > 0 || !bio.isEmpty());

    statusBar()->showMessage(info.name, 3000);
}

// A row's heart: filled in the accent while the track is liked, a dim outline otherwise.
void MainWindow::setHeartCell(QTableWidget *table, int row, const Track &t, int likes) {
    // A station's heart is its favorite (kept on this device), a track's its like.
    const bool liked = itemLiked(t);
    QTableWidgetItem *it = table->item(row, 4);
    if (!it) {
        it = new QTableWidgetItem;
        it->setTextAlignment(Qt::AlignCenter);
        table->setItem(row, 4, it);
    }
    if (t.isEpisode) { // an episode has no heart (the engine refuses its like)
        it->setText(QString());
        it->setToolTip(QString());
        return;
    }
    it->setText(liked ? QString::fromUtf8("\xE2\x99\xA5")   // ♥
                      : QString::fromUtf8("\xE2\x99\xA1")); // ♡
    if (likes < 0)
        likes = allows(t.kind(), "like") ? 1 : 0;
    if (likes)
        it->setToolTip(liked ? tr("Unlike") : tr("Like"));
    else
        it->setToolTip(liked ? tr("Remove from favorites") : tr("Add to favorites"));
    if (liked)
        it->setForeground(QColor(kAccent));
    else
        it->setForeground(palette().color(QPalette::PlaceholderText));
}

void MainWindow::refreshLikeIndicators() {
    // Whether each kind may be liked, asked of the engine once per kind, not per row.
    QHash<QByteArray, int> likes;
    auto repaint = [this, &likes](QTableWidget *tbl, const QVector<Track> &vec) {
        if (!tbl || tbl->columnCount() < 5)
            return;
        const int n = qMin(tbl->rowCount(), int(vec.size()));
        for (int i = 0; i < n; ++i) {
            const QByteArray kind(vec.at(i).kind());
            auto k = likes.find(kind);
            if (k == likes.end())
                k = likes.insert(kind, allows(kind.constData(), "like") ? 1 : 0);
            setHeartCell(tbl, i, vec.at(i), *k);
        }
    };
    repaint(m_trackTable,       m_tableTracks);
    repaint(m_searchTrackTable, m_searchTracks);
    repaint(m_artistTopTable,   m_artistTopTracks);
    repaint(m_chartsTrackTable, m_chartsTracks);
    repaint(m_historyTable,     m_historyTracks);
}

// The transport heart grows past its size and settles, unless the style turns
// widget animations off (Plasma's animation speed at its instant end).
void MainWindow::popHeart() {
    if (style()->styleHint(QStyle::SH_Widget_Animation_Duration, nullptr, this) <= 0)
        return;
    const QSize base(22, 22);
    auto *anim = new QPropertyAnimation(m_likeBtn, "iconSize", m_likeBtn);
    anim->setDuration(400);
    anim->setKeyValueAt(0.0, base * 0.6);
    anim->setKeyValueAt(0.5, base * 1.25);
    anim->setKeyValueAt(1.0, base);
    connect(anim, &QPropertyAnimation::finished, m_likeBtn, [this, base] { m_likeBtn->setIconSize(base); });
    anim->start(QAbstractAnimation::DeleteWhenStopped);
}

// ---- track table fill + async art ----------------------------------------

// A track row's cover address on its title item, until the cover is asked for (loadVisibleArt).
static constexpr int kArtUrlRole = Qt::UserRole + 7;

// Row title as shown everywhere: the explicit "E" badge, plus a leading "saved
// offline" glyph (⤓) when the track is available offline.
QString MainWindow::displayTitle(const Track &t) const {
    QString s = badgedTitle(t);
    if (m_offlineIds.contains(t.id))
        s = QString::fromUtf8("\xE2\xA4\x93 ") + s; // ⤓ U+2913 downwards-to-bar
    return s;
}

void MainWindow::fillTrackTable(QTableWidget *table, const QVector<Track> &tracks, int gen) {
    table->clearContents();
    table->setRowCount(tracks.size());
    for (int i = 0; i < tracks.size(); ++i) {
        const Track &t = tracks[i];
        auto *title = new QTableWidgetItem(displayTitle(t));
        title->setIcon(placeholderIcon());
        table->setItem(i, 0, title);
        // Liked Songs: when each was liked, after the artist
        const bool likedList = table == m_trackTable && m_listKey == QLatin1String("liked") && t.addedAt > 0;
        table->setItem(i, 1, new QTableWidgetItem(likedList
            ? t.artistLine + QStringLiteral("   ·   ") +
                  tr("Liked on %1").arg(QLocale().toString(QDateTime::fromSecsSinceEpoch(t.addedAt).date(), QLocale::ShortFormat))
            : t.artistLine));
        table->setItem(i, 2, new QTableWidgetItem(t.albumName));
        auto *dur = new QTableWidgetItem(timeText(t.durationMs));
        dur->setTextAlignment(Qt::AlignRight | Qt::AlignVCenter);
        table->setItem(i, 3, dur);
        setHeartCell(table, i, t);
        title->setData(kArtUrlRole, t.artworkUrl); // fetched once in view (loadVisibleArt)
    }
    table->setProperty("artGen", table->property("artGen").toInt() + 1); // this table's own
    (void)gen;
    if (!table->property("artHooked").toBool()) {
        table->setProperty("artHooked", true);
        connect(table->verticalScrollBar(), &QScrollBar::valueChanged, this, [this, table] { loadVisibleArt(table); });
    }
    QTimer::singleShot(0, this, [this, table] { loadVisibleArt(table); }); // once laid out
}

// The covers of the rows in view (and a screen more below), each fetched once.
void MainWindow::loadVisibleArt(QTableWidget *table) {
    const int rows = table->rowCount();
    if (rows == 0)
        return;
    const int gen = table->property("artGen").toInt();
    int first = table->rowAt(0), last = table->rowAt(table->viewport()->height() * 2);
    if (first < 0)
        first = 0;
    if (last < 0)
        last = rows - 1;
    for (int i = first; i <= last && i < rows; ++i) {
        QTableWidgetItem *it = table->item(i, 0);
        const QString url = it ? it->data(kArtUrlRole).toString() : QString();
        if (url.isEmpty())
            continue;
        it->setData(kArtUrlRole, QString()); // asked for: not again while it is on its way
        // Checked against the table's own generation (bumped only when this table is refilled), so
        // another page's load does not drop the covers of rows already asked for.
        QPointer<QTableWidget> tp(table);
        fetchImageIf(url, QSize(40, 40), [] { return true; }, [tp, i, gen](const QImage &img) {
            if (!tp || tp->property("artGen").toInt() != gen)
                return;
            if (auto *cell = tp->item(i, 0))
                cell->setIcon(QIcon(QPixmap::fromImage(img)));
        });
    }
}

// Download bytes on a worker (DZFetch + QImage::fromData are reentrant), then
// apply on the GUI thread. gen guards against a list having been reloaded since;
// pass gen < 0 to always apply (e.g. the now-playing cover).
void MainWindow::fetchImage(const QString &url, int gen, std::function<void(const QImage &)> apply) {
    fetchImage(url, gen, QSize(), std::move(apply));
}

// fit: the size the picture shows at; it is scaled there on the worker, not on the GUI thread.
// The picture is scaled to fit in device pixels (a 2x screen gets twice the pixels) and marked
// with the ratio, so it shows sharp at fit's logical size.
void MainWindow::fetchImage(const QString &url, int gen, QSize fit, std::function<void(const QImage &)> apply) {
    fetchImageIf(url, fit, [this, gen] { return gen < 0 || gen == m_artGen.load(); }, std::move(apply));
}

// The pictures kept by URL and size, so the rows of an album (one cover) fetch, decode and scale it once.
static constexpr int kArtCached = 300;

void MainWindow::fetchImageIf(const QString &url, QSize fit, std::function<bool()> wanted, std::function<void(const QImage &)> apply) {
    const qreal dpr = devicePixelRatioF();
    const QString key = url + QLatin1Char(' ') + QString::number(fit.width()) + QLatin1Char('x') + QString::number(fit.height()) +
                        QLatin1Char('@') + QString::number(dpr);
    if (const auto c = m_artCache.constFind(key); c != m_artCache.constEnd()) {
        apply(*c);
        return;
    }
    if (const auto w = m_artWaiting.find(key); w != m_artWaiting.end()) {
        w->push_back({std::move(wanted), std::move(apply)}); // one fetch in flight: joined
        return;
    }
    m_artWaiting.insert(key, {{wanted, std::move(apply)}});
    const QByteArray u = url.toUtf8();
    m_artPool.start([this, u, key, fit, dpr, wanted] {
        QImage img;
        // Asked for by a list reloaded before this job ran: nothing to fetch (who joined asks again).
        const bool skipped = !wanted();
        if (!skipped) {
            int len = 0;
            unsigned char *p = DZFetch(cstr(u), &len);
            if (p) {
                if (len > 0)
                    img = QImage::fromData(reinterpret_cast<const uchar *>(p), len);
                DZFreeBytes(p);
            }
            if (!img.isNull() && fit.isValid()) {
                img = img.scaled(fit * dpr, Qt::KeepAspectRatio, Qt::SmoothTransformation);
                img.setDevicePixelRatio(dpr);
            }
        }
        QMetaObject::invokeMethod(this, [this, key, img, skipped, u, fit] {
            const QVector<ArtWaiter> waiting = m_artWaiting.take(key);
            if (skipped) {
                for (const ArtWaiter &w : waiting)
                    if (w.wanted())
                        fetchImageIf(QString::fromUtf8(u), fit, w.wanted, w.apply);
                return;
            }
            if (img.isNull())
                return;
            m_artCache.insert(key, img);
            m_artCacheOrder.push_back(key);
            if (m_artCacheOrder.size() > kArtCached)
                m_artCache.remove(m_artCacheOrder.takeFirst());
            for (const ArtWaiter &w : waiting)
                if (w.wanted())
                    w.apply(img);
        }, Qt::QueuedConnection);
    });
}

// ---- engine queue sync ----------------------------------------------------

// Mirror the whole GUI queue to the engine (DZQueueSet) and align its cursor to
// the playing row (DZQueueSetIndex). Called on every queue (re)build. Both are
// cheap, local engine-state writes (no network / no remote forward — DZQueueSet
// only parses the array and swaps an in-memory slice), so they run directly on
// the GUI thread like DZSetGapless, keeping the engine cursor in lock-step with
// what is audible. The wire shape matches every list call
// ({id,name,durationMs,artistLine,artistId,artists:[{id,name}],albumName,
// artworkUrl,explicit}); js is a named local so it outlives the copying call.
void MainWindow::syncQueueToEngine() {
    QJsonArray arr;
    for (const Track &t : m_queue)
        arr.push_back(trackToJsonObj(t));
    const QByteArray js = QJsonDocument(arr).toJson(QJsonDocument::Compact);
    DZQueueSet(cstr(js));
    DZQueueSetIndex(m_queueIndex);
    m_queueVersion = DZQueueVersion();
}

// Realign just the engine queue cursor after an index-only change (next / prev /
// repeat-one), without re-sending the queue contents.
void MainWindow::syncQueueIndex() {
    DZQueueSetIndex(m_queueIndex);
}

// ---- Up-Next queue editor (right dock) ------------------------------------

// Build the "Up next" dock: the queue list (double-click to jump, context menu
// for play/move/remove/offline) plus a header Clear and footer move/remove
// buttons acting on the selected row. Added to the right dock area; visible by
// default (toggle via the transport button, the View menu or the title-bar X).
void MainWindow::buildQueueDock() {
    m_queueDock = new QDockWidget(tr("Up next"), this);
    m_queueDock->setObjectName(QStringLiteral("queueDock")); // for saveState()
    m_queueDock->setAllowedAreas(Qt::LeftDockWidgetArea | Qt::RightDockWidgetArea);

    auto *panel = new QWidget;
    auto *v = new QVBoxLayout(panel);
    v->setContentsMargins(8, 8, 8, 8);
    v->setSpacing(6);

    auto *head = new QHBoxLayout;
    auto *title = new QLabel(tr("Up next"));
    QFont tf = title->font();
    tf.setBold(true);
    title->setFont(tf);
    head->addWidget(title);
    head->addStretch(1);
    auto *clearBtn = new QToolButton;
    clearBtn->setText(tr("Clear"));
    clearBtn->setAutoRaise(true);
    clearBtn->setToolTip(tr("Clear the upcoming tracks"));
    connect(clearBtn, &QToolButton::clicked, this, &MainWindow::queueClear);
    auto *saveBtn = new QToolButton;
    saveBtn->setText(tr("Save as playlist"));
    saveBtn->setAutoRaise(true);
    connect(saveBtn, &QToolButton::clicked, this, &MainWindow::saveQueueAsPlaylist);
    head->addWidget(saveBtn);
    head->addWidget(clearBtn);
    v->addLayout(head);

    m_queueList = new QListWidget;
    m_queueList->setSelectionMode(QAbstractItemView::SingleSelection);
    m_queueList->setWordWrap(false);
    // Drag a row to reorder: the list moves it, then the queue follows (queueMove redraws it).
    m_queueList->setDragDropMode(QAbstractItemView::InternalMove);
    m_queueList->setDefaultDropAction(Qt::MoveAction);
    connect(m_queueList->model(), &QAbstractItemModel::rowsMoved, this,
            [this](const QModelIndex &, int start, int, const QModelIndex &, int row) {
                const int to = row > start ? row - 1 : row;
                if (to != start)
                    QTimer::singleShot(0, this, [this, start, to] { queueMove(start, to); });
            });    // Double-click (or Enter) a row to jump straight to it.
    connect(m_queueList, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        queueJumpTo(it->data(Qt::UserRole).toInt());
    });
    // Row context menu.
    m_queueList->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_queueList, &QWidget::customContextMenuRequested, this,
            [this](const QPoint &pos) {
                QListWidgetItem *it = m_queueList->itemAt(pos);
                if (!it)
                    return;
                const int r = it->data(Qt::UserRole).toInt();
                if (r < 0 || r >= m_queue.size())
                    return;
                trackMenu(m_queue[r], TrackMenuAt::Queue, m_queueList->viewport()->mapToGlobal(pos), r);
            });
    v->addWidget(m_queueList, 1);

    auto *foot = new QHBoxLayout;
    auto *upBtn   = new QToolButton;
    upBtn->setIcon(symbol(QStringLiteral("keyboard_arrow_up")));
    upBtn->setToolTip(tr("Move up"));
    auto *downBtn = new QToolButton;
    downBtn->setIcon(symbol(QStringLiteral("keyboard_arrow_down")));
    downBtn->setToolTip(tr("Move down"));
    auto *remBtn  = new QToolButton;
    remBtn->setIcon(symbol(QStringLiteral("close")));
    remBtn->setToolTip(tr("Remove from queue"));
    for (QToolButton *b : {upBtn, downBtn, remBtn})
        b->setAutoRaise(true);
    connect(upBtn, &QToolButton::clicked, this, [this] {
        const int r = m_queueList->currentRow();
        if (r > 0)
            queueMove(r, r - 1);
    });
    connect(downBtn, &QToolButton::clicked, this, [this] {
        const int r = m_queueList->currentRow();
        if (r >= 0 && r < m_queue.size() - 1)
            queueMove(r, r + 1);
    });
    connect(remBtn, &QToolButton::clicked, this, [this] {
        const int r = m_queueList->currentRow();
        if (r >= 0 && r != m_queueIndex)
            queueRemoveAt(r);
    });
    foot->addWidget(upBtn);
    foot->addWidget(downBtn);
    foot->addWidget(remBtn);
    foot->addStretch(1);
    v->addLayout(foot);

    m_queueDock->setWidget(panel);
    addDockWidget(Qt::RightDockWidgetArea, m_queueDock);
    resizeDocks({m_queueDock}, {280}, Qt::Horizontal);
    m_queueDock->hide(); // revealed after login (finishLogin) — see the toggle
    connect(m_queueDock, &QDockWidget::visibilityChanged, this, [this](bool shown) {
        if (shown && m_queuePanelDirty)
            refreshQueuePanel();
    });
    refreshQueuePanel(); // empty-state placeholder
}

// Render the Up-Next list. The engine queue (DZQueueJSON) is the display source
// once logged in — it mirrors m_queue, which the GUI keeps in lock-step — with
// m_queue as the authority/fallback (a transient size mismatch means the mirror
// is mid-update, so trust the GUI model). Row data() carries the index used by
// jump/move/remove; the playing row is bold + accent.
void MainWindow::refreshQueuePanel() {
    if (!m_queueDock->isVisible()) {
        m_queuePanelDirty = true; // built when it shows
        return;
    }
    m_queuePanelDirty = false;
    const QVector<Track> &rows = m_queue;
    const int cur = m_queueIndex;

    QSignalBlocker block(m_queueList);
    m_queueList->clear();
    if (rows.isEmpty()) {
        auto *empty = new QListWidgetItem(tr("Queue is empty"));
        empty->setFlags(Qt::NoItemFlags);
        m_queueList->addItem(empty);
        return;
    }
    for (int i = 0; i < rows.size(); ++i) {
        const Track &t = rows[i];
        QString label = displayTitle(t);
        if (!t.artistLine.isEmpty())
            label += QStringLiteral("  ·  ") + t.artistLine;
        auto *it = new QListWidgetItem(label);
        it->setData(Qt::UserRole, i);
        it->setToolTip(label);
        if (i == cur) {
            QFont f = it->font();
            f.setBold(true);
            it->setFont(f);
            it->setForeground(QBrush(QColor(kAccent)));
        }
        m_queueList->addItem(it);
    }
    if (cur >= 0 && cur < m_queueList->count())
        m_queueList->scrollToItem(m_queueList->item(cur));
}

// A track change: the playing row marked (bold, the accent), the rows left as they are.
void MainWindow::markQueueRow(int cur) {
    if (!m_queueDock->isVisible()) {
        m_queuePanelDirty = true;
        return;
    }
    for (int i = 0; i < m_queueList->count(); ++i) {
        QListWidgetItem *it = m_queueList->item(i);
        if (!it->data(Qt::UserRole).isValid())
            continue; // the empty queue's line
        const bool on = it->data(Qt::UserRole).toInt() == cur;
        QFont f = it->font();
        f.setBold(on);
        it->setFont(f);
        it->setForeground(on ? QBrush(QColor(kAccent)) : QBrush());
    }
    if (cur >= 0 && cur < m_queueList->count())
        m_queueList->scrollToItem(m_queueList->item(cur));
}

// Point the cursor (GUI + engine) at wherever the actually-playing track sits
// after a queue edit, so a reorder/removal can never desync playback from the
// visible queue. Explicitly writing DZQueueSetIndex is safe regardless of any
// cursor auto-adjust the granular engine op may have applied.
void MainWindow::realignQueueCursor() {
    if (m_hasCurrent) {
        for (int i = 0; i < m_queue.size(); ++i)
            if (m_queue[i].id == m_current.id) {
                m_queueIndex = i;
                break;
            }
    }
    if (m_queueIndex >= m_queue.size())
        m_queueIndex = m_queue.size() - 1;
    // The engine moves its own cursor with each edit (it stays on the playing row): telling it
    // again here, before the edit lands on the queue worker, would move it twice.
}

// Double-click / "Play now": start the chosen queue row. playCurrent() re-aligns
// the cursor and refreshes the panel.
void MainWindow::queueJumpTo(int row) {
    if (row < 0 || row >= m_queue.size())
        return;
    m_queueIndex = row;
    playCurrent([row] { DZQueueJump(row); }); // a pick: Previous comes back to the row left
}

// Remove a queued track (never the one playing). DZQueueRemove(i) removes the
// same index in the engine mirror; the cursor is then re-anchored to the current
// track's new row.
// edit on the queue worker, then (on the UI thread) then; the worker runs one edit at a time.
void MainWindow::queueEdit(std::function<void()> edit, std::function<void()> then) {
    m_queuePool.setMaxThreadCount(1);
    QPointer<MainWindow> self(this);
    m_queuePool.start([self, edit = std::move(edit), then = std::move(then)] {
        edit();
        const long long v = DZQueueVersion(); // this edit's: the tick does not read the queue again for it
        QMetaObject::invokeMethod(qApp, [self, then, v] {
            if (!self)
                return;
            self->m_queueVersion = v;
            if (then)
                then();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::queueRemoveAt(int row) {
    if (row < 0 || row >= m_queue.size() || row == m_queueIndex)
        return;
    queueEdit([row] { DZQueueRemove(row); });
    m_queue.removeAt(row);
    realignQueueCursor();
    refreshQueuePanel();
    m_queueList->setCurrentRow(qBound(0, row, m_queueList->count() - 1));
    statusBar()->showMessage(tr("Removed from queue"), 2000);
}

// Reorder: DZQueueMove(from,to) mirrors QList::move(from,to) on the engine side.
void MainWindow::queueMove(int from, int to) {
    if (from < 0 || from >= m_queue.size() || to < 0 || to >= m_queue.size() ||
        from == to)
        return;
    queueEdit([from, to] { DZQueueMove(from, to); });
    m_queue.move(from, to);
    realignQueueCursor();
    refreshQueuePanel();
    m_queueList->setCurrentRow(to);
}

// "Play next": insert immediately after the current track. DZQueueInsertNext
// inserts one track JSON after the engine cursor; m_queue mirrors it at
// m_queueIndex+1. With nothing playing yet it is an append.
void MainWindow::queueInsertNext(const Track &t) {
    if (t.id.isEmpty())
        return;
    if (m_queue.isEmpty() || m_queueIndex < 0) {
        queueAppend(t); // nothing plays: next is the end
        return;
    }
    const QByteArray js = QJsonDocument(trackToJsonObj(t)).toJson(QJsonDocument::Compact);
    queueEdit([js] { DZQueueInsertNext(cstr(js)); }); // after any edit still on its way
    m_queue.insert(m_queueIndex + 1, t);
    realignQueueCursor();
    refreshQueuePanel();
    statusBar()->showMessage(tr("Playing next"), 2000);
}

// "Add to queue": the engine appends the one track (DZQueueAppend) and m_queue the same row;
// nothing re-sends the queue.
void MainWindow::queueAppend(const Track &t) {
    if (t.id.isEmpty())
        return;
    m_queue.append(t);
    const QByteArray js = QJsonDocument(QJsonArray{trackToJsonObj(t)}).toJson(QJsonDocument::Compact);
    queueEdit([js] { DZQueueAppend(cstr(js)); }); // after any edit still on its way
    refreshQueuePanel();
    statusBar()->showMessage(tr("Added to queue"), 2000);
}

// Clear queue: the playing track and those before it stay, what follows goes (DZClearQueue), and
// the panel shows the engine's queue. An episode plays outside the queue, so with one playing, or
// nothing, the queue empties.
void MainWindow::queueClear() {
    QMessageBox ask(QMessageBox::Question, tr("Clear queue?"), tr("This will clear all upcoming tracks from your queue."),
                    QMessageBox::Cancel, this);
    const QAbstractButton *clear = ask.addButton(tr("Clear"), QMessageBox::DestructiveRole);
    ask.exec();
    if (ask.clickedButton() != clear)
        return;
    if (m_hasCurrent && !m_currentIsEpisode && m_queueIndex >= 0 && m_queueIndex < m_queue.size()) {
        auto reply = std::make_shared<std::pair<QByteArray, long long>>();
        queueEdit([reply] {
            DZClearQueue();
            reply->first = takeJson(DZQueueJSON());
            reply->second = DZQueueVersion();
        }, [this, reply] {
            m_queue = parseQueue(reply->first);
            m_queueVersion = reply->second;
            refreshQueuePanel();
        });
    } else {
        m_queue.clear();
        m_queueIndex = -1;
        syncQueueToEngine();
        refreshQueuePanel();
    }
    statusBar()->showMessage(tr("Queue cleared"), 2000);
}

// ---- playback -------------------------------------------------------------

void MainWindow::playFrom(const QVector<Track> &list, int index) {
    if (index < 0 || index >= list.size())
        return;
    m_queue = list;
    m_queueIndex = index;
    // A new list: under a search pick's mix context the engine appends the song radio
    // behind it (tick follows the queue's version); any other list clears the context.
    const QByteArray seed = m_radioSeed.toUtf8();
    if (list[index].isLive) // a row of stations: the station's own context
        DZSetListenContext(cstr(QByteArrayLiteral("livestream")), cstr(list[index].id.toUtf8()));
    else
        DZSetListenContext(cstr(!m_radioType.isEmpty() ? m_radioType : seed.isEmpty() ? QByteArray() : QByteArrayLiteral("track_mix_contextual")), cstr(seed));
    m_radioSeed.clear();
    m_radioType.clear();
    syncQueueToEngine(); // remote controllers see + walk this queue
    playCurrent();
}

void MainWindow::copyLink(const QString &kind, const QString &id) {
    const QByteArray kb = kind.toUtf8(), ib = id.toUtf8();
    const QString link = QString::fromUtf8(takeJson(DZItemShareURL(cstr(kb), cstr(ib))));
    if (link.isEmpty())
        return;
    QGuiApplication::clipboard()->setText(link);
    statusBar()->showMessage(tr("Link copied"), 3000);
}

// A whole album or playlist queued by the engine (DZQueueCollection), then the play
// queue and the Up-Next panel reloaded from the engine's.
void MainWindow::queueCollection(const QString &kind, const QString &id, bool next) {
    const QByteArray kb = kind.toUtf8(), ib = id.toUtf8();
    QThreadPool::globalInstance()->start([this, kb, ib, next] {
        const int n = DZQueueCollection(cstr(kb), cstr(ib), next ? 1 : 0);
        if (n == -2) { // an episode plays from this queue: the tracks join it here
            QVector<Track> tracks = parseTracks(takeJson(kb == "album" ? DZAlbumTracksJSON(cstr(ib))
                                                                       : DZPlaylistTracksJSON(cstr(ib))));
            tracks.removeIf([](const Track &t) { return t.unavailable; });
            QMetaObject::invokeMethod(this, [this, tracks, next] {
                if (tracks.isEmpty()) {
                    statusBar()->showMessage(tr("No playable tracks"), 3000);
                    return;
                }
                if (next)
                    for (auto it = tracks.crbegin(); it != tracks.crend(); ++it)
                        queueInsertNext(*it);
                else
                    for (const Track &t : tracks)
                        queueAppend(t);
            }, Qt::QueuedConnection);
            return;
        }
        QMetaObject::invokeMethod(this, [this, n, next] {
            if (n < 0) {
                statusBar()->showMessage(tr("Couldn't load results"), 3000);
                return;
            }
            if (n == 0) {
                statusBar()->showMessage(tr("No playable tracks"), 3000);
                return;
            }
            m_queue = parseQueue(takeJson(DZQueueJSON()));
            m_queueIndex = DZQueueIndex();
            m_queueVersion = DZQueueVersion();
            refreshQueuePanel();
            statusBar()->showMessage(next ? tr("Playing next") : tr("Added to queue"), 2000);
        }, Qt::QueuedConnection);
    });
}

// The shared order: queue, playlist and favorite, share, open.
void MainWindow::itemMenu(QString kind, QString id, QString name,
                          QString artistId, const QPoint &global, bool withOpen) {
    if (id.isEmpty())
        return;
    const bool list = kind == QLatin1String("album") || kind == QLatin1String("playlist");
    const QByteArray kb = kind.toUtf8(), ib = id.toUtf8();
    QMenu menu(this);
    QAction *open = withOpen ? menu.addAction(tr("Open")) : nullptr;
    QAction *next = nullptr, *queue = nullptr, *addPl = nullptr;
    if (list) {
        next = menu.addAction(tr("Play next"));
        queue = menu.addAction(tr("Add to queue"));
        menu.addSeparator();
        addPl = menu.addAction(tr("Add to playlist…"));
    }
    // From the one favorites set the tick keeps (seedFavorites); the account's own playlist has none.
    const bool own = kind == QLatin1String("playlist") && m_favKeys.contains(QStringLiteral("own:") + id);
    const bool fav = m_favKeys.contains(kind + QLatin1Char(':') + id);
    QAction *favorite = own ? nullptr : menu.addAction(fav ? tr("Remove from favorites") : tr("Add to favorites"));
    // Pin to Home (the account's pins: an album, artist, playlist or podcast), and Keep offline
    // for a whole album or playlist (premium).
    const QString pinType = kind == QLatin1String("album") ? QStringLiteral("Album")
                          : kind == QLatin1String("artist") ? QStringLiteral("Artist")
                          : kind == QLatin1String("playlist") ? QStringLiteral("Playlist")
                          : kind == QLatin1String("podcasts") || kind == QLatin1String("show") ? QStringLiteral("Podcast") : QString();
    QAction *pin = pinType.isEmpty() ? nullptr : menu.addAction(isPinned(pinType, id) ? tr("Unpin from Home") : tr("Pin to Home"));
    QAction *keep = nullptr;
    if (list) {
        keep = menu.addAction(tr("Keep offline"));
        keep->setEnabled(m_premium);
    }
    QAction *ban = kind == QLatin1String("artist") ? menu.addAction(tr("Don't recommend this artist")) : nullptr;
    menu.addSeparator();
    QAction *link = menu.addAction(tr("Copy link"));
    QAction *artist = nullptr;
    if (!artistId.isEmpty()) {
        menu.addSeparator();
        artist = menu.addAction(tr("Go to artist"));
    }
    // An album's other versions (deluxe, live...); Deezer's music quiz on a playlist's tracks.
    QAction *versions = kind == QLatin1String("album") ? menu.addAction(tr("Other versions")) : nullptr;
    QAction *quiz = kind == QLatin1String("playlist") ? menu.addAction(tr("Launch a music quiz")) : nullptr;
    // The account's own playlist: rename and delete.
    Playlist mine;
    if (own)
        for (const Playlist &p : m_playlists)
            if (p.id == id)
                mine = p;
    QAction *ren = nullptr, *del = nullptr, *edit = nullptr, *clean = nullptr;
    if (!mine.id.isEmpty()) {
        menu.addSeparator();
        edit = menu.addAction(tr("Edit details…"));
        ren = menu.addAction(tr("Rename…"));
        clean = menu.addAction(engineText("cleanUp"));
        del = menu.addAction(tr("Delete…"));
    }
    QAction *chosen = menu.exec(global);
    if (!chosen)
        return;
    if (chosen == open) {
        for (const Playlist &p : m_playlists)
            if (p.id == id)
                return openPlaylist(p);
    } else if (edit && chosen == edit) {
        editPlaylistDetails(mine);
    } else if (pin && chosen == pin) {
        togglePin(pinType, id);
    } else if (keep && chosen == keep) {
        keepOffline(kind, id, name);
    } else if (ban && chosen == ban) {
        banItem(QStringLiteral("artist"), id);
    } else if (chosen == ren) {
        renamePlaylist(mine);
    } else if (clean && chosen == clean) {
        cleanUpPlaylist(mine);
    } else if (chosen == del) {
        deletePlaylist(mine);
    } else if (chosen == next || chosen == queue) {
        queueCollection(kind, id, chosen == next);
    } else if (chosen == addPl) {
        Track t;
        t.id = id;
        t.name = name;
        addTrackToPlaylist(t, kind);
    } else if (chosen == favorite) {
        const QString key = kind + QLatin1Char(':') + id;
        if (fav) m_favKeys.remove(key); else m_favKeys.insert(key);
        refreshLikeIndicators();
        QThreadPool::globalInstance()->start([this, kb, ib, fav, key] {
            const int ok = DZSetFavorite(cstr(kb), cstr(ib), fav ? 0 : 1);
            QMetaObject::invokeMethod(this, [this, ok, fav, key] {
                if (ok != 1) {
                    if (fav) m_favKeys.insert(key); else m_favKeys.remove(key);
                    refreshLikeIndicators();
                    statusBar()->showMessage(fav ? tr("Couldn't remove from favorites") : tr("Couldn't add to favorites"), 3000);
                }
            }, Qt::QueuedConnection);
        });
    } else if (chosen == link) {
        copyLink(kind, id);
    } else if (chosen == artist) {
        openArtist(artistId);
    } else if (versions && chosen == versions) {
        showVersions(id);
    } else if (quiz && chosen == quiz) {
        openWeb(QStringLiteral("quiz"), id, tr("Music quizzes"));
    }
}

// A search result track: what follows it is the after-search setting, shaped by the
// engine (DZSearchPick): the results, the track alone, or the track's song radio.
void MainWindow::playFromSearch(int index) {
    if (index < 0 || index >= m_searchTracks.size())
        return;
    int from = 0, to = 0;
    recordPick(QStringLiteral("Track"), m_searchTracks[index].id); // the account's recently picked
    // The radio: the track plays at once under its mix's context, which the engine tops up.
    if (DZSearchPick(index, static_cast<int>(m_searchTracks.size()), &from, &to))
        m_radioSeed = m_searchTracks[index].id;
    playFrom(m_searchTracks.mid(from, to - from), index - from);
}

void MainWindow::playCurrent(std::function<void()> play) {
    if (m_queueIndex < 0 || m_queueIndex >= m_queue.size())
        return;
    const Track t = m_queue[m_queueIndex];
    if (t.isLive && t.unavailable) {
        statusBar()->showMessage(tr("This station can't be played."), 3000);
        return;
    }
    m_current = t;
    m_hasCurrent = true;
    m_currentIsEpisode = false;
    setNowPlaying(t);
    showTransport(t);
    const char *kind = t.kind();
    if (!play)
        syncQueueIndex(); // keep the engine cursor on the row we're starting
    const QByteArray id = t.id.toUtf8();
    const qint64 dur = t.durationMs;
    const QByteArray kb(kind);
    // A play prepares the stream over the network: run it off the GUI thread, as its kind (a
    // station from the live edge).
    if (play)
        command(std::move(play));
    else
        command([kb, id, dur] { DZPlayItem(cstr(kb), cstr(id), dur); });
    if (!allows(kind, "queue")) {
        refreshQueuePanel();
        return; // nothing follows a station: the engine refuses to queue one
    }
    // Gapless/crossfade: prime the engine with the deterministic next track.
    preloadNext();
    refreshQueuePanel(); // move the "now playing" highlight to this row
}

// The scrubber and the modes for the track that starts. What it allows is the engine's: a station
// has no position, no shuffle or repeat.
void MainWindow::showTransport(const Track &t) {
    const char *kind = t.kind();
    m_seek->setRange(0, static_cast<int>(qMax<qint64>(1, t.durationMs)));
    m_seek->setValue(0);
    m_seek->setEnabled(allows(kind, "seek"));
    m_shuffleBtn->setEnabled(allows(kind, "shuffle")); // built with the window
    m_repeatBtn->setEnabled(allows(kind, "repeat"));
    m_posLabel->setText(t.isLive ? tr("LIVE") : QStringLiteral("0:00"));
    m_durLabel->setText(t.isLive ? QString() : timeText(t.durationMs));
}

void MainWindow::setNowPlaying(const Track &t) {
    m_explicitBadge->setVisible(t.isExplicit);
    m_offlineBadge->setVisible(m_offlineIds.contains(t.id));
    // A station: what it plays now, then its artist and the station (LIVE until it says).
    const QString line2 = !t.isLive ? t.artistLine
                          : t.name == t.station ? tr("LIVE")
                          : t.artistLine.isEmpty() ? t.station : t.artistLine + QStringLiteral(" · ") + t.station;
    m_nowPlaying->setText(t.name + "\n" + line2);
    m_cover->setPixmap(placeholderPix(56));
    refreshLikeButton(); // reflect liked state for the new track

    // Push the new track to the OS media overlay / lock-screen.
    if (m_mpris) {
        m_mpris->setLive(!allows(t.kind(), "seek")); // no position to seek to (a station)
        m_mpris->updateMetadata(t.name, t.artistLine, t.isLive ? t.station : t.albumName, t.artworkUrl,
                                t.isLive ? 0 : t.durationMs, t.id);
        m_mpris->updateStatus(QStringLiteral("Playing"));
        m_lastStatus = QStringLiteral("Playing");
    }
    const int token = ++m_playGen; // a newer track invalidates this cover
    tintTransport(t.artworkUrl);
    if (!t.artworkUrl.isEmpty())
        fetchImage(t.artworkUrl, -1, QSize(128, 128), [this, token, t](const QImage &img) {
            if (token != m_playGen)
                return; // a later track started before this cover arrived
            const qreal dpr = devicePixelRatioF();
            QPixmap pm = QPixmap::fromImage(img.scaled(QSize(56, 56) * dpr, Qt::KeepAspectRatio, Qt::SmoothTransformation));
            pm.setDevicePixelRatio(dpr);
            m_cover->setPixmap(pm);
            fadeIn(m_cover, 0.0); // the new cover fades in
            notifyTrack(t, img);
        });
    else
        notifyTrack(t, QImage());
}

// The cover's dominant color behind the transport bar, only as far as the window text keeps a
// contrast of 4.5:1 on the palette's window color (DZCoverWash).
void MainWindow::tintTransport(const QString &artworkUrl) {
    const int gen = ++m_tintGen;
    if (artworkUrl.isEmpty()) {
        static_cast<Glass *>(m_transport)->setWash(Qt::transparent);
        return;
    }
    const QByteArray u = artworkUrl.toUtf8();
    const QByteArray back = palette().color(QPalette::Window).name().toUtf8();
    const QByteArray text = palette().color(QPalette::WindowText).name().toUtf8();
    QThreadPool::globalInstance()->start([this, u, back, text, gen] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZCoverWash(cstr(u), cstr(back), cstr(text)))).object();
        const QColor tint(o.value("color").toString());
        const int alpha = qRound(o.value("alpha").toDouble() * 255);
        QMetaObject::invokeMethod(this, [this, gen, tint, alpha] {
            if (gen != m_tintGen || !tint.isValid())
                return;
            QColor wash = tint;
            wash.setAlpha(alpha);
            static_cast<Glass *>(m_transport)->setWash(wash);
        }, Qt::QueuedConnection);
    });
}
// Opacity from `from` back to 1 over the cover-change duration (200 ms).
void MainWindow::fadeIn(QWidget *w, double from) {
    auto *effect = new QGraphicsOpacityEffect(w);
    w->setGraphicsEffect(effect); // replaces (and deletes) a previous one
    auto *anim = new QPropertyAnimation(effect, "opacity", effect);
    anim->setDuration(200);
    anim->setStartValue(from);
    anim->setEndValue(1.0);
    connect(anim, &QPropertyAnimation::finished, w, [w] { w->setGraphicsEffect(nullptr); });
    anim->start();
}

// While a download job runs, its tracks done of the total on the task manager entry
// (com.canonical.Unity.LauncherEntry, read by Plasma's task manager); jobs as followDownloads read them.
void MainWindow::launcherProgress(const QJsonArray &jobs) {
    double progress = -1;
    for (const QJsonValue &v : jobs) {
        const QJsonObject j = v.toObject();
        if (j.value("state").toString() == QLatin1String("running") && j.value("total").toInt() > 0)
            progress = double(j.value("done").toInt()) / j.value("total").toInt();
    }
    QDBusMessage m = QDBusMessage::createSignal(QStringLiteral("/dev/scharkenberg/PurpleDisc"),
                                                QStringLiteral("com.canonical.Unity.LauncherEntry"),
                                                QStringLiteral("Update"));
    QVariantMap props{{QStringLiteral("progress-visible"), progress >= 0}};
    if (progress >= 0)
        props.insert(QStringLiteral("progress"), progress);
    m << QStringLiteral("application://") + QGuiApplication::desktopFileName() + QStringLiteral(".desktop") << props;
    QDBusConnection::sessionBus().send(m);
}

// A desktop notification with the cover when the track changes and the window is in the
// background (org.freedesktop.Notifications; Settings switch, default off).
void MainWindow::notifyTrack(const Track &t, const QImage &cover) {
    if (!m_trackNotify || isActiveWindow())
        return;
    QVariantMap hints;
    if (!cover.isNull()) {
        // In the user's runtime folder ($XDG_RUNTIME_DIR, the user's only), readable by the user only.
        const QString path = QDir(QStandardPaths::writableLocation(QStandardPaths::RuntimeLocation)).filePath(QStringLiteral("purpledisc-cover.png"));
        QFile f(path);
        if (f.open(QIODevice::WriteOnly | QIODevice::Truncate, QFileDevice::ReadOwner | QFileDevice::WriteOwner)) {
            f.setPermissions(QFileDevice::ReadOwner | QFileDevice::WriteOwner);
            if (cover.scaled(128, 128, Qt::KeepAspectRatio, Qt::SmoothTransformation).save(&f, "PNG"))
                hints.insert(QStringLiteral("image-path"), QUrl::fromLocalFile(path).toString());
        }
    }
    QDBusInterface n(QStringLiteral("org.freedesktop.Notifications"), QStringLiteral("/org/freedesktop/Notifications"),
                     QStringLiteral("org.freedesktop.Notifications"));
    n.asyncCall(QStringLiteral("Notify"), QStringLiteral("Purple Disc"), uint(0), QString(), t.name, t.artistLine,
                QStringList(), hints, int(-1));
}

// DZTogglePause is instant locally but a blocking HTTP request when routed to
// a Connect device — never call it on the GUI thread.
void MainWindow::togglePause() {
    // Nothing is loaded (a restored queue, one that ended): the queue's row plays, where it was left.
    if (m_pollState != 1 && m_pollState != 2 && m_pollState != 3 && !m_pollRouted && !m_currentIsEpisode
        && m_queueIndex >= 0 && m_queueIndex < m_queue.size()) {
        playCurrent([row = m_queueIndex] { DZQueueJump(row); });
        return;
    }
    command([] { DZTogglePause(); });
}

// Next and Previous are the engine's (shuffle's one order, repeat, rows Deezer does not stream);
// tick() shows the row they reach.
void MainWindow::next() {
    if (!m_queue.isEmpty())
        command([] { DZNext(); });
}

// The queue's rows as the engine's rules read them (DZQueueNext): one mark per row.
QByteArray MainWindow::queueRows() const {
    QByteArray rows;
    rows.reserve(m_queue.size());
    for (const Track &t : m_queue)
        rows.append(t.unavailable ? 'u' : t.isEpisode ? 'e' : t.isLive ? 'l' : '.');
    return rows;
}

void MainWindow::prev() {
    if (m_queue.isEmpty())
        return;
    // From 3 s in the engine restarts the track instead: the media controls hear of the jump.
    if (m_mpris && DZPreviousRestarts(DZPositionMS()) && allows(m_current.kind(), "seek"))
        m_mpris->notifySeeked(0);
    command([] { DZPrevious(); });
}

// The next index that will play if nothing intervenes — linear next, or wrap to
// 0 under repeat-all. Returns -1 when there is no deterministic next (shuffle,
// repeat-one, or end of a non-repeating queue), in which case nothing is
// preloaded and the engine won't gaplessly swap.
int MainWindow::nextIndexDeterministic() const {
    if (m_shuffle || m_queue.isEmpty())
        return -1; // under shuffle the engine preloads its own order's next
    return DZQueueNext(cstr(queueRows()), m_queueIndex, m_repeat, 1);
}

// Preload the deterministic next track so the engine can swap to it gaplessly /
// with a crossfade when the current one ends. No-op unless that's enabled.
void MainWindow::preloadNext() {
    if (!autoTransitionEnabled())
        return;
    const int ni = nextIndexDeterministic();
    // Nothing follows a station gaplessly, nor does one follow: the engine refuses to queue one.
    if (ni < 0 || ni >= m_queue.size() || !allows(m_current.kind(), "queue"))
        return;
    const Track t = m_queue[ni];
    if (t.id.isEmpty() || !allows(t.kind(), "queue"))
        return;
    const QByteArray id = t.id.toUtf8();
    const qint64 dur = t.durationMs;
    QThreadPool::globalInstance()->start([id, dur] { DZPreload(cstr(id), dur); });
}

// DZSetVolume is instant locally but a blocking HTTP request (15 s timeout)
// when routed to a Connect device, and valueChanged fires for every step of a
// slider drag — send from a single worker that always pushes the newest value,
// coalescing the intermediate ones.
void MainWindow::setVolume(int percent) {
    if (m_mpris)
        m_mpris->updateVolume(percent / 100.0);
    m_pendingVol.store(percent);
    if (m_volInFlight.exchange(true))
        return; // the live sender picks the new value up
    QThreadPool::globalInstance()->start([this] {
        int sent = -1;
        for (;;) {
            const int v = m_pendingVol.load();
            if (v != sent) {
                DZSetVolume(v / 100.0);
                sent = v;
                continue;
            }
            m_volInFlight.store(false);
            // A setVolume() racing between the load and the store above saw
            // the sender as still alive and didn't start one — reclaim it.
            if (m_pendingVol.load() == sent || m_volInFlight.exchange(true))
                return;
        }
    });
}

// ---- Purple Disc Connect (LAN device picker) -------------------------------

// Cast button: discover Purple Disc instances on the LAN, then offer a Spotify-
// Connect-style picker. Discovery blocks ~0.7s on the network, so it runs on a
// worker and the modal picker opens with the results (mirroring addTrackToPlaylist).
void MainWindow::openConnectPicker() {
    if (!m_loggedIn)
        return;
    // Re-entrancy guard: ignore extra clicks while a scan is already in flight so
    // a burst of clicks can't stack worker scans (and, in turn, stacked dialogs).
    if (m_connectScanning)
        return;
    m_connectScanning = true;
    // Loading state: disable the button and announce the scan. Discovery ALWAYS
    // re-runs here, so every open reflects the current LAN — never a stale list.
    if (m_connectBtn)
        m_connectBtn->setEnabled(false);
    statusBar()->showMessage(tr("Scanning for devices…"));
    QThreadPool::globalInstance()->start([this] {
        const QVector<ConnectDevice> devs = parseDevices(takeJson(DZDiscoverDevices(700)));
        QString connected;
        if (char *c = DZConnectedDevice()) {
            connected = QString::fromUtf8(c);
            DZFree(c);
        }
        QMetaObject::invokeMethod(this, [this, devs, connected] {
            statusBar()->clearMessage();
            if (m_connectBtn)
                m_connectBtn->setEnabled(true);
            m_connectScanning = false;
            // A brand-new dialog + QListWidget is built from these fresh results
            // every time, so no stale device state can survive between opens.
            showConnectPicker(devs, connected);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::showConnectPicker(const QVector<ConnectDevice> &devices,
                                   const QString &connectedAddr) {
    QDialog dlg(this);
    dlg.setWindowTitle(QStringLiteral("Purple Disc Connect"));
    auto *v = new QVBoxLayout(&dlg);
    v->addWidget(new QLabel(tr("Play on a device:")));
    auto *list = new QListWidget;

    // Mark the active entry (bold + accent), matching the lyrics-highlight style.
    auto markActive = [](QListWidgetItem *it) {
        QFont f = it->font();
        f.setBold(true);
        it->setFont(f);
        it->setForeground(QBrush(QColor(kAccent)));
    };

    // "This computer" — selecting it returns playback here (DZDisconnectDevice).
    auto *here = new QListWidgetItem(tr("This computer") + QStringLiteral("\n") + tr("Local playback"));
    here->setData(Qt::UserRole, QString());  // empty addr = local
    list->addItem(here);
    QListWidgetItem *active = here;          // current connection (default: local)
    if (connectedAddr.isEmpty())
        markActive(here);

    for (const ConnectDevice &d : devices) {
        QString sub = deviceTypeLabel(d.client);
        if (!d.version.isEmpty())
            sub += QStringLiteral(" · Purple Disc ") + d.version;
        auto *it = new QListWidgetItem(
            (d.name.isEmpty() ? QStringLiteral("Purple Disc") : d.name) + "\n" + sub);
        it->setData(Qt::UserRole, d.addr);
        it->setData(Qt::UserRole + 1, d.name);
        list->addItem(it);
        if (!d.addr.isEmpty() && d.addr == connectedAddr) {
            markActive(it);
            active = it;
        }
    }
    if (devices.isEmpty()) {
        auto *none = new QListWidgetItem(tr("No devices found."));
        none->setFlags(Qt::NoItemFlags); // a hint, not a selectable row
        list->addItem(none);
    }

    list->setCurrentItem(active);
    v->addWidget(list, 1);
    auto *bb = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel);
    v->addWidget(bb);
    connect(bb, &QDialogButtonBox::accepted, &dlg, &QDialog::accept);
    connect(bb, &QDialogButtonBox::rejected, &dlg, &QDialog::reject);
    connect(list, &QListWidget::itemActivated, &dlg, &QDialog::accept);
    if (dlg.exec() != QDialog::Accepted)
        return;
    QListWidgetItem *sel = list->currentItem();
    if (!sel || !(sel->flags() & Qt::ItemIsSelectable))
        return;
    const QString addr = sel->data(Qt::UserRole).toString();
    if (addr.isEmpty())
        disconnectDevice();
    else
        connectDevice(addr, sel->data(Qt::UserRole + 1).toString());
}

// Route playback to the chosen device. DZConnectDevice does a network handshake,
// so it runs on a worker; the button + status bar reflect the result.
void MainWindow::connectDevice(const QString &addr, const QString &name, const QString &code) {
    const QByteArray ab = addr.toUtf8(), cb = code.toUtf8();
    const QString label = name.isEmpty() ? addr : name;
    m_connectName = label;
    statusBar()->showMessage(tr("Connecting to %1…").arg(label));
    QThreadPool::globalInstance()->start([this, ab, cb, label] {
        const bool wrong = !cb.isEmpty() && !DZPairDevice(cstr(ab), cstr(cb));
        const bool ok = !wrong && DZConnectDevice(cstr(ab));
        const bool ask = wrong || (!ok && DZConnectNeedsPairing());
        QMetaObject::invokeMethod(this, [this, ok, ask, wrong, ab, label] {
            if (!ok)
                m_connectName.clear();
            if (ask) { // the code the device shows; a wrong one is asked for again
                statusBar()->clearMessage();
                bool typed = false;
                const QString line = engineText("pairAsk");
                const QString next = QInputDialog::getText(this, label,
                    wrong ? engineText("pairWrong") + QStringLiteral("\n\n") + line : line,
                    QLineEdit::Normal, QString(), &typed).trimmed();
                if (typed && !next.isEmpty())
                    connectDevice(QString::fromUtf8(ab), label, next);
                else
                    refreshConnectButton();
                return;
            }
            statusBar()->showMessage(ok
                ? tr("Playing on %1").arg(label)
                : tr("Couldn't connect to %1").arg(label), 4000);
            refreshConnectButton();
        }, Qt::QueuedConnection);
    });
}

// Return playback to this computer. DZDisconnectDevice sends a synchronous
// Stop to the remote peer, so it runs on a worker like connectDevice.
void MainWindow::disconnectDevice() {
    statusBar()->showMessage(tr("Disconnecting…"));
    QThreadPool::globalInstance()->start([this] {
        DZDisconnectDevice();
        QMetaObject::invokeMethod(this, [this] {
            m_connectName.clear();
            statusBar()->showMessage(tr("Playing on this computer"), 3000);
            refreshConnectButton();
        }, Qt::QueuedConnection);
    });
}

// Paint the repeat toggle for the given mode (0 off, 1 all, 2 one) and record it
// in m_repeat. Emits nothing to the engine — the click handler commands DZSetRepeat
// and tick() calls this to reconcile the button with engine truth (phone remote /
// control API / routed device). Uses QToolButton::clicked (not toggled), so
// setChecked here never re-fires the cycle handler.
void MainWindow::applyRepeatButton(int mode) {
    m_repeat = mode;
    if (!m_repeatBtn)
        return;
    m_repeatBtn->setIcon(symbol(
        mode == 2 ? QStringLiteral("repeat_one")
                  : QStringLiteral("repeat")));
    m_repeatBtn->setChecked(mode != 0);
    m_repeatBtn->setToolTip(mode == 0 ? tr("Repeat: off")
                            : mode == 1 ? tr("Repeat: all")
                                        : tr("Repeat: one"));
}

// Set the shuffle toggle without re-commanding the engine. m_shuffleBtn drives
// DZSetShuffle from its toggled() signal, so tick()'s reconcile blocks signals
// while syncing the button to engine truth to avoid a feedback command.
void MainWindow::applyShuffleButton(bool on) {
    m_shuffle = on;
    if (!m_shuffleBtn)
        return;
    QSignalBlocker block(m_shuffleBtn);
    m_shuffleBtn->setChecked(on);
}

// Paint the cast button: accent + the device name in the tooltip when routed to
// a remote device, plain otherwise. The connected address is authoritative.
void MainWindow::refreshConnectButton() {
    if (!m_connectBtn)
        return;
    QString connected;
    if (char *c = DZConnectedDevice()) {
        connected = QString::fromUtf8(c);
        DZFree(c);
    }
    m_castAddr = connected; // cache the truth tick() diffs against
    const bool remote = !connected.isEmpty();
    m_connectBtn->setStyleSheet(remote ? QString("QToolButton{color:%1;}").arg(kAccent)
                                       : QString());
    m_connectBtn->setToolTip(remote
        ? tr("Connected to %1 — choose a device")
              .arg(m_connectName.isEmpty() ? connected : m_connectName)
        : tr("Connect to a device"));

    // Persistent "Playing on <device>" indicator in the status-bar corner while
    // routed to a Connect device; hidden when playing locally. Built lazily on
    // first cast (mirrors the Free-quality hint).
    if (remote) {
        const QString name = m_connectName.isEmpty() ? connected : m_connectName;
        if (!m_castLabel) {
            m_castLabel = new QLabel;
            m_castLabel->setStyleSheet(QString("color:%1;font-weight:bold;").arg(kAccent));
            statusBar()->addPermanentWidget(m_castLabel);
        }
        m_castLabel->setText(tr("Playing on %1").arg(name));
        m_castLabel->show();
    } else if (m_castLabel) {
        m_castLabel->hide();
    }
}

// ---- poll loop ------------------------------------------------------------

void MainWindow::command(std::function<void()> fn) {
    QThreadPool::globalInstance()->start([this, fn] {
        fn();
        QMetaObject::invokeMethod(this, &MainWindow::pollSoon, Qt::QueuedConnection);
    });
}

void MainWindow::pollSoon() {
    if (m_loggedIn)
        m_poll->start(30);
}

int MainWindow::pollDelay() const {
    // DZState: 0 stopped, 1 loading, 2 playing, 3 paused, 4 error
    const bool shown = isVisible() && !isMinimized();
    if ((m_pollState == 1 || m_pollState == 2) && !m_pollRouted) // loading: the next song starting
        return shown ? 250 : 1000;
    if (m_pollState == 1 || (m_pollState == 2 && shown))
        return 1000;
    return 0; // nothing moves on screen: wait for the engine's change (waitForChange)
}

// waitForChange polls again when the engine reports a change (DZWaitChange: its state, the
// favorites, offline music, downloads, a Connect device), at most a minute later, instead of
// on a timer while no position moves on screen.
void MainWindow::waitForChange() {
    if (m_waitingChange)
        return;
    m_waitingChange = true;
    const long long gen = m_changeGen;
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self, gen] {
        const long long g = DZWaitChange(gen, 60000);
        QMetaObject::invokeMethod(qApp, [self, g] {
            if (!self)
                return;
            self->m_waitingChange = false;
            self->m_changeGen = g;
            self->pollSoon();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::syncSpeed() {
    const QString s = QLocale().toString(DZPlaybackSpeed()) + QStringLiteral("×");
    m_speedBtn->setText(s);
    m_speedBtn->setToolTip(tr("Episode speed: %1").arg(s));
}

void MainWindow::tick() {
    // One read of the fast fields, the finished count first (a finish is not taken for a gapless
    // swap); the settings, their strings included, only when the engine's version of them moved.
    long long p[12] = {};
    DZPoll(p, 12);
    const bool settingsMoved = p[7] != m_settingsVersion;
    m_settingsVersion = p[7];
    if (settingsMoved) {
        syncPrivate();
        syncSpeed();
        m_volumeDue = true;
        m_preview = DZIsPreview() == 1;
    }
    m_speedBtn->setVisible(m_hasCurrent && m_currentIsEpisode);
    if (m_mpris) // an episode's speed, or 1 (setRate does nothing when it did not move)
        m_mpris->setRate(m_hasCurrent && m_currentIsEpisode ? DZPlaybackSpeed() : 1.0);
    if (!m_loggedIn)
        return;
    if (const qint64 fv = p[8]; fv != m_favVersion) {
        m_favVersion = fv;
        seedFavorites();
    }
    const int   st  = static_cast<int>(p[1]);
    const qint64 pos = st == 0 && m_hasCurrent ? DZQueueResumeMS() : p[2]; // stopped: where a restored row starts
    const qint64 dur = p[3];
    followDownloads(p[11]);                        // the download jobs, when their version moved
    if (p[9] != m_elsewhereVersion || st != m_elsewhereState) { // what plays there, or here, moved
        m_elsewhereVersion = p[9];
        m_elsewhereState = st;
        updateElsewhere(st);
    }

    if (dur > 0 && m_seek->maximum() != static_cast<int>(dur))
        m_seek->setRange(0, static_cast<int>(dur));
    if (!m_seeking)
        m_seek->setValue(static_cast<int>(qMin<qint64>(pos, m_seek->maximum())));
    if (m_hasCurrent && m_current.isLive) {
        m_posLabel->setText(m_current.reconnecting ? tr("Reconnecting…") : tr("LIVE"));
        m_durLabel->clear();
    } else {
        m_posLabel->setText(timeText(pos));
        if (dur > 0)
            m_durLabel->setText(timeText(dur));
    }

    if (st != m_pollState || m_playBtn->icon().isNull())
        m_playBtn->setIcon(symbol(st == 2 ? QStringLiteral("pause") : QStringLiteral("play_arrow")));
    m_pollState = st;

    // Reconcile the repeat/shuffle toggles with the engine's truth so external
    // changes (phone remote, control API, a routed Connect device) reflect. The
    // click/toggle handlers command the engine; this reads it back. DZGetRepeat
    // returns "off"/"all"/"one" (malloc'd — free with DZFree).
    if (settingsMoved) {
        if (char *rp = DZGetRepeat()) {
            const QByteArray mode(rp);
            DZFree(rp);
            const int rm = mode == "one" ? 2 : mode == "all" ? 1 : 0;
            if (rm != m_repeat)
                applyRepeatButton(rm);
        }
        const bool sh = (DZGetShuffle() != 0);
        if (sh != m_shuffle)
            applyShuffleButton(sh);
    }

    // Mirror an externally-changed volume (phone remote / control API / routed
    // device) back into the slider while no local send is pending, so the slider
    // tracks reality and the next local nudge can't snap audio to a stale value.
    // Guard against a slider drag in progress. Block signals so setValue doesn't
    // bounce back through setVolume as a redundant command. (Mirrors macOS.)
    if (m_volumeDue && !m_volInFlight.load() && !m_vol->isSliderDown()) {
        m_volumeDue = false;
        const int v = static_cast<int>(qRound(DZVolume() * 100));
        if (v != m_vol->value()) {
            QSignalBlocker block(m_vol);
            m_vol->setValue(v);
        }
    }

    // Keep the casting indicator honest against the engine's connected-device
    // truth (covers a remote-initiated disconnect). DZConnectedDevice is a cheap
    // cached read; only repaint when it actually changes.
    if (settingsMoved) {
        QString conn;
        if (char *c = DZConnectedDevice()) {
            conn = QString::fromUtf8(c);
            DZFree(c);
        }
        m_pollRouted = !conn.isEmpty();
        if (conn != m_castAddr)
            refreshConnectButton();
    }

    // Mirror playback status + position to the OS media controls. DZState enum:
    // 0 Stopped, 1 Loading, 2 Playing, 3 Paused, 4 Errored.
    if (m_mpris) {
        const QString status = st == 1 || st == 2 ? QStringLiteral("Playing") // loading: the next song starting
                               : st == 3 ? QStringLiteral("Paused")
                                         : QStringLiteral("Stopped");
        if (status != m_lastStatus) {
            m_mpris->updateStatus(status);
            m_lastStatus = status;
        }
        m_mpris->updatePosition(pos);
    }

    // Keep the now-playing display in sync with the engine's truth: tracks started
    // on this device AND, when routed via Purple Disc Connect, the remote device's
    // current track. Act only on a real track whose id differs from what's shown;
    // an empty object ("{}", no id) leaves the display untouched (keep last). The
    // id guard means setNowPlaying — and so the artwork refetch — runs only on an
    // actual change, avoiding flicker and redundant cover downloads.
    // Read (and its JSON made) only when the engine's version of it moved.
    QByteArray npJson;
    if (const long long npv = p[6]; npv != m_npVersion) {
        m_npVersion = npv;
        m_formatDue = true;
        npJson = takeJson(DZNowPlayingJSON());
    }
    if (!npJson.isEmpty()) {
        const Track nt = parseTrack(QJsonDocument::fromJson(npJson).object());
        if (nt.isLive && m_current.isLive && nt.id == m_current.id &&
            (nt.name != m_current.name || nt.artistLine != m_current.artistLine || nt.reconnecting != m_current.reconnecting)) {
            // A station's title follows what it plays now, under the same id.
            m_current = nt;
            setNowPlaying(nt);
        } else if (!nt.id.isEmpty() && nt.id != m_current.id) {
            m_current = nt;
            m_hasCurrent = true;
            m_currentIsEpisode = false;
            setNowPlaying(nt);
        }
    }

    // Follow the engine queue cursor. Once the GUI mirrors its queue to the
    // engine (DZQueueSet + DZQueueSetIndex), the ENGINE owns natural-finish
    // auto-advance and DZFinishedCount stops bumping for those finishes — so the
    // counter-driven block at the bottom won't fire for them. Adopt an
    // engine-driven advance into the GUI's queue pointer (now-playing was
    // already refreshed above from DZNowPlayingJSON) and re-arm the
    // deterministic preload so gapless/crossfade keeps working for later tracks.
    // qi == -1 means no synced queue (e.g. a podcast episode) — leave the
    // DZFinishedCount path in charge there. A user-initiated next/prev keeps the
    // cursor aligned via syncQueueIndex(), so qi == m_queueIndex and this no-ops.
    // The play queue follows what the engine added to its queue (a song radio's mix, a
    // remote's edit): read again when the queue's version moves.
    const long long qv = p[5];
    if (qv != m_queueVersion) {
        m_queueVersion = qv;
        if (m_loggedIn && !m_currentIsEpisode) {
            m_queue = parseQueue(takeJson(DZQueueJSON()));
            m_queueIndex = DZQueueIndex();
            refreshQueuePanel();
            // The queue kept from the last run: its row shows, ready to play.
            if (!m_hasCurrent && st == 0 && m_queueIndex >= 0 && m_queueIndex < m_queue.size()) {
                m_current = m_queue[m_queueIndex];
                m_hasCurrent = true;
                m_currentIsEpisode = false;
                setNowPlaying(m_current);
                showTransport(m_current);
            }
        }
    }
    if (m_pendingSeekMs > 0 && st == 2 && m_current.id == m_pendingSeekId) {
        const qint64 ms = m_pendingSeekMs; // Play here: where it stood in the other player
        m_pendingSeekMs = 0;
        command([ms] { DZSeek(ms); });
    }
    const int qi = static_cast<int>(p[4]);
    if (qi >= 0 && qi < m_queue.size() && qi != m_queueIndex) {
        m_queueIndex = qi;
        showTransport(m_queue[qi]);
        preloadNext();
        markQueueRow(qi); // follow the engine-driven advance in the Up-Next panel
    }

    // Show the actual output format next to the now-playing title.
    if (m_hasCurrent && (m_formatDue || settingsMoved)) {
        m_formatDue = false;
        // The chip's text is the engine's (DZFormatChip), the label its tooltip.
        const QString label = QString::fromUtf8(takeJson(DZFormat()));
        m_formatChip->setText(QString::fromUtf8(takeJson(DZFormatChip())));
        m_formatChip->setToolTip(tr("Audio quality: %1").arg(label));
        m_formatChip->setVisible(!label.isEmpty());
        m_explicitBadge->setVisible(m_current.isExplicit);
        const QString np = m_current.name + "\n" + m_current.artistLine;
        if (m_nowPlaying->text() != np)
            m_nowPlaying->setText(np);
    }

    // Flag when the engine is only streaming a 30-second preview (e.g. a track
    // not fully available on the current plan / region). Hidden when idle.
    m_previewBadge->setVisible(m_hasCurrent && m_preview);

    // Reconcile the "offline" badge with the current track (covers a track that
    // was saved for offline while it kept playing).
    m_offlineBadge->setVisible(m_hasCurrent && !m_currentIsEpisode &&
                               m_offlineIds.contains(m_current.id));

    // Lyrics page: follow the playing track and keep the synced line highlighted.
    if (m_stack->currentIndex() == 4) {
        if (m_lyricsFollowsPlayback && m_hasCurrent &&
            m_current.id != m_lyricsRequestedId)
            loadLyrics(m_current.id,
                       m_current.name + QStringLiteral("   ·   ") + m_current.artistLine);
        updateLyricsHighlight(pos);
    }

    const int f = static_cast<int>(p[0]);
    if (f != m_lastFinished) {
        m_lastFinished = f;
        const int ni = nextIndexDeterministic();
        if (m_repeat == 2) {
            playCurrent(); // repeat-one
        } else if (autoTransitionEnabled() && ni >= 0 && DZState() == 2 /* Playing */) {
            // The engine already swapped to the preloaded next track gaplessly /
            // with a crossfade, so it is still playing. Advance the UI's queue
            // pointer WITHOUT a fresh DZPlayItem, refresh the now-playing surfaces,
            // and prime the track after this one.
            m_queueIndex = ni;
            m_current = m_queue[m_queueIndex];
            m_hasCurrent = true;
            m_currentIsEpisode = false;
            setNowPlaying(m_current);
            m_seek->setRange(0, static_cast<int>(qMax<qint64>(1, m_current.durationMs)));
            m_durLabel->setText(timeText(m_current.durationMs));
            preloadNext();
            refreshQueuePanel(); // advance the Up-Next highlight
        } else {
            next(); // no preload (or engine stopped) — start the next normally
        }
    }
}

// The format chip's menu: the stream as it plays ("MP3 · 320 kbps"), what its decoder found
// (with LIVE or a preview), and the quality setting in the same terms, as lines to read.
void MainWindow::fillFormatMenu(QMenu *menu)
{
    menu->clear();
    char *j = DZFormatDetailsJSON();
    if (!j)
        return;
    const QJsonObject o = QJsonDocument::fromJson(QByteArray(j)).object();
    DZFree(j);
    QStringList facts;
    if (!o.value("detail").toString().isEmpty())
        facts << o.value("detail").toString();
    if (o.value("preview").toBool())
        facts << tr("Preview");
    QAction *head = menu->addAction(o.value("label").toString());
    QFont bold = head->font();
    bold.setBold(true);
    head->setFont(bold);
    if (!facts.isEmpty())
        menu->addAction(facts.join(QStringLiteral(" · ")));
    if (!o.value("setting").toString().isEmpty())
        menu->addAction(tr("Quality: %1").arg(o.value("setting").toString()));
    for (QAction *a : menu->actions())
        a->setEnabled(false);
}

// ---- what every app offers beside the pages above ----------------------------------------------
// The account's own view reset, the offline session, Home's pins and last plays, the search
// history and kind filter, the favorite albums and artists, an own playlist's details and order,
// track details, episode marks, the queue as a playlist, "Don't recommend", download jobs, the
// music kept offline, what plays in another player, and names for icon-only buttons. Every DZ*
// call that may wait on the network runs on a worker.

// Another account, or none: nothing of the last one stays on screen.
void MainWindow::resetAccountView() {
    ++m_listGen;
    ++m_pageGen;
    ++m_searchGen;
    ++m_artGen;
    for (QTableWidget *t : {m_trackTable, m_searchTrackTable, m_bestTable, m_artistTopTable, m_chartsTrackTable, m_historyTable}) {
        if (t) {
            t->clearContents();
            t->setRowCount(0);
        }
    }
    for (QListWidget *l : {m_playlistGrid, m_searchResults, m_bestList, m_homeTracksRail, m_homePlaylistsRail, m_homeReleasesRail,
                           m_podcastGrid, m_episodeList, m_queueList, m_favGrid, m_monthsList}) {
        if (l)
            l->clear();
    }
    m_tableTracks.clear();
    m_listAll.clear();
    m_listAllTaken = false;
    m_searchTracks.clear();
    m_historyTracks.clear();
    m_historyAll.clear();
    m_playlists.clear();
    m_queue.clear();
    m_queueIndex = -1;
    m_current = Track();
    m_hasCurrent = false;
    m_currentIsEpisode = false;
    m_likedIds.clear();
    m_favKeys.clear();
    m_offlineIds.clear();
    m_heardEpisodes.clear();
    m_episodeOffsets.clear();
    m_pinnedJson.clear();
    m_startedJobs.clear();
    if (m_nowPlaying)
        m_nowPlaying->clear();
    if (m_cover)
        m_cover->setPixmap(placeholderPix(56));
    if (m_tracksHeader)
        m_tracksHeader->clear();
    if (m_homeMore)
        while (QLayoutItem *it = m_homeMore->layout()->takeAt(0)) {
            delete it->widget();
            delete it;
        }
    for (QFrame **banner : {&m_recapBanner, &m_monthBanner}) {
        if (*banner) {
            (*banner)->deleteLater();
            *banner = nullptr;
        }
    }
    if (m_elsewhereBar)
        m_elsewhereBar->hide();
    m_elsewhereId.clear();
    if (m_castLabel)
        m_castLabel->hide();
    setInboxCount(0);
    if (m_stack)
        m_stack->setCurrentIndex(0);
}

// Signed in on the music kept offline (no internet at sign-in): the app opens on it with a banner
// whose Retry signs in again; off, the banner goes.
void MainWindow::setOffline(bool on) {
    m_offline = on;
    if (on && !m_offlineBanner && m_centralLayout) {
        m_offlineBanner = new Glass;
        auto *h = new QHBoxLayout(m_offlineBanner);
        h->setContentsMargins(14, 8, 8, 8);
        auto *text = new QLabel(engineText("erroroffline") + QLatin1Char(' ') + tr("Only the music kept offline plays."));
        text->setWordWrap(true);
        h->addWidget(text, 1);
        auto *retry = new QPushButton(tr("Retry"));
        connect(retry, &QPushButton::clicked, this, [this] {
            DZSetOfflineMode(0);
            startLogin();
        });
        h->addWidget(retry);
        m_centralLayout->insertWidget(0, m_offlineBanner);
    }
    if (m_offlineBanner)
        m_offlineBanner->setVisible(on);
}

// ---- Home: the account's pins, what played last, the top albums ----

namespace {
// A card for an item of Home or the search history ({"type","id","title","subtitle","picture"}).
QListWidgetItem *itemCard(const QJsonObject &o, int size) {
    const QString sub = o.value("subtitle").toString();
    auto *it = new QListWidgetItem(QIcon(placeholderPix(size)),
                                   sub.isEmpty() ? o.value("title").toString() : o.value("title").toString() + "\n" + sub);
    it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
    it->setData(Qt::UserRole, o.value("type").toString());
    it->setData(Qt::UserRole + 1, o.value("id").toString());
    it->setData(Qt::UserRole + 2, o.value("picture").toString());
    return it;
}
QLabel *sectionTitle(const QString &text) {
    auto *l = new QLabel(text);
    setType(l, Type::Section);
    return l;
}
} // namespace

// An item card's type and id ("Album", "Artist", "Playlist", "Podcast", "Track") opened as a
// search result or a link would be.
void MainWindow::openItemCard(QListWidgetItem *it) {
    const QString type = it->data(Qt::UserRole).toString(), id = it->data(Qt::UserRole + 1).toString();
    if (id.isEmpty())
        return;
    if (type == QLatin1String("Album"))
        openAlbum(Album{id, QString(), QString(), QString()});
    else if (type == QLatin1String("Playlist"))
        openPlaylist(Playlist{id, QString(), QString(), QString(), 0});
    else if (type == QLatin1String("Artist"))
        openArtist(id);
    else if (type == QLatin1String("Podcast"))
        openPodcast(Podcast{id, it->text().section(QLatin1Char('\n'), 0, 0), QString(), QString(), 0});
    else if (type == QLatin1String("Track")) {
        Track t;
        t.id = id;
        t.name = it->text().section(QLatin1Char('\n'), 0, 0);
        t.artistLine = it->text().section(QLatin1Char('\n'), 1);
        t.artworkUrl = it->data(Qt::UserRole + 2).toString();
        playFrom({t}, 0);
    }
}

void MainWindow::fillHomeMore(const QJsonObject &pinned, const QJsonDocument &recent, const QJsonArray &topAlbums, int gen) {
    if (!m_homeMore)
        return;
    auto *v = static_cast<QVBoxLayout *>(m_homeMore->layout());
    while (QLayoutItem *it = v->takeAt(0)) {
        delete it->widget();
        delete it;
    }
    auto rail = [this, v, gen](const QString &title, const QVector<QJsonObject> &items) {
        if (items.isEmpty())
            return;
        v->addWidget(sectionTitle(title));
        QListWidget *r = makeRail(110);
        for (const QJsonObject &o : items) {
            QListWidgetItem *it = itemCard(o, 110);
            r->addItem(it);
            if (const QString pic = o.value("picture").toString(); !pic.isEmpty())
                fetchImage(pic, gen, QSize(110, 110), [it](const QImage &img) { it->setIcon(QIcon(QPixmap::fromImage(img))); });
        }
        connect(r, &QListWidget::itemActivated, this, &MainWindow::openItemCard);
        v->addWidget(r);
    };
    QVector<QJsonObject> pins;
    for (const QJsonValue &p : pinned.value("items").toArray())
        pins.push_back(p.toObject());
    rail(tr("Pinned"), pins);
    // What played last: each song once, newest first (episodes replay from their show).
    QVector<QJsonObject> last;
    QSet<QString> seen;
    for (const QJsonValue &e : recent.array()) {
        const QJsonObject o = e.toObject();
        const QString id = o.value("trackId").toString();
        if (o.value("kind").toString() != QLatin1String("track") && !o.value("kind").toString().isEmpty())
            continue;
        if (id.isEmpty() || seen.contains(id) || last.size() >= 12)
            continue;
        seen.insert(id);
        last.push_back(QJsonObject{{"type", "Track"}, {"id", id}, {"title", o.value("title")}, {"subtitle", o.value("artist")},
                                   {"picture", o.value("artworkUrl")}});
    }
    rail(tr("Recently played"), last);
    QVector<QJsonObject> albums;
    for (const QJsonValue &a : topAlbums) {
        const Album al = parseAlbum(a.toObject());
        albums.push_back(QJsonObject{{"type", "Album"}, {"id", al.id}, {"title", al.name}, {"subtitle", al.artistLine},
                                     {"picture", al.artworkUrl}});
    }
    rail(tr("Top albums"), albums);
}

// ---- pins: what the account pinned to Home, as last read ----

bool MainWindow::isPinned(const QString &type, const QString &id) const {
    if (id.isEmpty())
        return false;
    for (const QJsonValue &v : QJsonDocument::fromJson(m_pinnedJson).object().value("items").toArray())
        if (v[QStringLiteral("type")].toString() == type && v[QStringLiteral("id")].toString() == id)
            return true;
    return false;
}

void MainWindow::refreshPinned() {
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self] {
        const QByteArray j = takeJson(DZPinnedJSON());
        QMetaObject::invokeMethod(qApp, [self, j] {
            if (self && j.startsWith('{'))
                self->m_pinnedJson = j;
        }, Qt::QueuedConnection);
    });
}

void MainWindow::togglePin(const QString &type, const QString &id) {
    if (id.isEmpty())
        return;
    const bool on = !isPinned(type, id);
    const QByteArray tb = type.toUtf8(), ib = id.toUtf8();
    QThreadPool::globalInstance()->start([this, tb, ib, on] {
        const int r = DZSetPinned(cstr(tb), cstr(ib), on ? 1 : 0);
        QMetaObject::invokeMethod(this, [this, r] {
            if (r == 1)
                refreshPinned();
            else
                statusBar()->showMessage(r == 2 ? tr("Home holds no more pins") : tr("Try again later."), 4000);
        }, Qt::QueuedConnection);
    });
}

// ---- search: this device's queries, the account's picks, the kind filter ----

void MainWindow::recordPick(const QString &type, const QString &id) {
    if (id.isEmpty())
        return;
    QThreadPool::globalInstance()->start([tb = type.toUtf8(), ib = id.toUtf8()] { DZAddSearchHistory(cstr(tb), cstr(ib)); });
}

QWidget *MainWindow::buildSearchHistory() {
    m_searchHistoryBox = new QWidget;
    auto *v = new QVBoxLayout(m_searchHistoryBox);
    v->setContentsMargins(0, 8, 0, 0);
    m_queryTitle = sectionTitle(tr("Recent searches"));
    v->addWidget(m_queryTitle);
    m_queryList = new QListWidget;
    m_queryList->setMaximumHeight(260);
    m_queryList->setToolTip(tr("Delete removes a search from the list"));
    connect(m_queryList, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        m_searchEdit->setText(it->data(Qt::UserRole).toString());
        runSearch();
    });
    // Delete, or the row's menu: the query leaves the history.
    auto removeQuery = [this](QListWidgetItem *it) {
        if (!it)
            return;
        const QByteArray q = it->data(Qt::UserRole).toString().toUtf8();
        QThreadPool::globalInstance()->start([this, q] {
            const int ok = DZRemoveSearchQuery(cstr(q));
            QMetaObject::invokeMethod(this, [this, ok] {
                if (ok != 1)
                    statusBar()->showMessage(tr("Try again later."), 3000);
                showSearchHistory();
            }, Qt::QueuedConnection);
        });
    };
    auto *del = new QShortcut(QKeySequence::Delete, m_queryList, nullptr, nullptr, Qt::WidgetShortcut);
    connect(del, &QShortcut::activated, this, [this, removeQuery] { removeQuery(m_queryList->currentItem()); });
    m_queryList->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_queryList, &QWidget::customContextMenuRequested, this, [this, removeQuery](const QPoint &pos) {
        QListWidgetItem *it = m_queryList->itemAt(pos);
        if (!it)
            return;
        QMenu menu(this);
        QAction *search = menu.addAction(tr("Search"));
        QAction *remove = menu.addAction(tr("Remove from search history"));
        QAction *chosen = menu.exec(m_queryList->viewport()->mapToGlobal(pos));
        if (chosen == search)
            emit m_queryList->itemActivated(it);
        else if (chosen == remove)
            removeQuery(it);
    });
    v->addWidget(m_queryList);
    m_pickTitle = sectionTitle(tr("Recently picked"));
    v->addWidget(m_pickTitle);
    m_pickList = makeRail(90);
    connect(m_pickList, &QListWidget::itemActivated, this, &MainWindow::openItemCard);
    v->addWidget(m_pickList);
    auto *row = new QHBoxLayout;
    m_clearHistory = new QPushButton(tr("Clear recent searches"));
    connect(m_clearHistory, &QPushButton::clicked, this, [this] {
        QThreadPool::globalInstance()->start([this] {
            const int ok = DZClearSearchHistory();
            QMetaObject::invokeMethod(this, [this, ok] {
                if (ok != 1)
                    statusBar()->showMessage(tr("Try again later."), 3000);
                showSearchHistory();
            }, Qt::QueuedConnection);
        });
    });
    row->addWidget(m_clearHistory);
    row->addStretch(1);
    v->addLayout(row);
    m_historyEmpty = new QLabel(tr("Search Deezer"));
    m_historyEmpty->setEnabled(false);
    v->addWidget(m_historyEmpty);
    v->addStretch(1);
    return m_searchHistoryBox;
}

void MainWindow::showSearchHistory() {
    if (!m_searchHistoryBox)
        return;
    ++m_searchGen; // a search still on its way does not take the page back
    m_searchBody->setVisible(false);
    m_searchHistoryBox->setVisible(true);
    if (!m_loggedIn)
        return;
    const int gen = m_searchGen;
    QThreadPool::globalInstance()->start([this, gen] {
        const QByteArray q = takeJson(DZSearchQueriesJSON(10)), h = takeJson(DZSearchHistoryJSON(10));
        QMetaObject::invokeMethod(this, [this, q, h, gen] {
            if (gen != m_searchGen)
                return;
            m_queryList->clear();
            for (const QJsonValue &v : QJsonDocument::fromJson(q).array()) {
                const QString text = v[QStringLiteral("q")].toString();
                auto *it = new QListWidgetItem(symbol(QStringLiteral("search")), text);
                it->setData(Qt::UserRole, text);
                m_queryList->addItem(it);
            }
            m_pickList->clear();
            const int art = ++m_artGen;
            for (const QJsonValue &v : QJsonDocument::fromJson(h).object().value("items").toArray()) {
                QListWidgetItem *it = itemCard(v.toObject(), 90);
                m_pickList->addItem(it);
                if (const QString pic = v[QStringLiteral("picture")].toString(); !pic.isEmpty())
                    fetchImage(pic, art, QSize(90, 90), [it](const QImage &img) { it->setIcon(QIcon(QPixmap::fromImage(img))); });
            }
            const bool queries = m_queryList->count() > 0, picks = m_pickList->count() > 0;
            m_queryTitle->setVisible(queries);
            m_queryList->setVisible(queries);
            m_pickTitle->setVisible(picks);
            m_pickList->setVisible(picks);
            m_clearHistory->setVisible(queries || picks);
            m_historyEmpty->setVisible(!queries && !picks);
        }, Qt::QueuedConnection);
    });
}

// The results through the kind chosen: All, Songs, Albums, Artists, Playlists, Stations.
void MainWindow::applySearchFilter() {
    const int k = m_searchKind ? m_searchKind->currentIndex() : 0;
    const bool songs = k == 0 || k == 1;
    m_searchTracksLabel->setVisible(songs);
    m_searchTrackTable->setVisible(songs);
    // the grid's kinds: 0 album, 1 playlist, 2 artist, 3 station
    static const int gridKind[] = {-1, -2, 0, 2, 1, 3};
    const int want = gridKind[qBound(0, k, 5)];
    int shown = 0;
    for (int i = 0; i < m_searchResults->count(); ++i) {
        QListWidgetItem *it = m_searchResults->item(i);
        const bool show = want == -1 || it->data(Qt::UserRole).toInt() == want;
        it->setHidden(!show);
        shown += show ? 1 : 0;
    }
    const bool grid = k != 1 && shown > 0;
    m_searchResultsLabel->setVisible(grid);
    m_searchResults->setVisible(grid);
    if (k != 0) { // the top result belongs to All
        m_bestLabel->setVisible(false);
        m_bestTable->setVisible(false);
        m_bestList->setVisible(false);
    } else {
        m_bestTable->setVisible(m_bestIndex >= 0);
        m_bestList->setVisible(m_bestList->count() > 0);
        m_bestLabel->setVisible(m_bestIndex >= 0 || m_bestList->count() > 0);
    }
    if (!m_searchEdit->text().trimmed().isEmpty() && ((songs && m_searchTracks.isEmpty() && k == 1) || (k > 1 && shown == 0)))
        statusBar()->showMessage(tr("No results"), 3000);
}

// ---- the favorite albums and artists: a grid with its filter and kept sort ----

QWidget *MainWindow::buildFavoritesPage() {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    m_favTitle = new QLabel;
    setType(m_favTitle, Type::Page);
    v->addWidget(m_favTitle);
    auto *arrange = new QHBoxLayout;
    m_favFilter = new QLineEdit;
    m_favFilter->setPlaceholderText(tr("Search in this list"));
    m_favFilter->setClearButtonEnabled(true);
    m_favSort = new QComboBox;
    m_favSort->setToolTip(tr("Sort"));
    m_favSort->setAccessibleName(tr("Sort"));
    arrange->addWidget(m_favFilter, 1);
    arrange->addWidget(m_favSort);
    v->addLayout(arrange);
    auto *pause = new QTimer(this);
    pause->setSingleShot(true);
    pause->setInterval(250);
    connect(pause, &QTimer::timeout, this, &MainWindow::filterFavoriteList);
    connect(m_favFilter, &QLineEdit::textChanged, pause, qOverload<>(&QTimer::start));
    connect(m_favSort, &QComboBox::currentIndexChanged, this, [this] {
        if (m_favLoading)
            return;
        const QByteArray list = m_favKind == QLatin1String("album") ? "albums" : "artists";
        const QByteArray sort = m_favSort->currentData().toString().toUtf8();
        DZSetListSort(cstr(list), cstr(sort)); // kept for the next time, on every host
        filterFavoriteList();
    });
    m_favGrid = new QListWidget;
    m_favGrid->setViewMode(QListView::IconMode);
    m_favGrid->setIconSize(QSize(110, 110));
    m_favGrid->setGridSize(QSize(150, 180));
    m_favGrid->setResizeMode(QListView::Adjust);
    m_favGrid->setMovement(QListView::Static);
    m_favGrid->setWordWrap(true);
    connect(m_favGrid, &QListWidget::itemActivated, this, [this](QListWidgetItem *it) {
        const int i = it->data(Qt::UserRole).toInt();
        if (m_favKind == QLatin1String("album") && i < m_favAlbums.size())
            openAlbum(m_favAlbums[i]);
        else if (m_favKind == QLatin1String("artist") && i < m_favArtists.size())
            openArtist(m_favArtists[i].id);
    });
    m_favGrid->setContextMenuPolicy(Qt::CustomContextMenu);
    connect(m_favGrid, &QWidget::customContextMenuRequested, this, [this](const QPoint &pos) {
        QListWidgetItem *it = m_favGrid->itemAt(pos);
        if (!it)
            return;
        const int i = it->data(Qt::UserRole).toInt();
        const QPoint at = m_favGrid->viewport()->mapToGlobal(pos);
        if (m_favKind == QLatin1String("album") && i < m_favAlbums.size())
            itemMenu(QStringLiteral("album"), m_favAlbums[i].id, m_favAlbums[i].name, QString(), at);
        else if (m_favKind == QLatin1String("artist") && i < m_favArtists.size())
            itemMenu(QStringLiteral("artist"), m_favArtists[i].id, m_favArtists[i].name, QString(), at);
    });
    v->addWidget(m_favGrid, 1);
    return w;
}

void MainWindow::loadFavoriteList(const QString &kind) {
    m_favKind = kind;
    const bool albums = kind == QLatin1String("album");
    m_favTitle->setText(albums ? tr("Albums") : tr("Artists"));
    m_favLoading = true;
    {
        const QSignalBlocker quiet(m_favFilter);
        m_favFilter->clear();
    }
    m_favSort->clear();
    m_favSort->addItem(tr("Recently added"), QString());
    m_favSort->addItem(tr("Title A–Z"), QStringLiteral("title"));
    if (albums)
        m_favSort->addItem(tr("Artist A–Z"), QStringLiteral("artist"));
    const QByteArray list = albums ? "albums" : "artists";
    const int kept = m_favSort->findData(QString::fromUtf8(takeJson(DZListSort(cstr(list)))));
    m_favSort->setCurrentIndex(kept < 0 ? 0 : kept);
    m_favLoading = false;
    m_favGrid->clear();
    m_favGrid->addItem(new QListWidgetItem(tr("Loading…")));
    const int page = m_pageGen;
    const QByteArray kb = kind.toUtf8();
    QThreadPool::globalInstance()->start([this, kb, page] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZLibraryJSON(cstr(kb)))).object();
        QMetaObject::invokeMethod(this, [this, o, page] {
            if (page != m_pageGen)
                return;
            m_favAlbums.clear();
            m_favArtists.clear();
            for (const QJsonValue &v : o.value("albums").toArray())
                m_favAlbums.push_back(parseAlbum(v.toObject()));
            for (const QJsonValue &v : o.value("artists").toArray())
                m_favArtists.push_back(parseArtistInfo(v.toObject()));
            if (o.contains("error"))
                statusBar()->showMessage(tr("Try again later."), 4000);
            filterFavoriteList();
        }, Qt::QueuedConnection);
    });
}

// The grid through the filter (the engine's matching, across scripts) and the sort.
void MainWindow::filterFavoriteList() {
    const bool albums = m_favKind == QLatin1String("album");
    QJsonArray texts;
    QVector<int> order;
    const int n = albums ? m_favAlbums.size() : m_favArtists.size();
    for (int i = 0; i < n; ++i)
        texts.append(albums ? m_favAlbums[i].name + QLatin1Char(' ') + m_favAlbums[i].artistLine : m_favArtists[i].name);
    const QString typed = m_favFilter->text().trimmed();
    if (typed.isEmpty()) {
        for (int i = 0; i < n; ++i)
            order.push_back(i);
    } else {
        const QByteArray q = typed.toUtf8(), tj = QJsonDocument(texts).toJson(QJsonDocument::Compact);
        for (const QJsonValue &v : QJsonDocument::fromJson(takeJson(DZFilterTextsJSON(cstr(q), cstr(tj)))).array())
            order.push_back(v.toInt());
    }
    const QString sort = m_favSort->currentData().toString();
    if (!sort.isEmpty()) {
        const QCollator coll;
        std::stable_sort(order.begin(), order.end(), [&](int a, int b) {
            const QString x = sort == QLatin1String("artist") ? m_favAlbums[a].artistLine
                            : albums ? m_favAlbums[a].name : m_favArtists[a].name;
            const QString y = sort == QLatin1String("artist") ? m_favAlbums[b].artistLine
                            : albums ? m_favAlbums[b].name : m_favArtists[b].name;
            return coll.compare(x, y) < 0;
        });
    }
    const int gen = ++m_artGen;
    m_favGrid->clear();
    for (int i : std::as_const(order)) {
        if (i < 0 || i >= n)
            continue;
        const QString text = albums ? m_favAlbums[i].name + "\n" + m_favAlbums[i].artistLine : m_favArtists[i].name;
        const QString art = albums ? m_favAlbums[i].artworkUrl : m_favArtists[i].artworkUrl;
        auto *it = new QListWidgetItem(QIcon(placeholderPix(110)), text);
        it->setTextAlignment(Qt::AlignHCenter | Qt::AlignTop);
        it->setData(Qt::UserRole, i);
        m_favGrid->addItem(it);
        if (!art.isEmpty())
            fetchImage(art, gen, QSize(110, 110), [it](const QImage &img) { it->setIcon(QIcon(QPixmap::fromImage(img))); });
    }
    if (m_favGrid->count() == 0)
        m_favGrid->addItem(new QListWidgetItem(typed.isEmpty() ? tr("Nothing saved yet") : tr("Nothing matches \"%1\".").arg(typed)));
}

// The Podcasts page before a search: the account's favorite podcasts.
void MainWindow::loadFavoritePodcasts() {
    if (!m_loggedIn)
        return;
    const int open = ++m_podcastGen;
    QThreadPool::globalInstance()->start([this, open] {
        const QByteArray kind("podcasts");
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZLibraryJSON(cstr(kind)))).object();
        QMetaObject::invokeMethod(this, [this, o, open] {
            if (open == m_podcastGen && m_podcastSearchEdit->text().trimmed().isEmpty())
                showPodcasts(o);
        }, Qt::QueuedConnection);
    });
}

// ---- an own playlist: its details, its order ----

void MainWindow::editPlaylistDetails(const Playlist &p) {
    auto *dlg = new QDialog(this);
    dlg->setAttribute(Qt::WA_DeleteOnClose);
    dlg->setWindowTitle(tr("Edit details"));
    auto *form = new QFormLayout(dlg);
    auto *title = new QLineEdit(p.name);
    auto *desc = new QLineEdit;
    auto *priv = new QCheckBox(tr("Private"));
    auto *collab = new QCheckBox(tr("Collaborative"));
    form->addRow(tr("Name"), title);
    form->addRow(tr("Description"), desc);
    form->addRow(QString(), priv);
    form->addRow(QString(), collab);
    auto *bb = new QDialogButtonBox(QDialogButtonBox::Save | QDialogButtonBox::Cancel);
    form->addRow(bb);
    connect(bb, &QDialogButtonBox::rejected, dlg, &QDialog::reject);
    const QString id = p.id;
    connect(bb, &QDialogButtonBox::accepted, dlg, [this, dlg, title, desc, priv, collab, id] {
        const QByteArray change = QJsonDocument(QJsonObject{{"title", title->text().trimmed()}, {"description", desc->text()},
                                                            {"isPrivate", priv->isChecked()}, {"isCollaborative", collab->isChecked()}})
                                      .toJson(QJsonDocument::Compact);
        const QByteArray ib = id.toUtf8();
        QThreadPool::globalInstance()->start([this, ib, change] {
            const int ok = DZUpdatePlaylist(cstr(ib), cstr(change));
            QMetaObject::invokeMethod(this, [this, ok] {
                if (ok == 1)
                    loadPlaylists();
                else
                    statusBar()->showMessage(tr("Try again later."), 4000);
            }, Qt::QueuedConnection);
        });
        dlg->accept();
    });
    // the details as Deezer keeps them, filled in once they arrive
    QPointer<QDialog> dp(dlg);
    QThreadPool::globalInstance()->start([dp, title, desc, priv, collab, ib = id.toUtf8()] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZPlaylistDetailsJSON(cstr(ib)))).object();
        QMetaObject::invokeMethod(qApp, [dp, title, desc, priv, collab, o] {
            if (!dp || o.contains("error"))
                return;
            title->setText(o.value("title").toString(title->text()));
            desc->setText(o.value("description").toString());
            priv->setChecked(o.value("isPrivate").toBool());
            collab->setChecked(o.value("isCollaborative").toBool());
        }, Qt::QueuedConnection);
    });
    dlg->show();
}

// One place up (by -1) or down: the whole order with the row and its neighbor swapped.
void MainWindow::moveInPlaylist(int row, int by) {
    const int to = row + by;
    if (m_currentPlaylistId.isEmpty() || row < 0 || to < 0 || row >= m_tableTracks.size() || to >= m_tableTracks.size())
        return;
    QVector<Track> order = m_tableTracks;
    order.swapItemsAt(row, to);
    QJsonArray ids;
    for (const Track &t : std::as_const(order))
        ids.append(t.id);
    const QByteArray pid = m_currentPlaylistId.toUtf8(), js = QJsonDocument(ids).toJson(QJsonDocument::Compact);
    const QString plid = m_currentPlaylistId;
    QThreadPool::globalInstance()->start([this, pid, js, plid, order, to] {
        const int ok = DZReorderPlaylist(cstr(pid), cstr(js));
        QMetaObject::invokeMethod(this, [this, ok, plid, order, to] {
            if (ok != 1) {
                statusBar()->showMessage(tr("Try again later."), 4000);
                return;
            }
            if (m_currentPlaylistId != plid)
                return;
            adoptList(order);
            m_trackTable->selectRow(to);
        }, Qt::QueuedConnection);
    });
}

// ---- track details: what the other apps' Track page lists ----

void MainWindow::showTrackDetails(const QString &id) {
    auto *dlg = new QDialog(this);
    dlg->setAttribute(Qt::WA_DeleteOnClose);
    dlg->setWindowTitle(tr("Track details"));
    dlg->setMinimumWidth(420);
    auto *form = new QFormLayout(dlg);
    auto *loading = new QLabel(tr("Loading…"));
    form->addRow(loading);
    QPointer<QDialog> dp(dlg);
    QThreadPool::globalInstance()->start([dp, form, loading, ib = id.toUtf8()] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZTrackInfoJSON(cstr(ib)))).object();
        QMetaObject::invokeMethod(qApp, [dp, form, loading, o] {
            if (!dp)
                return;
            form->removeRow(loading);
            auto row = [form](const QString &label, const QString &value) {
                if (value.isEmpty() || value == QLatin1String("0"))
                    return;
                auto *l = new QLabel(value);
                l->setWordWrap(true);
                l->setTextInteractionFlags(Qt::TextSelectableByMouse);
                form->addRow(label, l);
            };
            auto mw = [](const char *s) { return QCoreApplication::translate("MainWindow", s); };
            if (!o.contains("id")) {
                form->addRow(new QLabel(mw("Try again later.")));
                return;
            }
            dp->setWindowTitle(o.value("title").toString());
            QStringList artists;
            for (const QJsonValue &a : o.value("artists").toArray())
                artists << a[QStringLiteral("name")].toString();
            row(mw("Artist"), artists.join(QStringLiteral(", ")));
            row(mw("Album"), o.value("album")[QStringLiteral("title")].toString());
            row(mw("Released"), o.value("releaseDate").toString());
            row(mw("Track"), QString::number(o.value("trackNumber").toInt()));
            if (const qint64 ms = qint64(o.value("durationMs").toDouble()); ms > 0)
                row(mw("Duration"), timeText(ms));
            if (const double bpm = o.value("bpm").toDouble(); bpm > 0)
                row(QStringLiteral("BPM"), QString::number(qRound(bpm)));
            row(QStringLiteral("ISRC"), o.value("isrc").toString());
            row(mw("Copyright"), o.value("copyright").toString());
            // The engine's lines: the loudness and what ReplayGain does to it, the player's volume.
            for (const char *key : {"loudnessLine", "volumeLine"}) {
                if (const QString line = o.value(QLatin1String(key)).toString(); !line.isEmpty()) {
                    auto *l = new QLabel(line);
                    l->setWordWrap(true);
                    l->setTextInteractionFlags(Qt::TextSelectableByMouse);
                    form->addRow(l);
                }
            }
            for (const QJsonValue &c : o.value("contributors").toArray()) {
                const QString role = c[QStringLiteral("roleKey")].toString();
                QStringList names;
                for (const QJsonValue &n : c[QStringLiteral("names")].toArray())
                    names << n.toString();
                row(role == QLatin1String("author") ? mw("Author") : role == QLatin1String("composer") ? mw("Composer") : mw("Other contributors"),
                    names.join(QStringLiteral(", ")));
            }
        }, Qt::QueuedConnection);
    });
    dlg->show();
}

// ---- episodes: the account's marks (played, where it was left) ----

void MainWindow::readEpisodeMarks(const QJsonObject &marks) {
    if (marks.contains("error"))
        return;
    m_heardEpisodes.clear();
    m_episodeOffsets.clear();
    for (auto it = marks.constBegin(); it != marks.constEnd(); ++it) {
        const QJsonObject m = it.value().toObject();
        if (m.value("heard").toBool())
            m_heardEpisodes.insert(it.key());
        else if (m.value("offset").toInt() > 0)
            m_episodeOffsets.insert(it.key(), m.value("offset").toInt());
    }
}

void MainWindow::markEpisodePlayed(const QString &id, bool played) {
    if (played)
        m_heardEpisodes.insert(id);
    else
        m_heardEpisodes.remove(id);
    const QByteArray ib = id.toUtf8();
    QThreadPool::globalInstance()->start([this, ib, id, played] {
        const int ok = DZMarkEpisodePlayed(cstr(ib), played ? 1 : 0);
        QMetaObject::invokeMethod(this, [this, ok, id, played] {
            if (ok == 1)
                return;
            if (played) // Deezer refused: the mark goes back
                m_heardEpisodes.remove(id);
            else
                m_heardEpisodes.insert(id);
            statusBar()->showMessage(tr("Try again later."), 4000);
        }, Qt::QueuedConnection);
    });
}

// ---- the queue as a playlist, Don't recommend ----

void MainWindow::saveQueueAsPlaylist() {
    QJsonArray ids;
    for (const Track &t : std::as_const(m_queue))
        if (!t.isEpisode && !t.isLive && !t.id.isEmpty())
            ids.append(t.id);
    if (ids.isEmpty()) {
        statusBar()->showMessage(tr("No playable tracks"), 3000);
        return;
    }
    bool ok = false;
    const QString name = QInputDialog::getText(this, tr("Save as playlist"), tr("Playlist name:"), QLineEdit::Normal,
                                               QString(), &ok).trimmed();
    if (!ok || name.isEmpty())
        return;
    const QByteArray nb = name.toUtf8(), js = QJsonDocument(ids).toJson(QJsonDocument::Compact);
    QThreadPool::globalInstance()->start([this, nb, js, name] {
        const QString pid = QJsonDocument::fromJson(takeJson(DZCreatePlaylist(cstr(nb), cstr(js)))).object().value("id").toString();
        QMetaObject::invokeMethod(this, [this, pid, name] {
            statusBar()->showMessage(pid.isEmpty() ? tr("Couldn't create playlist") : tr("Saved as %1").arg(name), 4000);
            if (!pid.isEmpty())
                loadPlaylists();
        }, Qt::QueuedConnection);
    });
}

void MainWindow::banItem(const QString &kind, const QString &id) {
    if (id.isEmpty())
        return;
    QThreadPool::globalInstance()->start([this, kb = kind.toUtf8(), ib = id.toUtf8(), track = kind == QLatin1String("track")] {
        const int ok = DZSetRecommendationBan(cstr(kb), cstr(ib), 1);
        QMetaObject::invokeMethod(this, [this, ok, track] {
            statusBar()->showMessage(ok != 1 ? tr("Try again later.")
                                     : track ? tr("Got it. We won't recommend this track again")
                                             : tr("Got it. We won't recommend this artist again"),
                                     4000);
        }, Qt::QueuedConnection);
    });
}

// ---- downloads: engine jobs with their progress and Cancel ----

void MainWindow::startDownload(const QString &kind, const QString &id, const QString &title) {
    if (!m_loggedIn || id.isEmpty())
        return;
    if (!m_premium) {
        statusBar()->showMessage(tr("Downloads require a paid Deezer plan"), 4000);
        return;
    }
    QThreadPool::globalInstance()->start([this, kb = kind.toUtf8(), ib = id.toUtf8(), tb = title.toUtf8(), title] {
        const qint64 job = DZDownloadStart(cstr(kb), cstr(ib), cstr(tb));
        QMetaObject::invokeMethod(this, [this, job, title] {
            if (job <= 0) {
                statusBar()->showMessage(tr("Download failed"), 4000);
                return;
            }
            m_startedJobs.insert(job);
            statusBar()->showMessage(title.isEmpty() ? tr("Downloading…") : tr("Downloading “%1”…").arg(title), 4000);
        }, Qt::QueuedConnection);
    });
}

namespace {
// What a finished job did: its title downloaded, the counts when some failed, or why not.
QString jobOutcome(const QJsonObject &j) {
    auto mw = [](const char *s) { return QCoreApplication::translate("MainWindow", s); };
    const QString state = j.value("state").toString(), err = j.value("error").toString();
    const int saved = j.value("saved").toInt(), failed = j.value("failed").toInt();
    if (state == QLatin1String("canceled"))
        return mw("Canceled");
    if (state == QLatin1String("failed") || (saved == 0 && failed > 0))
        return err.isEmpty() ? mw("Download failed") : err;
    if (failed == 0)
        return mw("Downloaded %1").arg(j.value("title").toString());
    return mw("Downloaded: %1, failed: %2").arg(saved).arg(failed);
}
} // namespace

void MainWindow::followDownloads(qint64 version) {
    if (version == m_downloadsVersion)
        return;
    m_downloadsVersion = version;
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self] {
        const QJsonArray jobs = QJsonDocument::fromJson(takeJson(DZDownloadJobsJSON())).array();
        QMetaObject::invokeMethod(qApp, [self, jobs] {
            if (!self)
                return;
            for (const QJsonValue &v : jobs) {
                const QJsonObject j = v.toObject();
                const QString state = j.value("state").toString();
                const bool active = state == QLatin1String("queued") || state == QLatin1String("running");
                const qint64 id = qint64(j.value("id").toDouble());
                if (!active && self->m_startedJobs.remove(id) && state != QLatin1String("canceled"))
                    self->statusBar()->showMessage(jobOutcome(j), 6000);
            }
            self->launcherProgress(jobs);
            self->renderJobs(jobs);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::renderJobs(const QJsonArray &jobs) {
    if (!m_jobsList)
        return;
    m_jobsList->clear();
    for (const QJsonValue &v : jobs) {
        const QJsonObject j = v.toObject();
        const QString state = j.value("state").toString();
        const bool active = state == QLatin1String("queued") || state == QLatin1String("running");
        const int done = j.value("done").toInt(), total = j.value("total").toInt();
        auto *item = new QListWidgetItem(m_jobsList);
        auto *row = new QWidget;
        auto *h = new QHBoxLayout(row);
        h->setContentsMargins(6, 4, 6, 4);
        auto *text = new QLabel(QStringLiteral("<b>%1</b><br>%2").arg(j.value("title").toString().toHtmlEscaped(),
            (active ? (total > 0 ? tr("%1 of %2").arg(done).arg(total) : tr("Waiting…")) : jobOutcome(j)).toHtmlEscaped()));
        h->addWidget(text, 1);
        if (active) {
            if (total > 0) {
                auto *bar = new QProgressBar;
                bar->setRange(0, total);
                bar->setValue(done);
                bar->setMaximumWidth(120);
                h->addWidget(bar);
            }
            auto *cancel = new QPushButton(tr("Cancel"));
            const qint64 id = qint64(j.value("id").toDouble());
            connect(cancel, &QPushButton::clicked, this, [cancel, id] {
                cancel->setEnabled(false);
                QThreadPool::globalInstance()->start([id] { DZDownloadCancel(id); });
            });
            h->addWidget(cancel);
        }
        item->setSizeHint(row->sizeHint());
        m_jobsList->setItemWidget(item, row);
    }
    if (jobs.isEmpty())
        m_jobsList->addItem(tr("Nothing downloaded yet"));
}

void MainWindow::openDownloads(QWidget *parent) {
    auto *dlg = new QDialog(parent ? parent : this);
    dlg->setAttribute(Qt::WA_DeleteOnClose);
    dlg->setWindowTitle(tr("Downloads"));
    dlg->resize(480, 420);
    auto *v = new QVBoxLayout(dlg);
    m_jobsList = new QListWidget;
    v->addWidget(m_jobsList);
    connect(dlg, &QObject::destroyed, this, [this] { m_jobsList = nullptr; });
    m_downloadsVersion = -2; // read now, then each time the version moves
    followDownloads(-1);
    dlg->show();
}

// ---- the music kept offline ----

void MainWindow::keepOffline(const QString &kind, const QString &id, const QString &name) {
    if (!m_premium) {
        statusBar()->showMessage(tr("Downloads require a paid Deezer plan"), 4000);
        return;
    }
    QThreadPool::globalInstance()->start([this, kb = kind.toUtf8(), ib = id.toUtf8(), name] {
        const QString err = QJsonDocument::fromJson(takeJson(DZPinOffline(cstr(kb), cstr(ib)))).object().value("error").toString();
        QMetaObject::invokeMethod(this, [this, err, name] {
            statusBar()->showMessage(err.isEmpty() ? tr("Saving “%1” for offline…").arg(name) : err, 5000);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::openOfflineMusic(QWidget *parent) {
    auto *dlg = new QDialog(parent ? parent : this);
    dlg->setAttribute(Qt::WA_DeleteOnClose);
    dlg->setWindowTitle(tr("Offline music"));
    dlg->resize(500, 460);
    auto *v = new QVBoxLayout(dlg);
    m_offlineList = new QListWidget;
    v->addWidget(m_offlineList);
    connect(dlg, &QObject::destroyed, this, [this] { m_offlineList = nullptr; });
    auto *timer = new QTimer(dlg); // the fetches' progress while the window is open
    timer->setInterval(2000);
    connect(timer, &QTimer::timeout, this, &MainWindow::refreshOfflineMusic);
    refreshOfflineMusic();
    timer->start();
    dlg->show();
}

// The pins with how much is fetched (or why not) and Remove, read off the GUI thread.
void MainWindow::refreshOfflineMusic() {
    if (!m_offlineList)
        return;
    QPointer<MainWindow> self(this);
    QThreadPool::globalInstance()->start([self] {
        const QJsonObject pins = QJsonDocument::fromJson(takeJson(DZOfflineCollectionsJSON())).object();
        const QJsonObject prog = QJsonDocument::fromJson(takeJson(DZOfflineProgressJSON())).object();
        QMetaObject::invokeMethod(qApp, [self, pins, prog] {
            if (self)
                self->renderOfflineMusic(pins, prog);
        }, Qt::QueuedConnection);
    });
}

void MainWindow::renderOfflineMusic(const QJsonObject &pins, const QJsonObject &prog) {
    QListWidget *lp = m_offlineList;
    if (!lp)
        return;
    const int keep = lp->verticalScrollBar()->value();
    lp->clear();
    const QJsonArray cols = pins.value("collections").toArray(), jobs = prog.value("jobs").toArray();
    for (const QJsonValue &cv : cols) {
        const QJsonObject c = cv.toObject();
        const QString kind = c.value("kind").toString(), id = c.value("id").toString();
        const int total = c.value("trackCount").toInt(), fetched = c.value("fetched").toInt();
        QString why;
        for (const QJsonValue &jv : jobs)
            if (jv[QStringLiteral("kind")].toString() == kind && jv[QStringLiteral("id")].toString() == id)
                why = jv[QStringLiteral("error")].toString();
        auto *item = new QListWidgetItem(lp);
        auto *row = new QWidget;
        auto *h = new QHBoxLayout(row);
        h->setContentsMargins(6, 4, 6, 4);
        const QString title = kind == QLatin1String("track") ? tr("Tracks") : c.value("title").toString();
        QString sub = !why.isEmpty() ? why
                    : total > 0 && fetched < total ? tr("%1 of %2").arg(fetched).arg(total)
                                                   : tr("%n track(s)", "", total);
        if (const qint64 bytes = qint64(c.value("bytes").toDouble()); why.isEmpty() && bytes > 0)
            sub += QStringLiteral(" · ") + QLocale().formattedDataSize(bytes, 1, QLocale::DataSizeSIFormat);
        h->addWidget(new QLabel(QStringLiteral("<b>%1</b><br>%2").arg(title.toHtmlEscaped(), sub.toHtmlEscaped())), 1);
        if (why.isEmpty() && total > 0 && fetched < total) {
            auto *bar = new QProgressBar;
            bar->setRange(0, total);
            bar->setValue(fetched);
            bar->setMaximumWidth(120);
            h->addWidget(bar);
        }
        auto *rm = new QPushButton(tr("Remove from offline"));
        connect(rm, &QPushButton::clicked, this, [this, rm, kind, id] {
            rm->setEnabled(false);
            QThreadPool::globalInstance()->start([this, kb = kind.toUtf8(), ib = id.toUtf8()] {
                const QString err = QJsonDocument::fromJson(takeJson(DZUnpinOffline(cstr(kb), cstr(ib)))).object().value("error").toString();
                QMetaObject::invokeMethod(this, [this, err] {
                    if (!err.isEmpty())
                        statusBar()->showMessage(err, 5000);
                    seedFavorites(); // the offline marks
                    refreshOfflineMusic();
                }, Qt::QueuedConnection);
            });
        });
        h->addWidget(rm);
        item->setSizeHint(row->sizeHint());
        lp->setItemWidget(item, row);
    }
    if (cols.isEmpty()) {
        auto *none = new QListWidgetItem(tr("Albums, playlists and tracks you make available offline appear here."));
        none->setFlags(Qt::NoItemFlags);
        lp->addItem(none);
    }
    lp->verticalScrollBar()->setValue(keep);
}

// ---- what plays in another player of the account, and Play here ----

void MainWindow::updateElsewhere(int state) {
    const QJsonObject o = QJsonDocument::fromJson(takeJson(DZElsewhereJSON())).object();
    const bool here = state == 1 || state == 2 || m_pollRouted;
    const bool there = o.value("untilMs").toDouble() > 0 && !here;
    const QJsonObject t = o.value("track").toObject();
    if (!there) {
        if (m_elsewhereBar)
            m_elsewhereBar->hide();
        m_elsewhereId.clear();
        return;
    }
    if (!m_elsewhereBar && m_centralLayout) {
        m_elsewhereBar = new Glass;
        auto *h = new QHBoxLayout(m_elsewhereBar);
        h->setContentsMargins(14, 6, 8, 6);
        m_elsewhereText = new QLabel;
        m_elsewhereText->setWordWrap(true);
        h->addWidget(m_elsewhereText, 1);
        m_playHere = new QPushButton(tr("Play here"));
        connect(m_playHere, &QPushButton::clicked, this, &MainWindow::takeOver);
        h->addWidget(m_playHere);
        m_centralLayout->insertWidget(m_centralLayout->count() - 1, m_elsewhereBar); // over the transport
    }
    if (!m_elsewhereBar)
        return;
    m_elsewhereId = t.value("id").toString();
    const QString name = t.value("name").toString();
    m_elsewhereText->setText(name.isEmpty() ? tr("Playing in another player")
                                            : tr("Playing in another player") + QStringLiteral(" — ") + name);
    m_playHere->setVisible(!m_elsewhereId.isEmpty());
    m_elsewhereBar->show();
}

// Play here: the other player's queue where it stands (DZTakeOverJSON), else the track alone.
void MainWindow::takeOver() {
    const QString id = m_elsewhereId;
    if (id.isEmpty())
        return;
    m_elsewhereBar->hide();
    QThreadPool::globalInstance()->start([this, ib = id.toUtf8(), id] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZTakeOverJSON(cstr(ib)))).object();
        QMetaObject::invokeMethod(this, [this, o, id] {
            QVector<Track> tracks;
            for (const QJsonValue &v : o.value("tracks").toArray())
                tracks.push_back(parseTrack(v.toObject()));
            if (tracks.isEmpty()) {
                Track t;
                t.id = id;
                tracks.push_back(t);
            }
            const int at = qBound(0, o.value("index").toInt(), int(tracks.size()) - 1);
            playFrom(tracks, at);
            // where it stood there: sought once this play has started here (tick)
            m_pendingSeekMs = qint64(o.value("positionMs").toDouble());
            m_pendingSeekId = tracks[at].id;
        }, Qt::QueuedConnection);
    });
}

// ---- screen readers: an icon-only button says its tooltip ----

void MainWindow::nameIconButtons(QWidget *root) {
    const auto buttons = root->findChildren<QAbstractButton *>();
    for (QAbstractButton *b : buttons) {
        const QString text = b->text().trimmed();
        // no text, or a glyph alone (♥, ⚙, ✕): the tooltip is its name
        if (b->accessibleName().isEmpty() && !b->toolTip().isEmpty() && (text.isEmpty() || text.size() <= 2))
            b->setAccessibleName(b->toolTip());
    }
}
