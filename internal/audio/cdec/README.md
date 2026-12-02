C decoders, built through cgo, which every build of the engine has (Android, iOS, the Windows
DLL and the desktop builds).

- minimp3.h: https://github.com/lieff/minimp3, `master` at commit
  b172fd6020124e6dc5fa86d87a80e38da84b7143 (2026-11-22), unchanged. Newer than the last
  tagged release (it has `hdr_is_null_or_tag`, for example). CC0 1.0 (public domain
  dedication).
- dr_flac.h: https://github.com/mackron/dr_libs, `master` at commit
  09e1d68709127b32e74c0029e04198df6ee0b4b2 (2026-11-16), unchanged (v0.13.5 in
  development). Public domain (Unlicense) or MIT No Attribution, at the reader's choice;
  the license text is at the end of the file.
- faad2/: https://github.com/FreewareAdvancedAudio/faad2, tag `2.12.0`, commit
  36dfcbc6bc5d5d9a5646da8f99776bfff20b0370 (2026-11-18). FAAD2 2.12.0 is the NeAACDec API as a
  shim over FAAC's decoder; kept, unchanged: `libfaad/shim.c`, `include/neaacdec.h`, `COPYING`,
  `AUTHORS`. Left out: the frontend, the build files (CMake, Bazel), the tests and `faad.h.in`.
  GNU GPL version 2 or later (`faad2/COPYING`, shipped with every build); the shim keeps FAAD2's
  error table and downmix, hence "Code from FAAD2 is copyright (c) Nero AG, www.nero.com".
- faac/: https://github.com/FreewareAdvancedAudio/faac, tag `faac-3.0.1`, commit
  abe837f95ef10b4c51eb5b4c7723ab5530d3c4e0 (2026-11-26). FAAD2 2.12.0 pins its submodule at
  63f5a05b590b958e263be5a6998de7b8dcfda100, 9 commits earlier: GitHub's compare of the two
  (api.github.com/repos/FreewareAdvancedAudio/faac/compare/63f5a05b...faac-3.0.1, read
  2026-12-01) lists 9 commits, ahead 9, behind 0. Between the two source trees (both downloaded
  and compared here) the decoder and resampler change only their version numbers
  (`FAAD_VERSION_PATCH`, `FAAR_VERSION_PATCH`) and the include of `common/endian.h`, renamed
  `faac_endian.h`. Kept, unchanged: the decoder (`libfaad/`: its `.c`, `.h` and `.inc` files),
  the resampler (`libfaar/`, less `fft_float2.c` and `fft_float2.h`, which only the float
  resampler option builds and includes), the shared code they compile
  (`common/`: `fft.c`, `sbr_tables.c`, `sfb_tables.c` and the headers they and the decoder
  include), `include/faad3.h`, `include/faar.h`, `COPYING`, `AUTHORS`. Left out: the encoder,
  the muxer, the frontends, the build files and the tests. GNU LGPL version 2.1 or later
  (`faac/COPYING`, shipped with every build). Built as FAAD2's bundled build does
  (`CMakeLists.txt:83-131`): each source its own unit (`internal/audio/aac/*.c`), with
  `MAX_CHANNELS=8`, `COMMON_PREFIX=faad_`, `FAAR_WIDE_HIGH`, floating point (FAAD2 2.12.0 dropped fixed
  point).