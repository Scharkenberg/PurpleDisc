#pragma once
#include <QColor>
#include <QIcon>
#include <QString>

// An icon of the app's own set (a file name in assets/symbols), in the given color, else in the
// text's. Not the desktop's icon theme: outside Plasma most lack half of these.
QIcon symbol(const QString &name, const QColor &color = {});
