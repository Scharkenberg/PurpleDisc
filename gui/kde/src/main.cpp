// Purple Disc (KDE) entry point. Qt6 Widgets follows the system Breeze QStyle on
// Plasma with zero effort, so the window looks native; only the accent widgets
// are restyled Deezer-purple (see MainWindow::buildTransport).
#include <QApplication>
#include <QFontDatabase>
#include <QIcon>
#include <QLibraryInfo>
#include <QLocale>
#include <QSettings>
#include <QStandardPaths>
#include <QStyleHints>
#include <QTranslator>

#include "mainwindow.h"

extern "C" {
#include "libdeezercore.h"
}

// Exported so the unified Linux launcher (gui/linux) can dlopen this backend as
// libpurpledisc-qt.so and call purpledisc_run; the standalone purpledisc-kde
// executable wraps it with a trivial main (standalone.cpp).
extern "C" __attribute__((visibility("default")))
int purpledisc_run(int argc, char **argv) {
    // The app hosts no web view: the sign-in and the story run in purpledisc-login, a process of
    // their own (loginhelper.cpp), which sets up QtWebEngine itself.
    QApplication app(argc, argv);
    QApplication::setApplicationName("PurpleDisc");
    QApplication::setApplicationDisplayName("Purple Disc");
    QApplication::setOrganizationName("PurpleDisc");
    QApplication::setDesktopFileName("dev.scharkenberg.PurpleDisc");

    // Inter, the UI font, embedded with its license (SIL OFL 1.1).
    const int inter = QFontDatabase::addApplicationFont(QStringLiteral(":/fonts/InterVariable.ttf"));
    if (const QStringList families = QFontDatabase::applicationFontFamilies(inter); !families.isEmpty()) {
        QFont font = QApplication::font();
        font.setFamily(families.first());
        QApplication::setFont(font);
    }

    // App/window icon: the embedded resource works for the single binary; fall
    // back to the installed theme icon if present.
    QApplication::setWindowIcon(appIcon());

    // Background playback: hiding the window to the tray must not quit the app.
    // Exit happens only on an explicit Quit (MainWindow::quitApp / closeEvent).
    QApplication::setQuitOnLastWindowClosed(false);

    // The language and theme chosen in Settings (settings.ini beside arl.txt), "" the system's.
    const QSettings ini(QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation) +
                            QStringLiteral("/purpledisc/settings.ini"),
                        QSettings::IniFormat);
    const QString lang = ini.value(QStringLiteral("app/language")).toString();
    if (!lang.isEmpty())
        QLocale::setDefault(QLocale(lang));
#if QT_VERSION >= QT_VERSION_CHECK(6, 8, 0)
    const QString theme = ini.value(QStringLiteral("app/theme")).toString();
    if (theme == QLatin1String("light"))
        QGuiApplication::styleHints()->setColorScheme(Qt::ColorScheme::Light);
    else if (theme == QLatin1String("dark"))
        QGuiApplication::styleHints()->setColorScheme(Qt::ColorScheme::Dark);
#endif

    // Localization: install the embedded catalog for the app's locale (RESOURCE_PREFIX /i18n,
    // filenames purpledisc_<lang>.qm). With no matching .qm the English source strings are used
    // unchanged, laid out left to right; a catalog in a right-to-left language mirrors the layout.
    auto *translator = new QTranslator(&app);
    bool rtl = false;
    if (translator->load(QLocale(), QStringLiteral("purpledisc"),
                         QStringLiteral("_"), QStringLiteral(":/i18n"))) {
        app.installTranslator(translator);
        rtl = QLocale(translator->language()).textDirection() == Qt::RightToLeft;
    }
    // The engine's own texts (the deck, refusals, settings lines) in the same language.
    {
        const QByteArray loc = QLocale().name().toUtf8();
        DZSetLanguage(const_cast<char *>(loc.constData()));
    }
    // The engine's list of trackers on Deezer's pages, for the web helper (purpledisc-login, which
    // does not load the engine): it inherits this environment.
    if (char *rules = DZTrackerRulesJSON()) {
        qputenv("PURPLEDISC_PAGE_TRACKERS", QByteArray(rules));
        DZFree(rules);
    }
    // Stock dialog buttons (OK/Cancel/…) come from Qt's own catalog; best-effort.
    auto *qtBase = new QTranslator(&app);
    if (qtBase->load(QLocale(), QStringLiteral("qtbase"), QStringLiteral("_"),
                     QLibraryInfo::path(QLibraryInfo::TranslationsPath)))
        app.installTranslator(qtBase);
    QApplication::setLayoutDirection(rtl ? Qt::RightToLeft : Qt::LeftToRight);

    MainWindow w;
    w.resize(1100, 720);
    w.show();
    return app.exec();
}
