#include "recapdeck.h"
#include "symbols.h"

#include <QAudioOutput>
#include <QClipboard>
#include <QCoreApplication>
#include <QDate>
#include <QDesktopServices>
#include <QGridLayout>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QKeyEvent>
#include <QLabel>
#include <QLocale>
#include <QMediaPlayer>
#include <QMouseEvent>
#include <QPainter>
#include <QPainterPath>
#include <QPointer>
#include <QProgressBar>
#include <QPushButton>
#include <QResizeEvent>
#include <QScrollArea>
#include <QSettings>
#include <QShortcut>
#include <QStandardPaths>
#include <QThreadPool>
#include <QTimer>
#include <QToolButton>
#include <QUrl>
#include <QVBoxLayout>
#include <QtConcurrent>

extern "C" {
#include "libdeezercore.h"
}

namespace {

char *cs(const QByteArray &b) { return const_cast<char *>(b.constData()); }

// A DZ* reply as bytes, its C buffer freed (mainwindow.cpp's copy is file-local).
QByteArray takeJson(char *s) {
    QByteArray b;
    if (s) {
        b = QByteArray(s);
        DZFree(s);
    }
    return b;
}

// The window's own strings, in its catalog.
QString mwTr(const char *s) { return QCoreApplication::translate("MainWindow", s); }

// The engine's sentence for key in the app's language.
QString text(const char *key) {
    const QByteArray k(key), loc = QLocale().name().toUtf8();
    return QString::fromUtf8(takeJson(DZText(cs(k), cs(loc))));
}

// Plasma's "animation speed" at its slowest stop (instant): the deck waits for the user.
bool reducedMotion() {
    const QSettings kde(QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation) +
                            QStringLiteral("/kdeglobals"),
                        QSettings::IniFormat);
    return kde.contains(QStringLiteral("KDE/AnimationDurationFactor")) &&
           kde.value(QStringLiteral("KDE/AnimationDurationFactor")).toDouble() <= 0;
}

QLabel *label(const QString &t, int sizeDelta = 0, bool bold = false, bool wrap = true) {
    auto *l = new QLabel(t);
    l->setWordWrap(wrap);
    if (sizeDelta || bold) {
        QFont f = l->font();
        f.setPointSizeF(f.pointSizeF() + sizeDelta);
        f.setBold(bold);
        l->setFont(f);
    }
    return l;
}

QLabel *pill(const QString &t) {
    auto *l = new QLabel(t);
    l->setContentsMargins(10, 2, 10, 2);
    l->setAutoFillBackground(true);
    l->setBackgroundRole(QPalette::AlternateBase);
    return l;
}

// One grid of dots per month, weeks as columns: listened days filled, the peak in the highlight.
class MonthDots : public QWidget {
public:
    MonthDots(int lead, QList<int> days, QWidget *parent = nullptr) : QWidget(parent), m_lead(lead), m_days(std::move(days)) {
        setFixedSize(6 * 8, 7 * 8);
    }

protected:
    void paintEvent(QPaintEvent *) override {
        QPainter p(this);
        p.setRenderHint(QPainter::Antialiasing);
        p.setPen(Qt::NoPen);
        const QColor fg = palette().color(QPalette::WindowText), peak = palette().color(QPalette::Highlight);
        for (int d = 0; d < m_days.size(); ++d) {
            const int cell = m_lead + d, v = m_days[d];
            QColor c = v == 2 ? peak : fg;
            if (v != 2)
                c.setAlphaF(v == 1 ? 0.7 : 0.15);
            p.setBrush(c);
            p.drawEllipse(QPointF((cell / 7) * 8 + 3, (cell % 7) * 8 + 3), 3, 3);
        }
    }

private:
    int m_lead;
    QList<int> m_days;
};

} // namespace

// RecapOpened and RecapClosed in the order sent, one at a time, off the GUI thread: each is a
// network call while a Connect device plays, and a Closed before its Opened would leave playback
// paused.
void recapSignal(bool opened) {
    static QThreadPool *pool = [] {
        auto *p = new QThreadPool;
        p->setMaxThreadCount(1);
        p->setExpiryTimeout(-1);
        return p;
    }();
    pool->start([opened] {
        if (opened)
            DZRecapOpened();
        else
            DZRecapClosed();
    });
}

RecapDeck::RecapDeck(bool month, int year, int monthNo, Host host, QWidget *parent)
    : QDialog(parent), m_month(month), m_year(year), m_monthNo(monthNo), m_host(std::move(host)) {
    setAttribute(Qt::WA_DeleteOnClose);
    resize(600, 820);
    setWindowTitle(month ? QLocale().standaloneMonthName(monthNo) + QLatin1Char(' ') + QString::number(year) : mwTr("My Deezer Year"));
    m_muted = DZRecapMuted() == 1;
    auto *col = new QVBoxLayout(this);
    m_body = new QWidget;
    m_bodyLayout = new QVBoxLayout(m_body);
    m_bodyLayout->setSpacing(month ? 24 : 12);
    m_bodyLayout->setAlignment(Qt::AlignTop);
    m_scroll = new QScrollArea;
    m_scroll->setWidgetResizable(true);
    m_scroll->setFrameShape(QFrame::NoFrame);
    m_scroll->setWidget(m_body);
    if (month) {
        col->addWidget(m_scroll);
    } else {
        auto *top = new QHBoxLayout;
        m_segments = new QHBoxLayout;
        m_segments->setSpacing(4);
        top->addLayout(m_segments, 1);
        m_pause = new QToolButton;
        m_mute = new QToolButton;
        auto *close = new QToolButton;
        close->setIcon(symbol(QStringLiteral("close")));
        close->setToolTip(text("recapClose"));
        close->setAccessibleName(text("recapClose"));
        connect(close, &QToolButton::clicked, this, &QDialog::close);
        connect(m_pause, &QToolButton::clicked, this, [this] { m_paused = !m_paused; setButtons(); });
        connect(m_mute, &QToolButton::clicked, this, [this] {
            m_muted = !m_muted;
            DZSetRecapMuted(m_muted ? 1 : 0);
            if (m_audio)
                m_audio->setMuted(m_muted);
            setButtons();
        });
        for (QToolButton *b : {m_pause, m_mute, close})
            b->setFocusPolicy(Qt::NoFocus); // the arrows, Space and M are the deck's
        top->addWidget(m_pause);
        top->addWidget(m_mute);
        top->addWidget(close);
        col->addLayout(top);
        auto *middle = new QHBoxLayout;
        auto *prev = new QToolButton, *next = new QToolButton;
        prev->setIcon(symbol(layoutDirection() == Qt::RightToLeft ? QStringLiteral("chevron_right") : QStringLiteral("chevron_left")));
        next->setIcon(symbol(layoutDirection() == Qt::RightToLeft ? QStringLiteral("chevron_left") : QStringLiteral("chevron_right")));
        prev->setToolTip(text("recapPrevious"));
        prev->setAccessibleName(text("recapPrevious"));
        next->setToolTip(text("recapNext"));
        next->setAccessibleName(text("recapNext"));
        connect(prev, &QToolButton::clicked, this, [this] { step(-1); });
        connect(next, &QToolButton::clicked, this, [this] { step(1); });
        prev->setFocusPolicy(Qt::NoFocus);
        next->setFocusPolicy(Qt::NoFocus);
        m_scroll->setFocusPolicy(Qt::NoFocus);
        // The keys work whichever control has focus (a button would take the arrows and Space).
        const bool rtl = layoutDirection() == Qt::RightToLeft;
        auto key = [this](QKeySequence k, std::function<void()> fn) {
            auto *s = new QShortcut(k, this);
            s->setContext(Qt::WindowShortcut);
            connect(s, &QShortcut::activated, this, fn);
        };
        key(QKeySequence(Qt::Key_Right), [this, rtl] { step(rtl ? -1 : 1); });
        key(QKeySequence(Qt::Key_Left), [this, rtl] { step(rtl ? 1 : -1); });
        key(QKeySequence(Qt::Key_Space), [this] { m_paused = !m_paused; setButtons(); });
        key(QKeySequence(Qt::Key_M), [this] { m_mute->click(); });
        m_paused = reducedMotion(); // with animations off, a slide stays until the user moves on
        middle->addWidget(prev);
        middle->addWidget(m_scroll, 1);
        middle->addWidget(next);
        col->addLayout(middle, 1);
        m_actions = new QHBoxLayout;
        m_actions->setAlignment(Qt::AlignHCenter);
        col->addLayout(m_actions);
        // A click on the right half goes on, on the left half back (mirrored right to left).
        m_scroll->viewport()->installEventFilter(this);
        m_timer = new QTimer(this);
        m_timer->setInterval(100);
        connect(m_timer, &QTimer::timeout, this, &RecapDeck::tick);
        setButtons();
    }
    load();
}

RecapDeck::~RecapDeck() {
    stopSound();
    if (m_opened)
        recapSignal(false); // playback resumes, after the Opened
}

void RecapDeck::clear() {
    while (QLayoutItem *it = m_bodyLayout->takeAt(0)) {
        if (QWidget *w = it->widget())
            w->deleteLater();
        delete it;
    }
}

void RecapDeck::load() {
    clear();
    m_bodyLayout->addWidget(label(mwTr("Loading…")));
    QPointer<RecapDeck> self(this);
    const bool month = m_month;
    const int y = m_year, m = m_monthNo;
    QThreadPool::globalInstance()->start([self, month, y, m] {
        const QByteArray js = takeJson(month ? DZRecapMonthJSON(y, m) : DZRecapYearJSON());
        const QJsonObject o = QJsonDocument::fromJson(js).object();
        QMetaObject::invokeMethod(qApp, [self, o] {
            if (self)
                self->loaded(o);
        });
    });
}

// A read that failed: the engine's sentence, Retry where it can help, and deezer.com.
void RecapDeck::failed(const QString &kind) {
    clear();
    // the engine's sentence for what went wrong: no internet, Deezer's silence, or nothing there
    const QByteArray key = kind.isEmpty() || kind == QLatin1String("none") ? QByteArray("errornone")
                                                                          : "error" + kind.toUtf8();
    QString why = text(key.constData());
    if (why.isEmpty() || why == QString::fromUtf8(key))
        why = text("errornone");
    m_bodyLayout->addWidget(label(why, 2, true));
    if (kind == QLatin1String("network") || kind == QLatin1String("server")) {
        auto *retry = new QPushButton(mwTr("Retry"));
        connect(retry, &QPushButton::clicked, this, &RecapDeck::load);
        m_bodyLayout->addWidget(retry);
    }
    auto *web = new QPushButton(text("recapOpenWeb"));
    connect(web, &QPushButton::clicked, this, [this] { QDesktopServices::openUrl(QUrl(m_web)); });
    m_bodyLayout->addWidget(web);
}

void RecapDeck::loaded(const QJsonObject &o) {
    m_web = o.value("web").toString(QStringLiteral("https://www.deezer.com/"));
    m_slides = o.value(m_month ? "sections" : "slides").toArray();
    if (m_slides.isEmpty()) {
        failed(o.value("kind").toString(QStringLiteral("server")));
        return;
    }
    clear();
    if (m_month) {
        for (const QJsonValue &v : std::as_const(m_slides)) {
            const QJsonObject s = v.toObject();
            if (!s.value("heading").toString().isEmpty())
                m_bodyLayout->addWidget(label(s.value("heading").toString(), 4, true));
            m_bodyLayout->addWidget(slide(s, false));
        }
        return;
    }
    // The year: one segment per chapter (a chapter starts at each text slide).
    m_chapters.clear();
    for (int i = 0; i < m_slides.size(); ++i)
        if (i == 0 || m_slides[i].toObject().value("chapter").toBool()) {
            m_chapters << i;
            auto *bar = new QProgressBar;
            bar->setRange(0, 1000);
            bar->setTextVisible(false);
            bar->setMaximumHeight(6);
            m_segments->addWidget(bar, 1);
        }
    if (!m_opened) {
        m_opened = true;
        recapSignal(true); // playback pauses, off the GUI thread
    }
    showSlide(0);
    m_timer->start();
}

QWidget *RecapDeck::picture(const QString &url, int side, bool round) {
    auto *l = new QLabel;
    l->setFixedSize(side, side);
    QPointer<QLabel> lp(l);
    if (!url.isEmpty())
        m_host.picture(url, QSize(side, side), [lp, side, round](const QImage &img) {
            if (!lp || img.isNull())
                return;
            QPixmap src = QPixmap::fromImage(img.scaled(QSize(side, side) * img.devicePixelRatio(), Qt::KeepAspectRatioByExpanding, Qt::SmoothTransformation));
            src.setDevicePixelRatio(img.devicePixelRatio());
            QPixmap out(QSize(side, side) * img.devicePixelRatio());
            out.setDevicePixelRatio(img.devicePixelRatio());
            out.fill(Qt::transparent);
            QPainter p(&out);
            p.setRenderHint(QPainter::Antialiasing);
            QPainterPath clip;
            if (round)
                clip.addEllipse(0, 0, side, side);
            else
                clip.addRoundedRect(0, 0, side, side, 8, 8);
            p.setClipPath(clip);
            p.drawPixmap(0, 0, src);
            p.end();
            lp->setPixmap(out);
        });
    return l;
}

QWidget *RecapDeck::rows(const QJsonArray &rows, bool figures) {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    v->setContentsMargins(0, 0, 0, 0);
    for (const QJsonValue &rv : rows) {
        const QJsonObject r = rv.toObject();
        const int rank = r.value("rank").toInt();
        const QString title = rank > 0 ? QStringLiteral("%1. %2").arg(rank).arg(r.value("title").toString()) : r.value("title").toString();
        const QString sub = r.value("subtitle").toString(), value = r.value("value").toString();
        // A month's track plays; its artist opens.
        const QString kind = r.value("kind").toString(), id = r.value("id").toString();
        const bool click = m_month && !kind.isEmpty();
        QWidget *line = click ? static_cast<QWidget *>(new QPushButton) : new QWidget;
        auto *h = new QHBoxLayout(line);
        h->setContentsMargins(0, 4, 0, 4);
        if (!r.value("picture").toString().isEmpty())
            h->addWidget(picture(r.value("picture").toString(), figures ? 56 : 40, r.value("round").toBool()));
        auto *texts = new QVBoxLayout;
        texts->addWidget(label(title, 0, figures ? false : true));
        if (!sub.isEmpty())
            texts->addWidget(label(sub));
        for (const QJsonValue &it : r.value("items").toArray())
            texts->addWidget(label(it.toString()));
        // The days from Monday, or the months, the place marked.
        if (const int of = r.value("of").toInt(); of > 0) {
            auto *places = new QHBoxLayout;
            const QLocale loc;
            for (int i = 1; i <= of; ++i) {
                QLabel *n = pill(of == 7 ? loc.dayName(i, QLocale::ShortFormat) : loc.monthName(i, QLocale::ShortFormat));
                if (i == r.value("place").toInt()) {
                    n->setBackgroundRole(QPalette::Highlight);
                    n->setForegroundRole(QPalette::HighlightedText);
                }
                places->addWidget(n);
            }
            places->addStretch();
            texts->addLayout(places);
        }
        if (const double f = r.value("fraction").toDouble(); f > 0) {
            auto *bar = new QProgressBar;
            bar->setRange(0, 1000);
            bar->setValue(int(f * 1000));
            bar->setTextVisible(false);
            texts->addWidget(bar);
        }
        h->addLayout(texts, 1);
        if (!value.isEmpty())
            h->addWidget(figures ? label(value, 2, true, false) : pill(value));
        line->setAccessibleName(QStringList{title, sub, value}.join(QStringLiteral(", ")));
        if (auto *b = qobject_cast<QPushButton *>(line)) {
            b->setFlat(true);
            b->setMinimumHeight(h->sizeHint().height());
            connect(b, &QPushButton::clicked, this, [this, kind, id] {
                if (kind == QLatin1String("artist"))
                    m_host.open(QStringLiteral("https://www.deezer.com/artist/") + id);
                else
                    QThreadPool::globalInstance()->start([b = id.toUtf8()] { DZPlayItem(cs(QByteArrayLiteral("track")), cs(b), 0); });
            });
        }
        v->addWidget(line);
    }
    return w;
}

// One slide or section, laid out by its layout; large for the deck.
QWidget *RecapDeck::slide(const QJsonObject &s, bool large) {
    auto *w = new QWidget;
    auto *v = new QVBoxLayout(w);
    v->setContentsMargins(0, 0, 0, 0);
    v->setSpacing(12);
    const QString layout = s.value("layout").toString();
    const int big = !large ? 5 : m_compact ? 4 : 10;
    auto head = [&] {
        if (!s.value("surtitle").toString().isEmpty())
            v->addWidget(label(s.value("surtitle").toString()));
        if (!s.value("title").toString().isEmpty())
            v->addWidget(label(s.value("title").toString(), big, true));
        if (!s.value("subtitle").toString().isEmpty())
            v->addWidget(label(s.value("subtitle").toString(), 2, true));
    };
    auto grid = [&](const QJsonArray &items, bool chips) {
        auto *g = new QGridLayout;
        g->setSpacing(8);
        for (int i = 0; i < items.size(); ++i)
            g->addWidget(chips ? static_cast<QWidget *>(pill(items[i].toString())) : picture(items[i].toString(), m_compact ? 64 : 88, false), i / (m_compact ? 3 : 5), i % (m_compact ? 3 : 5));
        v->addLayout(g);
    };
    if (layout == QLatin1String("text")) {
        const QJsonArray lines = s.value("lines").toArray();
        for (int i = 0; i < lines.size(); ++i)
            v->addWidget(label(lines[i].toString(), i == lines.size() - 1 ? big : 4, i == lines.size() - 1));
    } else if (layout == QLatin1String("hero")) {
        v->addWidget(picture(s.value("picture").toString(), !large ? 160 : m_compact ? 120 : 220, s.value("round").toBool()));
        head();
    } else if (layout == QLatin1String("mosaic")) {
        head();
        grid(s.value("pictures").toArray(), false);
    } else if (layout == QLatin1String("chips")) {
        head();
        grid(s.value("chips").toArray(), true);
    } else if (layout == QLatin1String("list") || layout == QLatin1String("figures")) {
        const bool figures = layout == QLatin1String("figures");
        if (figures && large && !s.value("picture").toString().isEmpty())
            v->addWidget(picture(s.value("picture").toString(), m_compact ? 88 : 132, s.value("round").toBool()));
        head();
        v->addWidget(rows(s.value("rows").toArray(), figures));
    } else if (layout == QLatin1String("calendar")) {
        head();
        auto *g = new QGridLayout;
        const QJsonArray months = s.value("months").toArray(), days = s.value("days").toArray();
        int day = 0;
        for (int m = 0; m < months.size() && m < 12; ++m) {
            const QDate first(m_month ? m_year : DZRecapYear(), m + 1, 1);
            QList<int> values;
            for (int d = 0; d < first.daysInMonth(); ++d, ++day)
                values << (day < days.size() ? days[day].toInt() : 0);
            auto *cell = new QVBoxLayout;
            cell->addWidget(label(months[m].toString(), -1, false, false));
            cell->addWidget(new MonthDots(first.dayOfWeek() - 1, values));
            g->addLayout(cell, m / 6, m % 6);
        }
        auto *box = new QWidget;
        box->setLayout(g);
        // Read out from the slide's own texts: the days listened and the peak.
        box->setAccessibleName(QStringList{s.value("title").toString(), s.value("caption").toString()}.join(QStringLiteral(", ")));
        v->addWidget(box);
    }
    if (layout != QLatin1String("text") && !s.value("caption").toString().isEmpty())
        v->addWidget(pill(s.value("caption").toString()), 0, Qt::AlignLeft);
    // The month's playlist: Play plays its first track (the engine queues from there).
    const QJsonArray tracks = s.value("tracks").toArray();
    if (!tracks.isEmpty()) {
        auto *play = new QPushButton(text("recapPlay"));
        const QByteArray id = tracks.first().toObject().value("id").toString().toUtf8();
        connect(play, &QPushButton::clicked, this, [id] { QThreadPool::globalInstance()->start([id] { DZPlayItem(cs(QByteArrayLiteral("track")), cs(id), 0); }); });
        v->addWidget(play, 0, Qt::AlignLeft);
    }
    return w;
}

void RecapDeck::showSlide(int i) {
    m_at = qBound(0, i, int(m_slides.size()) - 1);
    m_elapsed = 0;
    m_compact = width() < 560 || height() < 520;
    const QJsonObject s = m_slides[m_at].toObject();
    clear();
    m_bodyLayout->addWidget(slide(s, true));
    // The slide's lines, read out in order.
    QStringList spoken{s.value("surtitle").toString(), s.value("title").toString(), s.value("subtitle").toString()};
    for (const QJsonValue &l : s.value("lines").toArray())
        spoken << l.toString();
    spoken.removeAll(QString());
    m_body->setAccessibleName(spoken.join(QStringLiteral(". ")));
    while (QLayoutItem *it = m_actions->takeAt(0)) {
        delete it->widget();
        delete it;
    }
    const QJsonObject share = s.value("share").toObject(), open = s.value("open").toObject();
    if (!share.isEmpty()) {
        auto *b = new QPushButton(symbol(QStringLiteral("content_copy")), text("recapCopyLink"));
        const QString t = QStringList{share.value("message").toString(), share.value("link").toString()}.join(QLatin1Char(' ')).trimmed();
        connect(b, &QPushButton::clicked, this, [t] { QGuiApplication::clipboard()->setText(t); });
        m_actions->addWidget(b);
    } else if (!open.isEmpty()) {
        auto *b = new QPushButton(open.value("label").toString().isEmpty() ? text("recapOpenWeb") : open.value("label").toString());
        b->setDefault(true);
        const QString link = open.value("link").toString();
        connect(b, &QPushButton::clicked, this, [this, link] { m_host.open(link); });
        m_actions->addWidget(b);
    }
    playSound(s.value("sound").toString());
    progress();
}

void RecapDeck::step(int by) {
    if (m_month)
        return;
    const int to = m_at + by;
    if (to >= 0 && to < m_slides.size())
        showSlide(to); // a manual change restarts the slide's time; a paused deck stays paused
}

static double slideLength(const QJsonObject &s) { return s.value("layout").toString() == QLatin1String("text") ? 3 : 6; }

void RecapDeck::tick() {
    if (m_paused || m_slides.isEmpty())
        return;
    m_elapsed += 0.1;
    if (m_elapsed >= slideLength(m_slides[m_at].toObject()) && m_at + 1 < m_slides.size())
        showSlide(m_at + 1);
    else
        progress();
}

// Each chapter's segment: full before the current one, filling slide by slide in it.
void RecapDeck::progress() {
    const double length = slideLength(m_slides[m_at].toObject());
    for (int c = 0; c < m_chapters.size(); ++c) {
        const int start = m_chapters[c], end = c + 1 < m_chapters.size() ? m_chapters[c + 1] : int(m_slides.size());
        const double v = m_at >= end ? 1 : m_at < start ? 0 : (m_at - start + qMin(1.0, m_elapsed / length)) / (end - start);
        if (auto *bar = qobject_cast<QProgressBar *>(m_segments->itemAt(c)->widget()))
            bar->setValue(int(v * 1000));
    }
}

void RecapDeck::setButtons() {
    const QString p = text(m_paused ? "recapPlay" : "recapPause"), m = text(m_muted ? "recapUnmute" : "recapMute");
    m_pause->setIcon(symbol(m_paused ? QStringLiteral("play_arrow") : QStringLiteral("pause")));
    m_pause->setToolTip(p);
    m_pause->setAccessibleName(p);
    m_mute->setIcon(symbol(m_muted ? QStringLiteral("volume_off") : QStringLiteral("volume_up")));
    m_mute->setToolTip(m);
    m_mute->setAccessibleName(m);
}

// The slide's music: its track's preview, looping; the same track on the next slide keeps playing.
void RecapDeck::playSound(const QString &sound) {
    if (sound == m_sound)
        return;
    stopSound();
    m_sound = sound;
    if (sound.isEmpty())
        return;
    const int gen = ++m_soundGen;
    QPointer<RecapDeck> self(this);
    QThreadPool::globalInstance()->start([self, gen, s = sound.toUtf8()] {
        const QString url = QString::fromUtf8(takeJson(DZRecapSound(cs(s))));
        QMetaObject::invokeMethod(qApp, [self, gen, url] {
            if (!self || gen != self->m_soundGen || url.isEmpty())
                return;
            self->m_player = new QMediaPlayer(self);
            self->m_audio = new QAudioOutput(self);
            self->m_audio->setVolume(0.5); // as Deezer's story plays it
            self->m_audio->setMuted(self->m_muted);
            self->m_player->setAudioOutput(self->m_audio);
            self->m_player->setLoops(QMediaPlayer::Infinite);
            self->m_player->setSource(QUrl(url));
            self->m_player->play();
        });
    });
}

void RecapDeck::stopSound() {
    ++m_soundGen;
    m_sound.clear();
    if (m_player) {
        m_player->stop();
        m_player->deleteLater();
        m_player = nullptr;
    }
    if (m_audio) {
        m_audio->deleteLater();
        m_audio = nullptr;
    }
}

bool RecapDeck::eventFilter(QObject *o, QEvent *e) {
    if (o == m_scroll->viewport() && e->type() == QEvent::MouseButtonRelease) {
        const auto *me = static_cast<QMouseEvent *>(e);
        bool right = me->position().x() >= m_scroll->viewport()->width() / 2.0;
        if (layoutDirection() == Qt::RightToLeft)
            right = !right;
        step(right ? 1 : -1);
        return true;
    }
    return QDialog::eventFilter(o, e);
}


// One of Deezer's channels (DZChannelJSON): its title over its sections, each a row of cards that
// scrolls sideways, Show all where Deezer has more; a card opens its item as a link would.
void showChannel(const QString &page, RecapDeck::Host host, QWidget *parent) {
    auto *dlg = new QDialog(parent);
    dlg->setAttribute(Qt::WA_DeleteOnClose);
    dlg->resize(900, 760);
    dlg->setWindowTitle(QStringLiteral("Deezer"));
    auto *col = new QVBoxLayout(dlg);
    auto *scroll = new QScrollArea;
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);
    auto *body = new QWidget;
    auto *v = new QVBoxLayout(body);
    v->setAlignment(Qt::AlignTop);
    v->setSpacing(16);
    v->addWidget(label(mwTr("Loading…")));
    scroll->setWidget(body);
    col->addWidget(scroll);
    dlg->show();
    QPointer<QDialog> self(dlg);
    QThreadPool::globalInstance()->start([self, v, host, p = page.toUtf8()] {
        const QJsonObject o = QJsonDocument::fromJson(takeJson(DZChannelJSON(cs(p)))).object();
        QMetaObject::invokeMethod(qApp, [self, v, host, o] {
            if (!self)
                return;
            while (QLayoutItem *it = v->takeAt(0)) {
                delete it->widget();
                delete it;
            }
            const QJsonArray sections = o.value("sections").toArray();
            if (sections.isEmpty()) {
                v->addWidget(label(text("errornone"), 2, true));
                return;
            }
            if (!o.value("title").toString().isEmpty())
                self->setWindowTitle(o.value("title").toString());
            for (const QJsonValue &sv : sections) {
                const QJsonObject s = sv.toObject();
                auto *head = new QHBoxLayout;
                auto *titles = new QVBoxLayout;
                if (!s.value("title").toString().isEmpty())
                    titles->addWidget(label(s.value("title").toString(), 4, true));
                if (!s.value("subtitle").toString().isEmpty())
                    titles->addWidget(label(s.value("subtitle").toString()));
                head->addLayout(titles, 1);
                if (const QString more = s.value("more").toString(); !more.isEmpty()) {
                    auto *b = new QPushButton(text("recapShowAll"));
                    QObject::connect(b, &QPushButton::clicked, self, [host, more, self] { showChannel(more, host, self->parentWidget()); });
                    head->addWidget(b, 0, Qt::AlignVCenter);
                }
                v->addLayout(head);
                auto *row = new QWidget;
                auto *h = new QHBoxLayout(row);
                h->setContentsMargins(0, 0, 0, 0);
                h->setSpacing(12);
                for (const QJsonValue &iv : s.value("items").toArray()) {
                    const QJsonObject it = iv.toObject();
                    auto *card = new QToolButton;
                    card->setToolButtonStyle(Qt::ToolButtonTextUnderIcon);
                    card->setAutoRaise(true);
                    card->setIconSize(QSize(140, 140));
                    card->setFixedWidth(160);
                    const QString sub = it.value("subtitle").toString();
                    card->setText(sub.isEmpty() ? it.value("title").toString() : it.value("title").toString() + QLatin1Char('\n') + sub);
                    card->setAccessibleName(card->text().replace(QLatin1Char('\n'), QStringLiteral(", ")));
                    QPointer<QToolButton> cp(card);
                    if (const QString pic = it.value("picture").toString(); !pic.isEmpty())
                        host.picture(pic, QSize(140, 140), [cp](const QImage &img) {
                            if (cp && !img.isNull())
                                cp->setIcon(QIcon(QPixmap::fromImage(img)));
                        });
                    const QString kind = it.value("kind").toString(), id = it.value("id").toString(), link = it.value("link").toString();
                    QObject::connect(card, &QToolButton::clicked, self, [host, kind, id, link, self] {
                        if (kind == QLatin1String("channel"))
                            showChannel(id, host, self->parentWidget());
                        else
                            host.open(link);
                    });
                    h->addWidget(card);
                }
                h->addStretch();
                auto *rowScroll = new QScrollArea;
                rowScroll->setWidget(row);
                rowScroll->setWidgetResizable(true);
                rowScroll->setFrameShape(QFrame::NoFrame);
                rowScroll->setVerticalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
                rowScroll->setFixedHeight(row->sizeHint().height() + 24);
                v->addWidget(rowScroll);
            }
        });
    });
}
// The window's size changed: a slide laid out for another density is laid out again (it reflows,
// it is never scaled; a slide taller than its room scrolls), its time and music kept.
void RecapDeck::resizeEvent(QResizeEvent *e) {
    QDialog::resizeEvent(e);
    if (m_month || m_slides.isEmpty() || (width() < 560 || height() < 520) == m_compact)
        return;
    const double elapsed = m_elapsed;
    showSlide(m_at);
    m_elapsed = elapsed;
}
