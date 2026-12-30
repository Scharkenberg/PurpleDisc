#include "settingsdialog.h"
#include "type.h"

#include <QApplication>
#include <QThreadPool>
#include <QCheckBox>
#include <QComboBox>
#include <QScrollArea>
#include <QCoreApplication>
#include <QDesktopServices>
#include <QDialogButtonBox>
#include <climits>
#include <QFileDialog>
#include <QFormLayout>
#include <QGroupBox>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QLocale>
#include <QLineEdit>
#include <QMessageBox>
#include <QPointer>
#include <QPushButton>
#include <QSettings>
#include <QSignalBlocker>
#include <QSlider>
#include <QSpinBox>
#include <QTimer>
#include <QUrl>
#include <QVBoxLayout>
#include <QtConcurrent>

#include <utility> // std::as_const

// The Go engine's C API — only the remote-control calls are needed here
// (DZFree, to release DZControlConfigJSON's result, comes along with the
// header). Same include the other secondary KDE source files use.
extern "C" {
#include "libdeezercore.h"
}


namespace {

// The engine's one line on a setting (engine.Text), in the app's language: the same text on every host.
QString engineLine(const char *key) {
    const QByteArray loc = QLocale().name().toUtf8();
    char *s = DZText(const_cast<char *>(key), const_cast<char *>(loc.constData()));
    QString t = QString::fromUtf8(s);
    DZFree(s);
    return t;
}
// This app's own settings (settings.ini); quality, ReplayGain, gapless, crossfade and the device
// are the engine's, kept for every app.
const char *kKeyTray       = "behavior/closeToTray";
const char *kKeyTrackNotify = "behavior/trackNotifications";
const char *kKeyLanguage   = "app/language";       // "" the system's (read in main.cpp before the catalog)
const char *kKeyTheme      = "app/theme";          // "", "light" or "dark" (main.cpp)

QSettings openIni(const QString &path) { return QSettings(path, QSettings::IniFormat); }

// Take ownership of a malloc'd C string from a DZ*JSON call, copy it into a
// QByteArray and release the C buffer with DZFree (mirrors mainwindow.cpp).
QByteArray takeJson(char *s) {
    QByteArray b;
    if (s) {
        b = QByteArray(s);
        DZFree(s);
    }
    return b;
}

// Compact band-frequency label under an EQ slider: "31", "63", … "1k", "16k".
QString eqBandLabel(double hz) {
    if (hz >= 1000)
        return QString::number(hz / 1000) + QStringLiteral("k");
    return QString::number(int(hz));
}

// A preset's name in the app's language: the engine's ("eq.<id>"), its id when it has none.
QString eqPresetLabel(const QString &name) {
    const QByteArray key = "eq." + name.toUtf8();
    const QString t = engineLine(key.constData());
    return t.isEmpty() ? name : t;
}
} // namespace

bool SettingsDialog::loadCloseToTray(const QString &iniPath) {
    QSettings s = openIni(iniPath);
    return s.value(kKeyTray, true).toBool();      // default: keep playing in tray
}

bool SettingsDialog::loadTrackNotify(const QString &iniPath) {
    QSettings s = openIni(iniPath);
    return s.value(kKeyTrackNotify, false).toBool(); // default: off
}

SettingsDialog::SettingsDialog(const QString &iniPath,
                               const QVector<AudioDevice> &devices,
                               const QString &currentDeviceId, bool premium,
                               QWidget *parent)
    : QDialog(parent), m_iniPath(iniPath), m_initialDevice(currentDeviceId) {
    setWindowTitle(tr("Purple Disc Settings"));
    setModal(true);

    // The groups scroll; OK, Cancel and Sign out stay in view below them on any screen.
    auto *outer = new QVBoxLayout(this);
    auto *scroll = new QScrollArea;
    scroll->setWidgetResizable(true);
    scroll->setFrameShape(QFrame::NoFrame);
    auto *page = new QWidget;
    auto *root = new QVBoxLayout(page);
    scroll->setWidget(page);
    outer->addWidget(scroll, 1);
    resize(640, 720);

    // ---- Audio ----
    auto *audioBox  = new QGroupBox(tr("Audio"));
    auto *audioForm = new QFormLayout(audioBox);
    m_quality = new QComboBox;
    m_quality->addItem(tr("Normal — MP3 128 kbps"), 0);
    m_quality->addItem(tr("High — MP3 320 kbps"), 1);
    m_quality->addItem(tr("HiFi — FLAC lossless"), 2);
    m_quality->setCurrentIndex(DZQuality()); // the engine caps it at the plan
    m_initialQuality = m_quality->currentIndex();
    audioForm->addRow(tr("Streaming quality"), m_quality);
    m_replayGain = new QCheckBox(tr("Normalize loudness (ReplayGain)"));
    m_replayGain->setChecked(DZReplayGain() != 0); // the engine's, as every app sets it
    audioForm->addRow(QString(), m_replayGain);
    auto *rgLine = new QLabel(engineLine("setReplayGainLine")); // what it does, as every app says it
    rgLine->setWordWrap(true);
    rgLine->setEnabled(false);
    audioForm->addRow(QString(), rgLine);
    m_autoplay = new QCheckBox(engineLine("setAutoplay"));
    m_autoplay->setChecked(DZAutoplay() != 0); // the engine's, as every app sets it
    audioForm->addRow(QString(), m_autoplay);
    auto *apLine = new QLabel(engineLine("setAutoplayLine"));
    apLine->setWordWrap(true);
    apLine->setEnabled(false);
    audioForm->addRow(QString(), apLine);

    // Mono downmix — engine-owned (part of the EQ state, but it works with the
    // equalizer off too), so it sits with the other output options and applies
    // live like the sleep timer. Seeded by refreshEQ() below.
    m_eqMono = new QCheckBox(tr("Mono audio (downmix to one channel)"));
    connect(m_eqMono, &QCheckBox::toggled, this, [this](bool on) {
        if (!m_eqLoading)
            sendEQ({{QStringLiteral("mono"), on}});
    });
    audioForm->addRow(QString(), m_eqMono);

    // Output device — populated from the live device list passed in. The current
    // selection prefers the engine's active device, then the system default.
    m_device = new QComboBox;
    if (devices.isEmpty()) {
        m_device->addItem(tr("System default"), QString());
    } else {
        for (const AudioDevice &d : devices) {
            QString label = d.name.isEmpty() ? tr("System default") : d.name;
            if (d.isDefault)
                label += tr("  (default)");
            m_device->addItem(label, d.id);
        }
        int sel = m_device->findData(currentDeviceId);
        if (sel < 0)
            for (int i = 0; i < devices.size(); ++i)
                if (devices[i].isDefault) { sel = i; break; }
        if (sel >= 0)
            m_device->setCurrentIndex(sel);
    }
    audioForm->addRow(tr("Output device"), m_device);

    // Gapless + crossfade. Crossfade overlaps adjacent tracks; gapless butts
    // them with no silence. Both rely on the engine preloading the next track.
    m_gapless = new QCheckBox(tr("Gapless playback"));
    m_gapless->setChecked(DZGapless() != 0);
    audioForm->addRow(QString(), m_gapless);

    // Other lyrics source: engine-owned (playback.json); its title and line are the engine's.
    {
        const QByteArray loc = QLocale().name().toUtf8();
        auto text = [&](const char *key) {
            char *s = DZText(const_cast<char *>(key), const_cast<char *>(loc.constData()));
            QString t = QString::fromUtf8(s);
            DZFree(s);
            return t;
        };
        m_lyricsOther = new QCheckBox(text("lyricsOther"));
        m_lyricsOther->setToolTip(text("lyricsOtherLine"));
        m_lyricsOther->setChecked(DZLyricsOther() != 0);
        audioForm->addRow(QString(), m_lyricsOther);
        auto *line = new QLabel(text("lyricsOtherLine"));
        line->setWordWrap(true);
        audioForm->addRow(QString(), line);
    }

    m_crossfade = new QComboBox;
    m_crossfade->addItem(tr("Off"), 0);
    m_crossfade->addItem(tr("3 seconds"), 3000);
    m_crossfade->addItem(tr("6 seconds"), 6000);
    m_crossfade->addItem(tr("12 seconds"), 12000);
    {
        const int xf = DZCrossfadeMS();
        int sel = m_crossfade->findData(xf);
        if (sel < 0 && xf > 0) { // a length another app chose: shown as it is
            m_crossfade->addItem(tr("%n second(s)", "", xf / 1000), xf);
            sel = m_crossfade->count() - 1;
        }
        m_crossfade->setCurrentIndex(sel < 0 ? 0 : sel);
    }
    audioForm->addRow(tr("Crossfade"), m_crossfade);

    // What follows a track played from search results. Engine-owned (like the
    // sleep timer): seeded from DZAfterSearch and applied live on change.
    m_afterSearch = new QComboBox;
    m_afterSearch->addItem(tr("The next results"), QStringLiteral("results"));
    m_afterSearch->addItem(tr("Nothing"), QStringLiteral("none"));
    m_afterSearch->addItem(tr("Radio from that track"), QStringLiteral("radio"));
    {
        char *mode = DZAfterSearch();
        const int sel = m_afterSearch->findData(QString::fromUtf8(mode));
        DZFree(mode);
        m_afterSearch->setCurrentIndex(sel < 0 ? 0 : sel);
    }
    connect(m_afterSearch, QOverload<int>::of(&QComboBox::currentIndexChanged), this, [this](int) {
        QByteArray mode = m_afterSearch->currentData().toString().toUtf8();
        DZSetAfterSearch(mode.data());
    });
    audioForm->addRow(tr("After a track from search"), m_afterSearch);
    {
        auto *afterHint = new QLabel(tr("What plays once a track you picked in search "
                                        "results ends"));
        afterHint->setWordWrap(true);
        setType(afterHint, Type::Caption);
        audioForm->addRow(QString(), afterHint);
    }

    // Sleep timer — pause after N minutes (auto fade-out) or at the end of the
    // current track. Not persisted: it's a live, transient engine action, so it
    // applies immediately on change rather than waiting for OK.
    m_sleepTimer = new QComboBox;
    m_sleepTimer->addItem(tr("Off"), 0);
    m_sleepTimer->addItem(tr("5 minutes"), 5);
    m_sleepTimer->addItem(tr("10 minutes"), 10);
    m_sleepTimer->addItem(tr("20 minutes"), 20);
    m_sleepTimer->addItem(tr("30 minutes"), 30);
    m_sleepTimer->addItem(tr("45 minutes"), 45);
    m_sleepTimer->addItem(tr("60 minutes"), 60);
    m_sleepTimer->addItem(tr("End of track"), -1);
    // Reflect the engine's current sleep-timer state; a running countdown is
    // snapped up to the smallest of the combo's own minutes it fits in.
    if (DZSleepTimerActive()) {
        if (DZSleepTimerEndOfTrack()) {
            m_sleepTimer->setCurrentIndex(m_sleepTimer->findData(-1));
        } else {
            const long long remMin = (DZSleepTimerRemainingMS() + 59999) / 60000;
            int sel = -1, best = INT_MAX, last = -1;
            for (int i = 0; i < m_sleepTimer->count(); ++i) {
                const int m = m_sleepTimer->itemData(i).toInt();
                if (m <= 0)
                    continue; // Off and End of track
                if (m >= remMin && m < best)
                    best = m, sel = i;
                if (last < 0 || m > m_sleepTimer->itemData(last).toInt())
                    last = i;
            }
            m_sleepTimer->setCurrentIndex(sel < 0 ? last : sel);
        }
    }
    // Connect after seeding the index so the initial state doesn't re-apply.
    connect(m_sleepTimer, QOverload<int>::of(&QComboBox::currentIndexChanged), this,
            [this](int) { applySleepTimer(); });
    audioForm->addRow(tr("Sleep timer"), m_sleepTimer);

    // Stream cache — engine-owned raw-stream disk cache (media.json), not persisted through
    // m_iniPath: seeded from DZMediaCacheMB here and pushed via DZSetMediaCacheMB on OK when it
    // changed; it applies at once (a smaller size removes the oldest unpinned tracks, 0 all).
    m_mediaCache = new QSpinBox;
    m_mediaCache->setRange(0, 65536);          // MB; 0 = cache disabled
    m_mediaCache->setSuffix(tr(" MB"));
    m_mediaCache->setSpecialValueText(tr("Off")); // shown at the minimum (0)
    m_mediaCache->setValue(DZMediaCacheMB());
    m_initialCacheMB = m_mediaCache->value();
    audioForm->addRow(tr("Stream cache (MB), 0 = off"), m_mediaCache);
    {
        auto *cacheHint = new QLabel(tr("Keeps the streams you play on disk so they don't download "
                                        "again. A change applies at once."));
        cacheHint->setWordWrap(true);
        setType(cacheHint, Type::Caption);
        audioForm->addRow(QString(), cacheHint);
    }
    // Unplayed tracks' age, the folder and Clear: applied at once (engine-owned).
    {
        auto *age = new QComboBox;
        static const int ages[] = {0, 7, 30, 90, 180};
        for (int d : ages)
            age->addItem(d == 0 ? tr("Any age") : tr("%n day(s)", "", d), d);
        const int cur = age->findData(DZMediaCacheMaxAgeDays());
        age->setCurrentIndex(cur < 0 ? 0 : cur);
        connect(age, &QComboBox::currentIndexChanged, this, [age](int) { DZSetMediaCacheMaxAgeDays(age->currentData().toInt()); });
        audioForm->addRow(tr("Remove unplayed tracks after"), age);
        auto *dirRow = new QHBoxLayout;
        const QString dir = QJsonDocument::fromJson(takeJson(DZMediaCacheStatsJSON())).object().value("dir").toString();
        auto *dirLabel = new QLabel(dir.isEmpty() ? tr("Default folder") : dir);
        dirLabel->setWordWrap(true);
        auto *choose = new QPushButton(tr("Choose…"));
        connect(choose, &QPushButton::clicked, this, [this, dirLabel] {
            const QString d = QFileDialog::getExistingDirectory(this, tr("Cache folder"), dirLabel->text());
            if (d.isEmpty())
                return;
            QPointer<QLabel> lp(dirLabel);
            QPointer<SettingsDialog> self(this);
            QThreadPool::globalInstance()->start([lp, self, d] {
                const QByteArray db = d.toUtf8();
                const QString err = QJsonDocument::fromJson(takeJson(DZSetMediaCacheDir(const_cast<char *>(db.constData()))))
                                        .object().value("error").toString();
                QMetaObject::invokeMethod(qApp, [lp, self, d, err] {
                    if (!err.isEmpty() && self)
                        QMessageBox::warning(self, tr("Cache folder"), err);
                    else if (lp)
                        lp->setText(d);
                }, Qt::QueuedConnection);
            });
        });
        dirRow->addWidget(dirLabel, 1);
        dirRow->addWidget(choose);
        audioForm->addRow(tr("Cache folder"), dirRow);
        auto *clear = new QPushButton(tr("Clear cache"));
        connect(clear, &QPushButton::clicked, this, [this, clear] {
            clear->setEnabled(false);
            QPointer<SettingsDialog> self(this);
            QPointer<QPushButton> cp(clear);
            QThreadPool::globalInstance()->start([self, cp] {
                const int ok = DZClearMediaCache(0);
                QMetaObject::invokeMethod(qApp, [self, cp, ok] {
                    if (cp) {
                        cp->setEnabled(true);
                        cp->setText(ok == 1 ? tr("Cache cleared") : tr("Clear cache"));
                    }
                    if (ok != 1 && self)
                        QMessageBox::warning(self, tr("Clear cache"), tr("Try again later."));
                }, Qt::QueuedConnection);
            });
        });
        audioForm->addRow(QString(), clear);
    }
    root->addWidget(audioBox);

    // ---- Downloads ----
    // The destination folder for track downloads is engine-owned state
    // (DZDownloadDir / DZSetDownloadDir), not persisted through m_iniPath — it's
    // seeded from the engine here and pushed back on OK (see save()). An empty
    // field means "use the engine's shared default folder".
    auto *dlBox  = new QGroupBox(tr("Downloads"));
    auto *dlForm = new QFormLayout(dlBox);
    m_downloadDir = new QLineEdit;
    m_downloadDir->setPlaceholderText(tr("Default folder"));
    if (char *d = DZDownloadDir()) {
        m_downloadDir->setText(QString::fromUtf8(d));
        DZFree(d);
    }
    m_initialDownloadDir = m_downloadDir->text().toUtf8();
    auto *dlBrowse = new QPushButton(tr("Browse…"));
    connect(dlBrowse, &QPushButton::clicked, this, [this] {
        const QString dir = QFileDialog::getExistingDirectory(
            this, tr("Choose download folder"), m_downloadDir->text());
        if (!dir.isEmpty())
            m_downloadDir->setText(dir);
    });
    auto *dlRow = new QHBoxLayout;
    dlRow->addWidget(m_downloadDir, 1);
    dlRow->addWidget(dlBrowse);
    dlForm->addRow(tr("Download folder"), dlRow);
    auto *jobs = new QPushButton(tr("Downloads…"));
    connect(jobs, &QPushButton::clicked, this, [this] { emit downloadsRequested(this); });
    dlForm->addRow(QString(), jobs);
    root->addWidget(dlBox);

    // ---- Offline: the mode, the music kept on this computer ----
    {
        auto *box = new QGroupBox(tr("Offline"));
        auto *v = new QVBoxLayout(box);
        auto *mode = new QCheckBox(tr("Offline mode"));
        mode->setChecked(DZOfflineMode() == 1);
        connect(mode, &QCheckBox::toggled, this, [this](bool on) { emit offlineModeChanged(on); });
        v->addWidget(mode);
        auto *line = new QLabel(engineLine("setOfflineLine"));
        line->setWordWrap(true);
        line->setEnabled(false);
        v->addWidget(line);
        auto *music = new QPushButton(tr("Offline music…"));
        connect(music, &QPushButton::clicked, this, [this] { emit offlineMusicRequested(this); });
        v->addWidget(music, 0, Qt::AlignLeft);
        root->addWidget(box);
    }

    // ---- Account: explicit content, one player at a time; the app's language and theme ----
    {
        auto *box = new QGroupBox(tr("Account"));
        auto *form = new QFormLayout(box);
        const QJsonObject ex = QJsonDocument::fromJson(takeJson(DZExplicitJSON())).object();
        const QJsonArray levels = ex.value("available").toArray();
        if (!levels.isEmpty()) {
            auto *combo = new QComboBox;
            for (const QJsonValue &l : levels) {
                const QString id = l.toString();
                combo->addItem(id == QLatin1String("explicit_hide") ? tr("Hide explicit content")
                               : id == QLatin1String("explicit_no_recommendation") ? tr("Don't recommend explicit content")
                                                                                   : tr("Show explicit content"),
                               id);
            }
            const int cur = combo->findData(ex.value("level").toString());
            combo->setCurrentIndex(cur < 0 ? 0 : cur);
            combo->setEnabled(!ex.contains("canEdit") || ex.value("canEdit").toBool());
            connect(combo, &QComboBox::currentIndexChanged, this, [this, combo](int) {
                const QByteArray level = combo->currentData().toString().toUtf8();
                QPointer<SettingsDialog> self(this);
                QThreadPool::globalInstance()->start([self, level] {
                    const int ok = DZSetExplicitLevel(const_cast<char *>(level.constData()));
                    QMetaObject::invokeMethod(qApp, [self, ok] {
                        if (ok != 1 && self)
                            QMessageBox::warning(self, tr("Explicit content"), tr("Try again later."));
                    }, Qt::QueuedConnection);
                });
            });
            form->addRow(tr("Explicit content"), combo);
        }
        auto *one = new QCheckBox(tr("One player at a time"));
        one->setChecked(DZSingleDevice() == 1);
        connect(one, &QCheckBox::toggled, this, [](bool on) { DZSetSingleDevice(on ? 1 : 0); });
        form->addRow(QString(), one);
        // The languages the app ships, each in its own name; "" follows the system.
        static const char *const langs[][2] = {{"en", "English"}, {"ar", "العربية"}, {"de", "Deutsch"}, {"es", "Español"},
                                               {"fr", "Français"}, {"he", "עברית"}, {"hi", "हिन्दी"}, {"ru", "Русский"},
                                               {"sq", "Shqip"}, {"zh_CN", "中文（简体）"}};
        auto *lang = new QComboBox;
        lang->addItem(tr("System"), QString());
        for (const auto &l : langs)
            lang->addItem(QString::fromUtf8(l[1]), QString::fromLatin1(l[0]));
        const QSettings ini = openIni(m_iniPath);
        const int li = lang->findData(ini.value(kKeyLanguage).toString());
        lang->setCurrentIndex(li < 0 ? 0 : li);
        connect(lang, &QComboBox::currentIndexChanged, this, [this, lang](int) {
            QSettings s = openIni(m_iniPath);
            s.setValue(kKeyLanguage, lang->currentData().toString());
            m_restartNote->show();
        });
        form->addRow(tr("Language"), lang);
        auto *theme = new QComboBox;
        theme->addItem(tr("System"), QString());
        theme->addItem(tr("Light"), QStringLiteral("light"));
        theme->addItem(tr("Dark"), QStringLiteral("dark"));
        const int ti = theme->findData(ini.value(kKeyTheme).toString());
        theme->setCurrentIndex(ti < 0 ? 0 : ti);
        connect(theme, &QComboBox::currentIndexChanged, this, [this, theme](int) {
            QSettings s = openIni(m_iniPath);
            s.setValue(kKeyTheme, theme->currentData().toString());
            m_restartNote->show();
        });
        form->addRow(tr("Theme"), theme);
        m_restartNote = new QLabel(tr("The language and theme change at the next start."));
        m_restartNote->setWordWrap(true);
        m_restartNote->hide();
        form->addRow(QString(), m_restartNote);
        root->addWidget(box);
    }

    // ---- Ads (Free accounts only) ----
    // Reporting plays is what credits artists and drives Deezer Free's ads;
    // disabling it removes the ads but stops play-reporting. Engine-owned and
    // persisted (DZAdsDisabled / DZSetAdsDisabled), applied on OK. Premium
    // accounts have no ads, so the whole group is omitted for them.
    if (!premium) {
        auto *adsBox = new QGroupBox(tr("Play reporting"));
        auto *adsLay = new QVBoxLayout(adsBox);
        m_disableAds = new QCheckBox(tr("Don't report my plays"));
        m_disableAds->setChecked(DZAdsDisabled() != 0);
        adsLay->addWidget(m_disableAds);
        auto *adsHint = new QLabel(engineLine("setReportOffLine"));
        adsHint->setWordWrap(true);
        setType(adsHint, Type::Caption);
        adsLay->addWidget(adsHint);
        root->addWidget(adsBox);
    }

    // ---- Equalizer ----
    // Talks to the engine directly and applies on every change: the DSP,
    // persistence (eq.json, debounced engine-side) and preset tables all live
    // in the core, so the dialog only mirrors DZEQJSON and pushes edits via
    // DZSetEQJSON. The group's own checkbox is the EQ on/off switch — Qt
    // greys out the contents when it's unchecked, mono stays in Audio above.
    m_eqBox = new QGroupBox(tr("Equalizer"));
    m_eqBox->setCheckable(true);
    auto *eqLay = new QVBoxLayout(m_eqBox);

    auto *eqPresetRow = new QHBoxLayout;
    eqPresetRow->addWidget(new QLabel(tr("Preset")));
    m_eqPreset = new QComboBox; // populated from the core's list by refreshEQ()
    eqPresetRow->addWidget(m_eqPreset, 1);
    eqLay->addLayout(eqPresetRow);

    // Ten vertical band sliders with the center frequency underneath. Slider
    // units are dB × 10 so preset gains like 2.5 dB land exactly; band labels
    // come from the core's "bands" table rather than being hardcoded here.
    const QJsonArray eqBandHz =
        QJsonDocument::fromJson(takeJson(DZEQJSON())).object().value("bands").toArray();
    auto *eqBandsRow = new QHBoxLayout;
    for (int i = 0; i < kEQBands; ++i) {
        auto *sl = new QSlider(Qt::Vertical);
        sl->setRange(-120, 120); // ±12 dB
        sl->setPageStep(10);     // 1 dB
        sl->setTickPosition(QSlider::TicksBothSides);
        sl->setTickInterval(60); // marks every 6 dB, including one at 0
        sl->setMinimumHeight(110);
        m_eqSliders[i] = sl;

        auto *hz = new QLabel(eqBandLabel(eqBandHz.at(i).toDouble()));
        hz->setAlignment(Qt::AlignHCenter);
        setType(hz, Type::Caption);

        auto *col = new QVBoxLayout;
        col->addWidget(sl, 1, Qt::AlignHCenter);
        col->addWidget(hz);
        eqBandsRow->addLayout(col);

        // valueChanged fires per pixel while dragging — mark the band dirty
        // and let the 33 ms timer coalesce the engine calls (~30/s max).
        connect(sl, &QSlider::valueChanged, this, [this, i, sl](int v) {
            sl->setToolTip(tr("%1 dB").arg(v / 10.0));
            if (m_eqLoading)
                return;
            // A manual band edit flips the engine's preset to "custom";
            // mirror that locally without re-firing the preset handler.
            m_eqLoading = true;
            m_eqPreset->setCurrentIndex(m_eqCustomIdx);
            m_eqLoading = false;
            m_eqDirtyBands.insert(i);
            if (!m_eqFlush->isActive())
                m_eqFlush->start();
        });
    }
    eqLay->addLayout(eqBandsRow);

    // Preamp: output trim under the bands, same ±12 dB range and dB×10 units.
    auto *eqPreampRow = new QHBoxLayout;
    eqPreampRow->addWidget(new QLabel(tr("Preamp")));
    m_eqPreamp = new QSlider(Qt::Horizontal);
    m_eqPreamp->setRange(-120, 120);
    m_eqPreamp->setPageStep(10);
    m_eqPreamp->setTickPosition(QSlider::TicksBelow);
    m_eqPreamp->setTickInterval(60);
    eqPreampRow->addWidget(m_eqPreamp, 1);
    eqLay->addLayout(eqPreampRow);
    root->addWidget(m_eqBox);

    m_eqFlush = new QTimer(this);
    m_eqFlush->setSingleShot(true);
    m_eqFlush->setInterval(33);
    connect(m_eqFlush, &QTimer::timeout, this, &SettingsDialog::flushEQ);
    // Don't lose the last ≤33 ms of a drag if the dialog closes mid-flight.
    connect(this, &QDialog::finished, this, [this](int) { flushEQ(); });

    // Seed every EQ control (including the mono checkbox above) from the
    // engine — another client may have changed the state since last time.
    refreshEQ();

    connect(m_eqBox, &QGroupBox::toggled, this, [this](bool on) {
        if (!m_eqLoading)
            sendEQ({{QStringLiteral("enabled"), on}});
    });
    connect(m_eqPreset, QOverload<int>::of(&QComboBox::currentIndexChanged), this,
            [this](int idx) {
        if (m_eqLoading || idx == m_eqCustomIdx)
            return; // "Custom" is a state the engine flips to, not a command
        m_eqDirtyBands.clear(); // stale band edits must not overwrite the preset
        sendEQ({{QStringLiteral("preset"), m_eqPreset->itemData(idx).toString()}});
        refreshEQ(); // the preset changed all ten gains — mirror them
    });
    connect(m_eqPreamp, &QSlider::valueChanged, this, [this](int v) {
        m_eqPreamp->setToolTip(tr("%1 dB").arg(v / 10.0));
        if (m_eqLoading)
            return;
        m_eqPreampDirty = true;
        if (!m_eqFlush->isActive())
            m_eqFlush->start();
    });

    // ---- Behavior ----
    auto *behBox  = new QGroupBox(tr("Behavior"));
    auto *behLay  = new QVBoxLayout(behBox);
    m_tray = new QCheckBox(tr("Keep playing in the background "
                                          "(close to tray)"));
    m_tray->setChecked(loadCloseToTray(m_iniPath));
    auto *hint = new QLabel(tr(
        "When enabled, closing the window hides it to the system tray and the "
        "music keeps playing. Use the tray icon to restore or quit."));
    hint->setWordWrap(true);
    setType(hint, Type::Caption);
    behLay->addWidget(m_tray);
    behLay->addWidget(hint);
    m_trackNotify = new QCheckBox(tr("Show a notification when the track changes while the window is in the background"));
    m_trackNotify->setChecked(loadTrackNotify(m_iniPath));
    behLay->addWidget(m_trackNotify);
    root->addWidget(behBox);

    // ---- Private session, Smart downloads, Scrobbling (every app's order) ----
    auto *listenBox  = new QGroupBox(tr("Listening"));
    auto *listenForm = new QFormLayout(listenBox);
    auto *privateBox = new QCheckBox(tr("Private session"));
    privateBox->setChecked(DZPrivate() != 0);
    connect(privateBox, &QCheckBox::toggled, this, &SettingsDialog::privateChanged);
    listenForm->addRow(QString(), privateBox);
    auto *privateDesc = new QLabel(engineLine("setPrivateLine"));
    privateDesc->setWordWrap(true);
    privateDesc->setEnabled(false); // the theme's secondary text
    listenForm->addRow(QString(), privateDesc);
    auto *smart = new QComboBox;
    static const int smartCounts[] = {0, 50, 100, 250, 500};
    for (int n : smartCounts)
        smart->addItem(n == 0 ? tr("Off") : tr("%n track(s)", "", n));
    for (int i = 0; i < 5; ++i)
        if (smartCounts[i] == DZSmartDownloads())
            smart->setCurrentIndex(i);
    connect(smart, &QComboBox::currentIndexChanged, this, [](int i) { DZSetSmartDownloads(smartCounts[qBound(0, i, 4)]); });
    listenForm->addRow(tr("Keep my newest liked tracks offline"), smart);
    root->addWidget(listenBox);
    root->addWidget(buildScrobbleBox());

    // ---- The AI-music filter: the account's, read and set on a worker; a refused change goes back ----
    auto *aiBox = new QGroupBox(tr("Manage AI content"));
    auto *aiLay = new QVBoxLayout(aiBox);
    auto *aiFilter = new QCheckBox(tr("Hide AI-generated music from search results"));
    aiFilter->setEnabled(false); // until the account's state is read
    aiLay->addWidget(aiFilter);
    auto *aiDesc = new QLabel(tr("AI-generated music is excluded from Flow, mixes, and Deezer playlists."));
    aiDesc->setWordWrap(true);
    aiDesc->setEnabled(false); // the theme's secondary text
    aiLay->addWidget(aiDesc);
    root->addWidget(aiBox);
    QPointer<QCheckBox> ai(aiFilter);
    QThreadPool::globalInstance()->start([ai] {
        const int on = DZAIFilter();
        QMetaObject::invokeMethod(qApp, [ai, on] {
            if (!ai || on < 0)
                return;
            const QSignalBlocker quiet(ai.data());
            ai->setChecked(on == 1);
            ai->setEnabled(true);
        }, Qt::QueuedConnection);
    });
    connect(aiFilter, &QCheckBox::toggled, this, [ai](bool on) {
        QThreadPool::globalInstance()->start([ai, on] {
            const bool ok = DZSetAIFilter(on ? 1 : 0) == 1;
            QMetaObject::invokeMethod(qApp, [ai, ok, on] {
                if (ok || !ai)
                    return;
                const QSignalBlocker quiet(ai.data());
                ai->setChecked(!on);
            }, Qt::QueuedConnection);
        });
    });

    // ---- Remote control ----
    // Unlike the groups above, this talks to the engine directly and applies
    // on every change (it's toggling a live server, not a playback setting).
    auto *remoteBox  = new QGroupBox(tr("Remote control"));
    auto *remoteForm = new QFormLayout(remoteBox);

    m_ctrlEnable = new QCheckBox(tr("Enable remote control"));
    remoteForm->addRow(QString(), m_ctrlEnable);

    m_ctrlLan = new QCheckBox(tr("Allow on local network (LAN)"));
    remoteForm->addRow(QString(), m_ctrlLan);

    m_ctrlToken = new QLineEdit;
    m_ctrlToken->setPlaceholderText(tr("None"));
    remoteForm->addRow(tr("Access token"), m_ctrlToken);

    m_phoneRemote = new QCheckBox(tr("Enable phone remote"));
    remoteForm->addRow(QString(), m_phoneRemote);

    auto text = [](const char *key) {
        const QByteArray loc = QLocale().name().toUtf8();
        return QString::fromUtf8(takeJson(DZText(const_cast<char *>(key), const_cast<char *>(loc.constData()))));
    };
    auto *pairing = new QCheckBox(text("setPairing"));
    pairing->setChecked(DZRequirePairing() == 1);
    connect(pairing, &QCheckBox::toggled, this, [](bool on) { DZSetRequirePairing(on ? 1 : 0); });
    remoteForm->addRow(QString(), pairing);
    auto *pairingHint = new QLabel(text("setPairingLine"));
    pairingHint->setWordWrap(true);
    setType(pairingHint, Type::Caption);
    remoteForm->addRow(pairingHint);
    auto *pairDevice = new QPushButton(text("pairDevice"));
    connect(pairDevice, &QPushButton::clicked, this, [this, title = pairDevice->text()] {
        const QByteArray loc = QLocale().name().toUtf8();
        const QJsonObject host = QJsonDocument::fromJson(takeJson(DZPairingHostJSON(const_cast<char *>(loc.constData())))).object();
        QMessageBox box(QMessageBox::NoIcon, title, host.value("text").toString(), QMessageBox::Close, this);
        const QString forget = host.value("forget").toString();
        QPushButton *end = forget.isEmpty() ? nullptr : box.addButton(forget, QMessageBox::DestructiveRole);
        box.exec();
        if (end && box.clickedButton() == end)
            DZForgetPairedDevices();
    });
    remoteForm->addRow(QString(), pairDevice);

    auto *remoteHint = new QLabel(tr(
        "Lets another Purple Disc app or your phone control playback over the "
        "network."));
    remoteHint->setWordWrap(true);
    setType(remoteHint, Type::Caption);
    remoteForm->addRow(remoteHint);
    root->addWidget(remoteBox);

    // Seed both controls from the engine's current state.
    {
        const QJsonObject cfg =
            QJsonDocument::fromJson(takeJson(DZControlConfigJSON())).object();
        m_ctrlEnable->setChecked(cfg.value("enabled").toBool());
        m_ctrlLan->setChecked(cfg.value("lan").toBool());
        m_ctrlToken->setText(cfg.value("token").toString());
        m_appliedCtrlEnable = m_ctrlEnable->isChecked();
        m_appliedCtrlLan    = m_ctrlLan->isChecked();
        m_appliedCtrlToken  = m_ctrlToken->text();
    }
    m_ctrlLan->setEnabled(m_ctrlEnable->isChecked());
    m_ctrlToken->setEnabled(m_ctrlEnable->isChecked());
    {
        const QJsonObject info =
            QJsonDocument::fromJson(takeJson(DZWebRemoteInfoJSON())).object();
        m_phoneRemote->setChecked(info.value("enabled").toBool());
    }

    // Apply live on every change — no need to wait for OK.
    connect(m_ctrlEnable, &QCheckBox::toggled, this, [this](bool on) {
        m_ctrlLan->setEnabled(on);
        m_ctrlToken->setEnabled(on);
        applyControlConfig();
    });
    connect(m_ctrlLan, &QCheckBox::toggled, this, [this] { applyControlConfig(); });
    connect(m_ctrlToken, &QLineEdit::editingFinished, this, [this] { applyControlConfig(); });
    connect(m_phoneRemote, &QCheckBox::toggled, this,
            [](bool on) { DZWebRemoteSetEnabled(on ? 1 : 0); });

    // ---- About ----
    // On-demand release check (mirrors the background one MainWindow runs at
    // startup): never blocks, never downloads/installs anything — Download just
    // opens the GitHub release page in the browser.
    auto *aboutBox = new QGroupBox(tr("About"));
    auto *aboutLay = new QVBoxLayout(aboutBox);
    auto *updRow   = new QHBoxLayout;
    m_checkUpdatesBtn = new QPushButton(tr("Check for updates"));
    updRow->addWidget(m_checkUpdatesBtn);
    m_updateResult = new QLabel;
    m_updateResult->setWordWrap(true);
    updRow->addWidget(m_updateResult, 1);
    m_updateDownloadBtn = new QPushButton(tr("Download"));
    m_updateDownloadBtn->hide();
    updRow->addWidget(m_updateDownloadBtn);
    aboutLay->addLayout(updRow);
    root->addWidget(aboutBox);

    connect(m_checkUpdatesBtn, &QPushButton::clicked, this, &SettingsDialog::checkForUpdates);
    connect(m_updateDownloadBtn, &QPushButton::clicked, this, [this] {
        if (!m_updateUrl.isEmpty())
            QDesktopServices::openUrl(QUrl(m_updateUrl));
    });

    auto *buttons = new QDialogButtonBox(QDialogButtonBox::Ok | QDialogButtonBox::Cancel);
    // Deezer-purple accent on the default action.
    buttons->button(QDialogButtonBox::Ok)->setStyleSheet(
        QStringLiteral("QPushButton{background:#A238FF;color:white;"
                       "padding:5px 16px;border-radius:6px;}"));
    // Sign out (MainWindow::signOut asks first); in MainWindow's catalog with its question.
    auto *signOut = buttons->addButton(QCoreApplication::translate("MainWindow", "Sign out"), QDialogButtonBox::DestructiveRole);
    connect(signOut, &QPushButton::clicked, this, [this] { reject(); emit signOutRequested(); });
    outer->addWidget(buttons);

    connect(buttons, &QDialogButtonBox::accepted, this, [this] {
        if (save())
            accept(); // a folder refused keeps the dialog open, with its reason
    });
    connect(buttons, &QDialogButtonBox::rejected, this, &QDialog::reject);
}

bool SettingsDialog::save() {
    // The download folder first: one the engine refuses keeps the dialog open, nothing applied.
    // Engine-owned (not persisted through m_iniPath); empty text resets it to the shared default.
    const QByteArray dlDir = m_downloadDir->text().toUtf8();
    if (dlDir != m_initialDownloadDir && DZSetDownloadDir(const_cast<char *>(dlDir.constData())) != 1) {
        QMessageBox::warning(this, tr("Download folder"), tr("That folder can't be used for downloads. Choose another one."));
        return false;
    }

    const int     level = m_quality->currentData().toInt();
    const bool    rg    = m_replayGain->isChecked();
    const bool    tray  = m_tray->isChecked();
    const bool    notify = m_trackNotify->isChecked();
    const QString dev   = m_device->currentData().toString();
    const bool    gap   = m_gapless->isChecked();
    const int     xf    = m_crossfade->currentData().toInt();

    // This app's own settings; the rest are the engine's, applied only when they changed here.
    QSettings s = openIni(m_iniPath);
    s.setValue(kKeyTray, tray);
    s.setValue(kKeyTrackNotify, notify);
    s.sync();
    DZSetLyricsOther(m_lyricsOther->isChecked() ? 1 : 0);
    DZSetAutoplay(m_autoplay->isChecked() ? 1 : 0);

    if (m_quality->currentIndex() != m_initialQuality)
        emit qualityChanged(level);
    if (rg != (DZReplayGain() != 0))
        emit replayGainChanged(rg);
    emit closeToTrayChanged(tray);
    emit trackNotifyChanged(notify);
    // Re-applying the same output device restarts audio with an audible glitch,
    // so only emit when it actually changed.
    if (dev != m_initialDevice)
        emit outputDeviceChanged(dev);
    if (gap != (DZGapless() != 0))
        emit gaplessChanged(gap);
    if (xf != DZCrossfadeMS())
        emit crossfadeChanged(xf);

    // Stream cache (media.json): only a change, off the GUI thread (a smaller size evicts).
    if (const int mb = m_mediaCache->value(); mb != m_initialCacheMB)
        QThreadPool::globalInstance()->start([mb] { DZSetMediaCacheMB(mb); });

    // Disable-ads is Free-only (m_disableAds is null for Premium) and engine-
    // persisted, so it's pushed straight to the engine here on OK.
    if (m_disableAds)
        DZSetAdsDisabled(m_disableAds->isChecked() ? 1 : 0);

    // The remote-control group already applies itself live on every change;
    // this just catches a token edit still pending when OK is pressed. Only
    // re-apply when something actually differs: DZSetControlConfig restarts
    // the control server, which kills an active Phone Remote session and
    // persists the control API as enabled.
    if (m_ctrlEnable->isChecked() != m_appliedCtrlEnable ||
        m_ctrlLan->isChecked() != m_appliedCtrlLan ||
        m_ctrlToken->text() != m_appliedCtrlToken)
        applyControlConfig();
    return true;
}

void SettingsDialog::applyControlConfig() {
    const bool enabled = m_ctrlEnable->isChecked();
    const QByteArray addr  = m_ctrlLan->isChecked() ? QByteArray(":7654") : QByteArray();
    const QByteArray token = m_ctrlToken->text().toUtf8();
    DZSetControlConfig(enabled ? 1 : 0,
                        const_cast<char *>(addr.constData()),
                        const_cast<char *>(token.constData()));
    m_appliedCtrlEnable = enabled;
    m_appliedCtrlLan    = m_ctrlLan->isChecked();
    m_appliedCtrlToken  = m_ctrlToken->text();
}

// Push the chosen sleep-timer preset to the engine live: >0 minutes counts
// down (auto fade-out), <0 pauses at the end of the current track, 0 cancels.
void SettingsDialog::applySleepTimer() {
    const int v = m_sleepTimer->currentData().toInt();
    if (v > 0)
        DZSetSleepTimer(v, 0);
    else if (v < 0)
        DZSetSleepTimer(0, 1);
    else
        DZCancelSleepTimer();
}

// One partial EQ update: serialize the given keys and hand them to the engine
// (every DZSetEQJSON key is optional). EQ setters are cheap atomics, so this
// is a direct call like the other live-apply groups.
void SettingsDialog::sendEQ(const QJsonObject &o) {
    const QByteArray js = QJsonDocument(o).toJson(QJsonDocument::Compact);
    DZSetEQJSON(const_cast<char *>(js.constData()));
}

// (Re)seed every EQ control from the engine's snapshot — on construction
// (another client may have changed the state) and after a preset pick
// (the preset rewrote all ten gains). m_eqLoading keeps the handlers from
// echoing the seeded values straight back to the engine.
void SettingsDialog::refreshEQ() {
    const QJsonObject eq = QJsonDocument::fromJson(takeJson(DZEQJSON())).object();
    m_eqLoading = true;
    m_eqBox->setChecked(eq.value("enabled").toBool());
    m_eqMono->setChecked(eq.value("mono").toBool());
    m_eqPreamp->setValue(qRound(eq.value("preampDb").toDouble() * 10));
    const QJsonArray gains = eq.value("gainsDb").toArray();
    for (int i = 0; i < kEQBands && i < gains.size(); ++i)
        m_eqSliders[i]->setValue(qRound(gains.at(i).toDouble() * 10));
    // First call also builds the preset list from the core-owned table, plus
    // a trailing "Custom" entry (what the engine reports after a manual edit).
    if (m_eqPreset->count() == 0) {
        const QJsonArray presets = eq.value("presets").toArray();
        for (const QJsonValue &v : presets)
            m_eqPreset->addItem(eqPresetLabel(v.toString()), v.toString());
        m_eqCustomIdx = m_eqPreset->count();
        m_eqPreset->addItem(tr("Custom"), QStringLiteral("custom"));
    }
    const int sel = m_eqPreset->findData(eq.value("preset").toString());
    m_eqPreset->setCurrentIndex(sel < 0 ? m_eqCustomIdx : sel);
    m_eqLoading = false;
}

// Timer-coalesced flush of pending slider edits: one cheap DZSetEQJSON call
// per dirty band (usually just the one being dragged), plus the preamp if it
// moved. Persistence is debounced engine-side — nothing to save here.
void SettingsDialog::flushEQ() {
    for (int i : std::as_const(m_eqDirtyBands))
        sendEQ({{QStringLiteral("band"),
                 QJsonObject{{QStringLiteral("index"), i},
                             {QStringLiteral("gainDb"), m_eqSliders[i]->value() / 10.0}}}});
    m_eqDirtyBands.clear();
    if (m_eqPreampDirty) {
        sendEQ({{QStringLiteral("preampDb"), m_eqPreamp->value() / 10.0}});
        m_eqPreampDirty = false;
    }
}

// On-demand release check: runs DZCheckUpdateJSON off the GUI thread (it hits
// the network) and shows the result inline. Never downloads or installs
// anything — Download just opens the release page in the browser.
void SettingsDialog::checkForUpdates() {
    m_checkUpdatesBtn->setEnabled(false);
    m_updateDownloadBtn->hide();
    m_updateResult->setText(tr("Checking…"));
    m_updateResult->setToolTip(QString());

    // The dialog is a stack local in MainWindow and may be dismissed (OK /
    // Cancel / Escape) — and thus destroyed — before this blocking network
    // check returns. Guard the GUI-thread callback with a QPointer and post it
    // through qApp (which always outlives the dialog) so nothing dereferences a
    // freed dialog: not the queued lambda, and not invokeMethod's receiver.
    QPointer<SettingsDialog> self(this);
    QThreadPool::globalInstance()->start([this, self] {
        const QByteArray j = takeJson(DZCheckUpdateJSON());
        QMetaObject::invokeMethod(qApp, [this, self, j] {
            if (!self)
                return;
            m_checkUpdatesBtn->setEnabled(true);
            const QJsonObject o = QJsonDocument::fromJson(j).object();
            const QString latest = o.value("latest").toString();
            if (o.value("hasUpdate").toBool()) {
                m_updateUrl = o.value("url").toString();
                m_updateResult->setText(
                    tr("Purple Disc %1 is available.").arg(latest));
                m_updateResult->setToolTip(o.value("notes").toString());
                m_updateDownloadBtn->show();
            } else if (!latest.isEmpty()) {
                m_updateResult->setText(tr("You're up to date (%1).").arg(latest));
            } else {
                m_updateResult->setText(
                    tr("Couldn't check for updates — try again later."));
            }
        });
    });
}

// Scrobbling: ListenBrainz's row as the engine reports it (DZScrobbleJSON), taking the user token;
// connected, it names the account, with Disconnect; the service's refusal shows under it. The
// calls run off the UI thread; the engine keeps the session beside arl.txt. Then Last.fm's line:
// Deezer's own connection scrobbles what plays here, set up on the account page.
QWidget *SettingsDialog::buildScrobbleBox() {
    auto *box = new QGroupBox(tr("Scrobbling"));
    auto *form = new QFormLayout(box);
    auto *row = new QHBoxLayout;
    m_scrobbleField = new QLineEdit;
    m_scrobbleField->setPlaceholderText(tr("User token"));
    m_scrobbleState = new QLabel;
    m_scrobbleState->setWordWrap(true);
    m_scrobbleButton = new QPushButton;
    row->addWidget(m_scrobbleField, 1);
    row->addWidget(m_scrobbleState, 1);
    row->addWidget(m_scrobbleButton);
    form->addRow(QStringLiteral("ListenBrainz"), row);
    connect(m_scrobbleButton, &QPushButton::clicked, this, [this] {
        const QByteArray text = m_scrobbleField->text().trimmed().toUtf8();
        const bool drop = m_scrobbleButton->property("connected").toBool();
        m_scrobbleButton->setEnabled(false);
        QPointer<SettingsDialog> self(this);
        QThreadPool::globalInstance()->start([self, text, drop] {
            const QByteArray reply = drop ? takeJson(DZScrobbleDisconnect())
                                          : takeJson(DZScrobbleConnect(const_cast<char *>(text.constData())));
            QMetaObject::invokeMethod(qApp, [self, reply] {
                if (!self)
                    return;
                const QString error = QJsonDocument::fromJson(reply).object().value("error").toString(); // "token": the engine's code for a refused token
                if (!error.isEmpty())
                    QMessageBox::warning(self, tr("Scrobbling"), error == QLatin1String("token") ? tr("That user token was not accepted.") : error);
                self->m_scrobbleField->clear();
                self->m_scrobbleButton->setEnabled(true);
                self->refreshScrobble();
            });
        });
    });
    auto *lastfm = new QHBoxLayout;
    auto *line = new QLabel(engineLine("setLastfmLine"));
    line->setWordWrap(true);
    auto *open = new QPushButton(tr("Open Deezer settings"));
    lastfm->addWidget(line, 1);
    lastfm->addWidget(open);
    form->addRow(QStringLiteral("Last.fm"), lastfm);
    connect(open, &QPushButton::clicked, this, [this] { QDesktopServices::openUrl(QUrl(m_lastfm)); });
    refreshScrobble();
    return box;
}

// The row as the service now stands: the token field, the account, the service's refusal, the
// action.
void SettingsDialog::refreshScrobble() {
    const QJsonObject s = QJsonDocument::fromJson(takeJson(DZScrobbleJSON())).object();
    const QString name = s.value("name").toString(), error = s.value("error").toString();
    m_lastfm = s.value("lastfm").toString();
    const bool connected = !name.isEmpty();
    QString line = connected ? tr("Connected as %1").arg(name) : QString();
    if (!error.isEmpty())
        line = line.isEmpty() ? error : line + QLatin1Char('\n') + error;
    m_scrobbleField->setVisible(!connected);
    m_scrobbleState->setText(line);
    m_scrobbleState->setVisible(!line.isEmpty());
    m_scrobbleButton->setProperty("connected", connected);
    m_scrobbleButton->setText(connected ? tr("Disconnect") : tr("Connect"));
}