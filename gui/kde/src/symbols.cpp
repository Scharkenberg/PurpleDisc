#include "symbols.h"

#include <QFile>
#include <QGuiApplication>
#include <QHash>
#include <QIconEngine>
#include <QPainter>
#include <QPainterPath>
#include <QPalette>

#include <algorithm>

namespace {

// An SVG path (the d attribute) without arcs or cubic curves, which the set does not use.
QPainterPath parsePath(const QByteArray &d) {
    QPainterPath path;
    path.setFillRule(Qt::WindingFill);
    qsizetype i = 0;
    auto number = [&d, &i]() -> qreal {
        while (i < d.size() && (d[i] == ' ' || d[i] == ','))
            ++i;
        const qsizetype start = i;
        if (i < d.size() && (d[i] == '-' || d[i] == '+'))
            ++i;
        bool point = false;
        while (i < d.size() && ((d[i] >= '0' && d[i] <= '9') || (d[i] == '.' && !point)))
            point |= d[i++] == '.';
        return d.mid(start, i - start).toDouble();
    };
    char command = 0, last = 0;
    QPointF control;
    while (i < d.size()) {
        if (d[i] == ' ' || d[i] == ',') {
            ++i;
            continue;
        }
        if ((d[i] >= 'a' && d[i] <= 'z') || (d[i] >= 'A' && d[i] <= 'Z'))
            command = d[i++];
        const bool relative = command >= 'a';
        const QPointF at = path.currentPosition(), base = relative ? at : QPointF();
        auto point = [&] { const qreal x = number(); return base + QPointF(x, number()); };
        const char kind = relative ? char(command - 32) : command;
        switch (kind) {
        case 'M': path.moveTo(point()); command = relative ? 'l' : 'L'; break;
        case 'L': path.lineTo(point()); break;
        case 'H': path.lineTo(base.x() + number(), at.y()); break;
        case 'V': path.lineTo(at.x(), base.y() + number()); break;
        case 'Q': control = point(); path.quadTo(control, point()); break;
        case 'T':
            control = last == 'Q' || last == 'T' ? 2 * at - control : at;
            path.quadTo(control, point());
            break;
        case 'Z': path.closeSubpath(); break;
        default: return path;
        }
        last = kind;
    }
    return path;
}

const QPainterPath &shape(const QString &file) {
    static QHash<QString, QPainterPath> parsed;
    auto it = parsed.find(file);
    if (it == parsed.end()) {
        QFile f(QStringLiteral(":/symbols/%1.svg").arg(file));
        const QByteArray svg = f.open(QIODevice::ReadOnly) ? f.readAll() : QByteArray();
        const qsizetype start = svg.indexOf(" d=\"") + 4;
        it = parsed.insert(file, parsePath(svg.mid(start, svg.indexOf('"', start) - start)));
    }
    return *it;
}

// Draws a symbol in the given color, else the palette's text color of the moment.
class SymbolEngine : public QIconEngine {
public:
    SymbolEngine(const QString &file, const QColor &color) : m_file(file), m_color(color) {}

    void paint(QPainter *p, const QRect &rect, QIcon::Mode mode, QIcon::State) override {
        const QPalette pal = QGuiApplication::palette();
        const QColor color = mode == QIcon::Disabled ? pal.color(QPalette::Disabled, QPalette::WindowText)
                             : m_color.isValid()     ? m_color
                             : mode == QIcon::Selected ? pal.color(QPalette::HighlightedText)
                                                       : pal.color(QPalette::WindowText);
        const qreal side = std::min(rect.width(), rect.height());
        p->save();
        p->setRenderHint(QPainter::Antialiasing);
        p->translate(rect.x() + (rect.width() - side) / 2, rect.y() + (rect.height() - side) / 2);
        p->scale(side / 800, side / 800); // the files' view box: 80 -880 800 800
        p->translate(-80, 880);
        p->fillPath(shape(m_file), color);
        p->restore();
    }

    QPixmap pixmap(const QSize &size, QIcon::Mode mode, QIcon::State state) override {
        QPixmap pm(size);
        pm.fill(Qt::transparent);
        QPainter p(&pm);
        paint(&p, QRect(QPoint(), size), mode, state);
        return pm;
    }

    QIconEngine *clone() const override { return new SymbolEngine(*this); }

private:
    QString m_file;
    QColor m_color;
};

} // namespace

QIcon symbol(const QString &name, const QColor &color) {
    return QIcon(new SymbolEngine(name, color));
}
