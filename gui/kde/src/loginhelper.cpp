// purpledisc-login — a tiny STANDALONE QtWebEngine login window.
//
// QtWebEngine cannot run reliably when the whole Qt app is dlopen'd by the
// unified Linux launcher (its Chromium sandbox/zygote can't fork from a dlopen'd
// library — clicking "Log in" crashed the app). The fix is to keep QtWebEngine
// out of the app entirely and run the login in this separate, normal executable.
//
// It opens the Deezer web login, captures the `arl` session cookie, prints it to
// stdout and exits 0. If the user closes the window without signing in, it exits
// non-zero. The parent app (any frontend) spawns it, reads the arl from stdout,
// and verifies/persists it — a crash here can never take down the main app.
//
// With --story <url> [<title>] it shows one of Deezer's web pages (My Deezer Year, a month of My
// Deezer Month, a music quiz, the AI playlist) in its web mode inside the engine's frame page: the
// parent writes the arl on its first stdin line (it becomes Deezer's arl cookie) and the frame page
// after it, loaded at <url>; it reads "open <link>" lines for what the page links to and what the
// frame asks (DZRecapAction); the page itself stays on <url>'s host.
#include <QApplication>
#include <QByteArray>
#include <QFile>
#include <QFontDatabase>
#include <QSettings>
#include <QStandardPaths>
#include <QLabel>
#include <QPushButton>
#include <QWebEngineLoadingInfo>
#include <QLocale>
#include <QTranslator>
#include <QNetworkCookie>
#include <QUrl>
#include <QVBoxLayout>
#include <QWidget>

#include <QWebEngineCookieStore>
#include <QWebEnginePage>
#include <QWebEngineProfile>
#include <QWebEngineSettings>
#include <QWebEngineView>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#ifdef __linux__
#include <cstring>
#include <fcntl.h>
#include <sched.h>
#include <sys/wait.h>
#include <unistd.h>
#endif
#include <QRegularExpression>
#include <QWebEngineUrlRequestInfo>
#include <QWebEngineUrlRequestInterceptor>

#include <cstdio>
#include <iostream>
#include <string>

// Keeps Deezer's pages from reaching advertising, analytics, A/B testing and survey services: the
// engine's rules (WebKit content-blocker form, as GNOME, iOS and macOS use them), handed over by
// the app in PURPLEDISC_PAGE_TRACKERS. Like those, it stops what a page asks for, never a page or a
// frame the user goes to.
class PageTrackers : public QWebEngineUrlRequestInterceptor {
public:
    explicit PageTrackers(const QByteArray &rules, QObject *parent) : QWebEngineUrlRequestInterceptor(parent) {
        const QJsonArray list = QJsonDocument::fromJson(rules).array();
        for (const auto &r : list) {
            QRegularExpression re(r.toObject().value(QStringLiteral("trigger")).toObject().value(QStringLiteral("url-filter")).toString(),
                                  QRegularExpression::CaseInsensitiveOption);
            if (re.isValid() && !re.pattern().isEmpty())
                m_rules.append(re);
        }
    }
    bool empty() const { return m_rules.isEmpty(); }

    void interceptRequest(QWebEngineUrlRequestInfo &info) override {
        const auto t = info.resourceType();
        if (t == QWebEngineUrlRequestInfo::ResourceTypeMainFrame || t == QWebEngineUrlRequestInfo::ResourceTypeSubFrame)
            return;
        const QString url = info.requestUrl().toString(QUrl::FullyEncoded);
        for (const auto &re : m_rules) {
            if (re.match(url).hasMatch()) {
                info.block(true);
                return;
            }
        }
    }

private:
    QList<QRegularExpression> m_rules;
};

// The page: it stays on its own host; every other link, and window.open, goes to the parent as
// an "open <link>" line.
class StoryPage : public QWebEnginePage {
public:
    StoryPage(const QString &host, QObject *parent) : QWebEnginePage(parent), m_host(host) {}

protected:
    bool acceptNavigationRequest(const QUrl &url, NavigationType, bool isMainFrame) override {
        if (!isMainFrame || url.host() == m_host || url.scheme() == QStringLiteral("about"))
            return true;
        handOver(url);
        return false;
    }
    QWebEnginePage *createWindow(WebWindowType) override {
        auto *opened = new QWebEnginePage(this);
        connect(opened, &QWebEnginePage::urlChanged, opened, [opened](const QUrl &u) {
            if (u.isEmpty())
                return;
            handOver(u);
            opened->deleteLater();
        });
        return opened;
    }

private:
    QString m_host;
    static void handOver(const QUrl &u) {
        std::fputs(("open " + u.toString()).toUtf8().constData(), stdout);
        std::fputc('\n', stdout);
        std::fflush(stdout);
    }
};

// --story <url> [<title>]: the page's window, until it is closed.
static int runStory(QApplication &app, const QString &url, const QString &title) {
    std::string arl, line, frame;
    std::getline(std::cin, arl);
    while (std::getline(std::cin, line))
        frame += line + '\n';
    const QString host = QUrl(url).host();
    const bool story = host == QStringLiteral("mydeezerstory.deezer.com");
    QWidget win;
    win.setWindowTitle(title.isEmpty() ? QCoreApplication::translate("LoginHelper", "My Deezer Year") : title);
    win.resize(520, 860);
    auto *v = new QVBoxLayout(&win);
    v->setContentsMargins(0, 0, 0, 0);
    auto *web = new QWebEngineView(&win);
    auto *page = new StoryPage(host, web);
    web->setPage(page);
    // The frame plays the story's sounds when the page asks, not on a click of its own.
    page->settings()->setAttribute(QWebEngineSettings::PlaybackRequiresUserGesture, false);
    v->addWidget(web, 1);
    // A story that does not load: its message and Retry, not a blank window. A link handed
    // over (aborted here, net error -3) is not a failure.
    auto *failed = new QWidget(&win);
    auto *fv = new QVBoxLayout(failed);
    auto *msg = new QLabel(story ? QCoreApplication::translate("LoginHelper", "Couldn't load My Deezer Year.")
                                 : QCoreApplication::translate("LoginHelper", "Not available right now."));
    auto *retry = new QPushButton(QCoreApplication::translate("LoginHelper", "Retry"));
    fv->addStretch();
    fv->addWidget(msg, 0, Qt::AlignHCenter);
    fv->addWidget(retry, 0, Qt::AlignHCenter);
    fv->addStretch();
    failed->hide();
    v->addWidget(failed, 1);
    QObject::connect(page, &QWebEnginePage::loadingChanged, failed, [web, failed](const QWebEngineLoadingInfo &info) {
        if (info.status() != QWebEngineLoadingInfo::LoadFailedStatus || info.errorCode() == -3)
            return;
        web->hide();
        failed->show();
    });
    QObject::connect(retry, &QPushButton::clicked, web, [web, failed, frame, url] {
        failed->hide();
        web->show();
        web->setHtml(QString::fromStdString(frame), QUrl(url));
    });
    if (!arl.empty()) {
        QNetworkCookie c(QByteArrayLiteral("arl"), QByteArray::fromStdString(arl));
        c.setDomain(QStringLiteral(".deezer.com"));
        c.setPath(QStringLiteral("/"));
        c.setSecure(true);
        c.setHttpOnly(true);
        page->profile()->cookieStore()->setCookie(c, QUrl(QStringLiteral("https://www.deezer.com")));
    }
    web->setHtml(QString::fromStdString(frame), QUrl(url));
    win.show();
    app.exec();
    return 0;
}

// Why Chromium's sandbox cannot start here, or null when it can. QtWebEngine's sandbox needs
// unprivileged user namespaces with a writable id map and new pid and network namespaces inside;
// a child process tries exactly that. Distributions that restrict user namespaces (Ubuntu's
// AppArmor rule, sysctls set to 0) fail it, and the web view would otherwise not start at all.
// Flatpak and Snap bring their own sandbox and are left alone.
static const char *webSandboxBlocked() {
#ifdef __linux__
    if (QFile::exists(QStringLiteral("/.flatpak-info")) || qEnvironmentVariableIsSet("SNAP"))
        return nullptr;
    const uid_t uid = getuid();
    const gid_t gid = getgid();
    const pid_t pid = fork();
    if (pid < 0)
        return nullptr;
    if (pid == 0) {
        auto put = [](const char *path, const char *text) {
            const int fd = open(path, O_WRONLY | O_CLOEXEC);
            if (fd < 0)
                return false;
            const bool ok = write(fd, text, strlen(text)) == ssize_t(strlen(text));
            close(fd);
            return ok;
        };
        char map[64];
        if (unshare(CLONE_NEWUSER) != 0)
            _exit(1);
        put("/proc/self/setgroups", "deny");
        snprintf(map, sizeof map, "0 %u 1", unsigned(uid));
        if (!put("/proc/self/uid_map", map))
            _exit(2);
        snprintf(map, sizeof map, "0 %u 1", unsigned(gid));
        if (!put("/proc/self/gid_map", map))
            _exit(2);
        if (unshare(CLONE_NEWPID | CLONE_NEWNET | CLONE_NEWIPC) != 0)
            _exit(3);
        _exit(0);
    }
    int status = 0;
    if (waitpid(pid, &status, 0) != pid || !WIFEXITED(status))
        return nullptr;
    switch (WEXITSTATUS(status)) {
    case 0:
        return nullptr;
    case 1:
        return "user namespaces are disabled";
    case 2:
        return "user namespaces cannot map ids";
    default:
        return "user namespaces are restricted";
    }
#else
    return nullptr;
#endif
}

int main(int argc, char **argv) {
    // Chromium's sandbox stays on: this window shows web pages (the sign-in, the story). It goes
    // off only where it cannot start (the probe above) or with PURPLEDISC_WEB_NO_SANDBOX=1;
    // PURPLEDISC_WEB_NO_GPU=1 turns the GPU process off. Flags set by the user are kept.
    bool noSandbox = qgetenv("PURPLEDISC_WEB_NO_SANDBOX") == "1";
    if (!noSandbox && qEnvironmentVariableIsEmpty("QTWEBENGINE_DISABLE_SANDBOX")) {
        if (const char *why = webSandboxBlocked()) {
            noSandbox = true;
            fprintf(stderr, "purpledisc-login: web sandbox unavailable (%s); the Deezer pages run without it\n", why);
        }
    }
    if (qEnvironmentVariableIsEmpty("QTWEBENGINE_CHROMIUM_FLAGS")) {
        QByteArray flags;
        if (noSandbox)
            flags += "--no-sandbox ";
        if (qgetenv("PURPLEDISC_WEB_NO_GPU") == "1")
            flags += "--disable-gpu --disable-gpu-compositing";
        if (!flags.isEmpty())
            qputenv("QTWEBENGINE_CHROMIUM_FLAGS", flags.trimmed());
    }
    if (noSandbox && qEnvironmentVariableIsEmpty("QTWEBENGINE_DISABLE_SANDBOX"))
        qputenv("QTWEBENGINE_DISABLE_SANDBOX", "1");

    QApplication::setAttribute(Qt::AA_ShareOpenGLContexts);
    QApplication app(argc, argv);
    // Before any page: the tracker rules on the profile every view here uses.
    auto *trackers = new PageTrackers(qgetenv("PURPLEDISC_PAGE_TRACKERS"), &app);
    if (!trackers->empty())
        QWebEngineProfile::defaultProfile()->setUrlRequestInterceptor(trackers);
    // Inter, the UI font, as in the app.
    const int inter = QFontDatabase::addApplicationFont(QStringLiteral(":/fonts/InterVariable.ttf"));
    if (const QStringList families = QFontDatabase::applicationFontFamilies(inter); !families.isEmpty()) {
        QFont font = QApplication::font();
        font.setFamily(families.first());
        QApplication::setFont(font);
    }
    // Localization: the language chosen in the app's Settings, else the system's; the embedded
    // catalog for it (the English source strings without one), right to left only when the
    // catalog loaded is in such a language.
    const QSettings ini(QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation) +
                            QStringLiteral("/purpledisc/settings.ini"),
                        QSettings::IniFormat);
    if (const QString lang = ini.value(QStringLiteral("app/language")).toString(); !lang.isEmpty())
        QLocale::setDefault(QLocale(lang));
    auto *translator = new QTranslator(&app);
    bool rtl = false;
    if (translator->load(QLocale(), QStringLiteral("purpledisc"),
                         QStringLiteral("_"), QStringLiteral(":/i18n"))) {
        QApplication::installTranslator(translator);
        rtl = QLocale(translator->language()).textDirection() == Qt::RightToLeft;
    }
    QApplication::setLayoutDirection(rtl ? Qt::RightToLeft : Qt::LeftToRight);
    const QStringList args = QCoreApplication::arguments();
    if ((args.size() == 3 || args.size() == 4) && args.at(1) == QStringLiteral("--story"))
        return runStory(app, args.at(2), args.value(3));
    app.setApplicationName("Purple Disc Login");
    app.setApplicationDisplayName(
        QCoreApplication::translate("LoginHelper", "Log in to Deezer"));

    QWidget win;
    win.setWindowTitle(
        QCoreApplication::translate("LoginHelper", "Log in to Deezer — Purple Disc"));
    win.resize(520, 700);
    auto *v = new QVBoxLayout(&win);
    v->setContentsMargins(0, 0, 0, 0);

    auto *web = new QWebEngineView(&win);
    v->addWidget(web, 1);

    bool captured = false;
    QObject::connect(
        web->page()->profile()->cookieStore(), &QWebEngineCookieStore::cookieAdded,
        [&captured](const QNetworkCookie &c) {
            if (captured)
                return;
            if (c.name() != QByteArrayLiteral("arl"))
                return;
            // Deezer's own domain only: never a look-alike such as deezer.com.example.net.
            const QString d = c.domain();
            if (d != QLatin1String("deezer.com") && !d.endsWith(QLatin1String(".deezer.com")))
                return;
            const QString val = QString::fromUtf8(c.value()).trimmed();
            if (val.isEmpty())
                return;
            captured = true;
            // Hand the token back to the parent process and quit.
            std::fputs(val.toUtf8().constData(), stdout);
            std::fputc('\n', stdout);
            std::fflush(stdout);
            QApplication::exit(0);
        });
    web->page()->profile()->cookieStore()->loadAllCookies();
    web->load(QUrl(QStringLiteral("https://www.deezer.com/login")));

    win.show();
    app.exec();
    return captured ? 0 : 1;
}
