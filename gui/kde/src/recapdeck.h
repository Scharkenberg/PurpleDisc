// My Deezer Year and My Deezer Month, drawn from the engine's slides (DZRecapYearJSON,
// DZRecapMonthJSON). The year is a deck that moves on by itself (Pause, Mute, Next and Previous by
// button, click or arrow keys) with each slide's music as its 30-second preview at half volume;
// the month is one scrolling page of sections whose tracks play and artists open.
#pragma once

#include <QDialog>
#include <QImage>
#include <QJsonArray>
#include <QJsonObject>
#include <functional>

class QAudioOutput;
class QHBoxLayout;
class QLabel;
class QMediaPlayer;
class QPushButton;
class QScrollArea;
class QResizeEvent;
class QTimer;
class QToolButton;
class QVBoxLayout;

class RecapDeck : public QDialog {
public:
    // What the deck asks of the window: a picture (fetched off the GUI thread, scaled to size) and
    // a Deezer link opened in the app or the browser.
    struct Host {
        std::function<void(const QString &url, QSize size, std::function<void(const QImage &)> apply)> picture;
        std::function<void(const QString &link)> open;
    };

    // month: a month's page (year, monthNo); else the year's deck.
    RecapDeck(bool month, int year, int monthNo, Host host, QWidget *parent);
    ~RecapDeck() override;

protected:
    bool eventFilter(QObject *o, QEvent *e) override;
    void resizeEvent(QResizeEvent *e) override;

private:
    void load();
    void loaded(const QJsonObject &reply);
    void failed(const QString &kind);
    void showSlide(int i);
    void step(int by);
    void tick();
    void progress();
    void setButtons();
    void playSound(const QString &sound);
    void stopSound();
    QWidget *slide(const QJsonObject &s, bool large);
    QWidget *picture(const QString &url, int side, bool round);
    QWidget *rows(const QJsonArray &rows, bool figures);
    void clear();

    bool m_month;
    int m_year, m_monthNo;
    Host m_host;
    QJsonArray m_slides;
    QList<int> m_chapters;
    int m_at = 0;
    double m_elapsed = 0;
    bool m_paused = false, m_muted = false, m_opened = false;
    bool m_compact = false; // a narrow or short window: the type a step down, smaller pictures
    QString m_sound, m_web;
    int m_soundGen = 0;
    QScrollArea *m_scroll = nullptr;
    QWidget *m_body = nullptr;
    QVBoxLayout *m_bodyLayout = nullptr;
    QHBoxLayout *m_segments = nullptr, *m_actions = nullptr;
    QToolButton *m_pause = nullptr, *m_mute = nullptr;
    QTimer *m_timer = nullptr;
    QMediaPlayer *m_player = nullptr;
    QAudioOutput *m_audio = nullptr;
};

// DZRecapOpened (opened) or DZRecapClosed on one ordered worker, for the deck and the web pages.
void recapSignal(bool opened);

// One of Deezer's channels ("channels/mydeezeryear") in its own window.
void showChannel(const QString &page, RecapDeck::Host host, QWidget *parent);
