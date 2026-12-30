#pragma once
// The type ramp of every page, from the app's font (Inter at the system's size): page titles,
// section titles and captions in the proportions the other apps use (28, 17 and 13 to a body
// of 15), titles semibold.
#include <QFont>
#include <QWidget>

enum class Type { Page, Section, Caption };

inline void setType(QWidget *w, Type t) {
    QFont f = w->font();
    const qreal scale = t == Type::Page ? 1.87 : t == Type::Section ? 1.13 : 0.87;
    if (f.pointSizeF() > 0)
        f.setPointSizeF(f.pointSizeF() * scale);
    else
        f.setPixelSize(qMax(1, qRound(f.pixelSize() * scale)));
    if (t != Type::Caption)
        f.setWeight(QFont::DemiBold);
    w->setFont(f);
}
