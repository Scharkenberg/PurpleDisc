//go:build !cgo

package audio

// The decoders (minimp3, dr_flac, FAAD2) are C, so the engine is built with cgo; without it
// this package stops here.
var _ = theAudioEngineNeedsCgo
