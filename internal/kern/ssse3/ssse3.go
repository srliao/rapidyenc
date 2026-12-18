//go:build amd64

// Package ssse3 compiles rapidyenc's src/decoder_ssse3.cc with upstream's flags for it. cgo
// takes one flag set per package, so each kernel is its own package, linked in
// by a blank import. rapidyenc's CPU detection decides whether it runs.
package ssse3

// #cgo CXXFLAGS: -mssse3 -DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv -Wno-unused-function
import "C"
