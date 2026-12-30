# Packing with UPX

Purple Disc packs its engine libraries and its terminal app with
[UPX](https://upx.github.io). The apps' own executables stay unpacked.

| What | Command |
| --- | --- |
| Every shared library the apps load (`libdeezercore.dll`, the Linux backends; `libgojni.so` on arm64 only, with `--android-shlib`) | `upx -q --best --lzma <file>` |
| Terminal app (Windows, Linux) | `upx -q --ultra-brute --lzma <file>` |

`--best --lzma` is the owner's choice for libraries (2026-12-08): on the Windows engine
it is 9 KB larger than `--ultra-brute --lzma` and packs in 6 s instead of 107 s.

## Rules

- Strip first (`-ldflags "-s -w"` for Go, `strip` for C and C++). UPX does not strip.
- Pack before signing. Packing a signed file breaks its signature.
- Pack at the release step only, never the file a debugger or test run uses.
- Check the result: `upx -t <file>`, then load it once in its app.
- A packed library takes 0.1 to 0.3 s to unpack when it is loaded. No app pays that on
  its UI thread or before its first frame: the app starts the load on a background
  thread as its first action, so the unpacking runs while the window, or on Android the
  splash screen, comes up. The first engine call waits for that load.
- A library that is the UI itself (the Linux backends behind the launcher) cannot load
  in the background; its unpacking time is measured before it ships packed.
- Leave these out: `--overlay=strip`, `--compress-icons=3` (Explorer loses the icon),
  `--force-macos` and any `--force`. `--strip-relocs` fails on the Go executables.
- UPX reads the `UPX` environment variable as options. A script that needs the path
  takes it from `UPX_EXE`, else from `PATH`.
- The workflows get UPX from `.github/actions/setup-upx`: one pinned release for every
  runner, checked by SHA-256. A new UPX release is changed there only. A local build uses
  whatever `UPX_EXE` names.

## Libraries

Measured with UPX 5.3.1 on the 4.0.0 build unless marked otherwise.

| Library | Result |
| --- | --- |
| Windows engine `libdeezercore.dll` | 13.2 MB to 4.3 MB (`build.ps1 -Installer`, `upx -t` passes). Loads and resolves its exports in 370 to 550 ms instead of 3 to 4 ms (the first loads after a build took 2.9 to 3.6 s; likely antivirus scanning the new file, not confirmed); about 12 MB more private memory. `Program.Main` starts the load on a thread-pool thread first thing. |
| Android engine `libgojni.so` | arm64: packed in releases (`--best --lzma --android-shlib`); on the owner's phone it starts, plays and pauses [M]. x86_64: not packed, it does not load. UPX takes it once the build links a `DT_INIT` entry (`mobile/upx_init_android.go`, `-Wl,-init=pd_upx_init`), and the APK shrinks by 3.4 MB (arm64, 14.3 to 10.9 MB; the libraries are stored uncompressed). But Android's linker refuses the packed file ("has invalid e_shstrndx", Android 16) unless UPX keeps the section headers (`--android-shlib`). With them it loads into UPX's unpacker, which crashes: SIGTRAP on Android 16 and SIGSEGV on Android 7 (x86_64 emulators), with or without Android's packed relocations. The Gradle step packs arm64 only. 16 KB pages: `llvm-readelf -lW` on the packed arm64 file shows its three LOAD segments aligned to 0x4000, each offset congruent to its address modulo 16 KB, as in the unpacked file [M, 2026-12-08]; not yet run on a 16 KB page device. |
| Linux backends of the unified bundle | `gui/linux/build.sh` always strips them and packs them when `UPX_EXE` names UPX (a file UPX refuses stays unpacked with one line; a failed `upx -t` ends the build); `build-linux.yml` sets it and then loads both. gcc links them against glibc's `crti`, which gives `DT_INIT`. x86_64 [M, 2026-12-30]: GTK 14.4 to 6.9 MB, Qt 15.6 to 7.6 MB, the download 12.5 to 10.1 MB; both load, in about 220 ms instead of 20 (GTK) and 12 ms (Qt), at every start. `--best` without `--lzma` would take about 75 and 58 ms and give an 11.1 MB download. aarch64 and a full run of the packed app are not tested. The musl builds (`build-musl.yml`) are not packed. |
| macOS and iOS | No shared library: the engine is linked into the app. |

Engine DLL at each level, for reference:

| Level | Size | Inside the installer | Load time |
| --- | --- | --- | --- |
| not packed | 13.2 MB | 4.06 MB | 3 ms |
| `-1` | 6.6 MB | 6.22 MB | about 105 ms |
| `-9` / `--best` | 4.8 MB | 4.70 MB | about 85 ms |
| `--best --lzma` | 4.12 MB | 4.11 MB | about 275 ms |
| `--ultra-brute --lzma` | 4.11 MB | 4.10 MB | about 310 ms |

The extra private memory is about 12 MB at every level.

## Not packed

| File | Why |
| --- | --- |
| App executables (`PurpleDisc.exe`, GNOME, KDE, the Linux launcher) | An executable must unpack before it can show anything, so nothing can hide the delay. |
| Classic Win32 app | Packed, it holds 47 MB idle instead of 5 MB. |
| macOS app and macOS terminal app | UPX refuses Mach-O: "macOS is currently not supported". A packed binary cannot keep the hardened-runtime signature that notarization needs. |
| iOS app | Every executable page must be signed. |
| Microsoft's signed Windows App SDK and .NET files | Packing breaks their signatures. |

## Costs to know

- A packed file unpacks into private memory. Its pages are no longer shared between
  processes or read from disk on demand.
- The Windows installer's 7z archive already uses LZMA2: the packed engine adds 54 KB
  to the download and takes 9 MB off the installed app.
- Some antivirus products flag packed files. Signing lowers that.
