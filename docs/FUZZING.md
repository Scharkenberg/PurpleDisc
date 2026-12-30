# Fuzzing

Purple Disc decodes untrusted bytes (encrypted streams, MP3/FLAC, LAN packets), so
those paths are fuzzed. The harnesses are Go's native `testing.F` fuzzers, kept
next to the code they exercise:

| Fuzzer | Package | What it hits |
|---|---|---|
| `FuzzDecryptTrack` | `internal/deezer` | BF_CBC_STRIPE whole-buffer decrypt; asserts length is preserved |
| `FuzzStripeChunking` | `internal/deezer` | the stripe decryptor is independent of how input is split across `Feed()` calls |
| `FuzzFLACDecode` | `internal/audio` | the FLAC decode path on a malformed stream (must not panic) |
| `FuzzADTS` | `internal/audio` | the ADTS station path end to end (no panic, no endless loop) |
| `FuzzPlaylist`, `FuzzTS`, `FuzzMP4` | `internal/audio` | HLS playlists, MPEG-TS and MP4 segments |
| `FuzzAURecords` | `internal/audio` | access-unit records of a progressive MP4 |
| `FuzzDecoderADTS` | `internal/audio/aac` | the AAC decoder itself on any bytes as ADTS frames |
| `FuzzDecoderRaw` | `internal/audio/aac` | the AAC decoder on any AudioSpecificConfig and access unit |

The AAC decoder is C: a crash there ends the process. A finding is reported upstream (FAAD2 and
FAAC) by the maintainer, and the input is refused before it reaches the decoder where a bound can
express it. Seeds for the decoder fuzzers come from recorded stations (`PD_AAC_DIR`) and any
`.aac` files in `PD_AAC_SEEDS` (FAAD2's `tests/data`, for example) when those are set.

## Run locally

The usual set, 30 seconds each:

```sh
go test -run=^$ -fuzz=^FuzzDecryptTrack$   -fuzztime=30s ./internal/deezer
go test -run=^$ -fuzz=^FuzzStripeChunking$ -fuzztime=30s ./internal/deezer
go test -run=^$ -fuzz=^FuzzFLACDecode$     -fuzztime=30s ./internal/audio
go test -run=^$ -fuzz=^FuzzADTS$           -fuzztime=30s ./internal/audio
go test -run=^$ -fuzz=^FuzzMP4$            -fuzztime=30s ./internal/audio
go test -run=^$ -fuzz=^FuzzDecoderADTS$    -fuzztime=30s ./internal/audio/aac
go test -run=^$ -fuzz=^FuzzDecoderRaw$     -fuzztime=30s ./internal/audio/aac
```

Without `-fuzz`, the `Fuzz*` functions still run their seed corpus as ordinary
tests under `go test ./...`. A crash is written to `testdata/fuzz/<Fuzzer>/` and
replays deterministically — commit it as a regression seed once fixed.

## Continuous fuzzing (CI)

[ClusterFuzzLite](https://google.github.io/clusterfuzzlite/) runs some of these in
GitHub Actions — it's OSS-Fuzz's engine, self-hosted. It always runs
`FuzzDecryptTrack` and `FuzzStripeChunking`; it also tries `FuzzPlaylist`, `FuzzTS`,
`FuzzMP4` and `FuzzAURecords`, which need `internal/audio` to build with cgo inside
the fuzzing image, and skips any that does not (the build log says so). The FLAC,
ADTS and AAC decoder fuzzers run locally only:

- **`.github/workflows/cflite-pr.yml`** — a short (3 min) run on each PR, focused
  on the changed code.
- **`.github/workflows/cflite-cron.yml`** — a nightly batch run that builds a
  corpus over time.

The build is defined by `.clusterfuzzlite/` (`Dockerfile`, `build.sh`,
`project.yaml`); `build.sh` compiles each target with `compile_native_go_fuzzer`.
