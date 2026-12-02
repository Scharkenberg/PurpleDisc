// Package cdec holds the vendored C decoders (built by internal/audio and internal/audio/aac)
// and the license texts that ship with every build that links them.
package cdec

import _ "embed"

// FAAD2License is FAAD2's license (GNU GPL version 2), shipped with every build.
//
//go:embed faad2/COPYING
var FAAD2License string

// FAACLicense is FAAC's license (GNU LGPL version 2.1), for its AAC decoder and resampler under
// FAAD2's API, shipped with every build.
//
//go:embed faac/COPYING
var FAACLicense string
