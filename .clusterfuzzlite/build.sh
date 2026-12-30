#!/bin/bash -eu
# Compile Purple Disc's native Go fuzzers (testing.F) into libFuzzer targets.
# Invoked by ClusterFuzzLite and OSS-Fuzz inside the base-builder-go image.
cd "$SRC/purpledisc"

MOD=github.com/Scharkenberg/PurpleDisc/v4

# compile_native_go_fuzzer rewrites each testing.F harness to use go-118-fuzz-
# build's shim, so that package must resolve in the module. Add it here (the
# build container is ephemeral, so this doesn't touch the committed go.mod).
# NB: do NOT `go mod tidy` after — tidy prunes this dep (nothing in the committed
# tree imports it; the import is injected by compile_native_go_fuzzer at build).
go get github.com/AdamKorcz/go-118-fuzz-build/testing@v0.0.0-20250520111509-a70c2aa677fa

# --- pure-Go, security-critical custom code: the BF_CBC_STRIPE decryptor -------
compile_native_go_fuzzer "$MOD/internal/deezer" FuzzDecryptTrack   fuzz_decrypt_track
compile_native_go_fuzzer "$MOD/internal/deezer" FuzzStripeChunking fuzz_stripe_chunking

# --- stream parsers (internal/audio): HLS playlists, MPEG-TS, MP4 segments, access units ----
# internal/audio builds with cgo (the C decoders and miniaudio). Whether compile_native_go_fuzzer
# links a cgo package in this image is the open question, so each of these is tried on its own and
# one that does not build is reported and skipped: the two decrypt fuzzers above always run.
for f in FuzzPlaylist:fuzz_hls_playlist FuzzTS:fuzz_mpeg_ts FuzzMP4:fuzz_mp4 FuzzAURecords:fuzz_au_records; do
  if ! compile_native_go_fuzzer "$MOD/internal/audio" "${f%%:*}" "${f##*:}"; then
    echo "skipped ${f%%:*}: internal/audio did not build for the fuzzer (cgo)"
  fi
done
# FuzzFLACDecode, FuzzADTS and the AAC decoder's fuzzers run locally (docs/FUZZING.md); the FLAC
# one exercises the test-only mewkiz/flac reader, not the decoder the apps use.
