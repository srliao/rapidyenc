//go:build arm64

// Package armpmull compiles rapidyenc's src/crc_arm_pmull.cc with upstream's flags for it. cgo
// takes one flag set per package, so each kernel is its own package, linked in
// by a blank import. rapidyenc's CPU detection decides whether it runs.
package armpmull

// #cgo CXXFLAGS: -march=armv8-a+crypto+crc -DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv -Wno-unused-function
import "C"
