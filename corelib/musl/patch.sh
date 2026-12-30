#!/bin/sh
# Make a Go C archive start on musl (Alpine, postmarketOS, Void's musl edition); see start.c.
# Does nothing where the C compiler targets another C library.
# Usage: patch.sh path/to/libdeezercore.a
set -eu
CC=${CC:-cc}
case "$($CC -dumpmachine)" in *musl*) ;; *) exit 0 ;; esac

here=$(cd "$(dirname "$0")" && pwd)
archive=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
ar x "$archive" go.o
objcopy --rename-section .init_array=go_init go.o
$CC -O2 -fPIC -c "$here/start.c" -o start.o
ld -r -o joined.o go.o start.o
mv joined.o go.o
ar r "$archive" go.o
ranlib "$archive"
echo "    musl: the engine starts from corelib/musl/start.c"
