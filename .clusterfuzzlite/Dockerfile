# Build image for Purple Disc's fuzzers (ClusterFuzzLite + OSS-Fuzz).
FROM gcr.io/oss-fuzz-base/base-builder-go

# The stream-parser fuzzers live in internal/audio, which builds with cgo (the C decoders and
# miniaudio): that needs the ALSA dev headers to link on Linux.
RUN apt-get update && apt-get install -y --no-install-recommends libasound2-dev && \
    rm -rf /var/lib/apt/lists/*

COPY . $SRC/purpledisc
COPY .clusterfuzzlite/build.sh $SRC/build.sh
WORKDIR $SRC/purpledisc
