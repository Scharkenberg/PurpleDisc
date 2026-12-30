# Symbols

The KDE app's icons, and the GNOME app's where the icon theme lacks one: from Google's
[Material Symbols](https://github.com/google/material-design-icons) (rounded, 20 px; Apache License
2.0, `Symbols-LICENSE.txt`), with the empty margin cut to the view box `80 -880 800 800`.

`gui/gnome/data/purpledisc.gresource.xml` and `gui/kde/resources.qrc` embed them;
`gui/kde/src/symbols.cpp` reads the path and draws it, so a new file needs that view box and a path
without arcs or cubic curves.
