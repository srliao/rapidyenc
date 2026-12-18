//go:build amd64

// Package vpclmul compiles rapidyenc's src/crc_folding_256.cc with upstream's flags for it. cgo
// takes one flag set per package, so each kernel is its own package, linked in
// by a blank import. rapidyenc's CPU detection decides whether it runs.
package vpclmul

// #cgo CXXFLAGS: -mavx2 -mvpclmulqdq -mpclmul -DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv -Wno-unused-function
import "C"
