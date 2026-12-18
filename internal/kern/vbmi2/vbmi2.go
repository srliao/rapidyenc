//go:build amd64

// Package vbmi2 compiles rapidyenc's src/decoder_vbmi2.cc with upstream's flags for it. cgo
// takes one flag set per package, so each kernel is its own package, linked in
// by a blank import. rapidyenc's CPU detection decides whether it runs.
package vbmi2

// #cgo CXXFLAGS: -mavx512vbmi2 -mavx512vl -mavx512bw -mpopcnt -mbmi -mbmi2 -mlzcnt -DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv -Wno-unused-function
import "C"
