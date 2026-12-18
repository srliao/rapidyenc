# Go module

`github.com/srliao/rapidyenc` is a cgo binding for rapidyenc's raw (NNTP) yEnc decoder and its CRC32. It builds on amd64 and arm64.

```go
var d rapidyenc.Decoder
nDst, nSrc, end := d.Decode(buf, buf) // in place; end is EndNone, EndControl or EndArticle
crc := rapidyenc.CRC32(0, buf[:nDst])
log.Print(rapidyenc.Kernel(), rapidyenc.CRCKernel()) // e.g. "avx", "pclmul"
```

## Building

Upstream's exact per-kernel flags include some that cgo rejects by default. Every build that imports this module, including the app's, must set:

```sh
export CGO_CXXFLAGS_ALLOW='-m(popcnt|bmi2?|lzcnt|pclmul|vpclmulqdq)|-fwrapv'
```

Without it, the build fails with `invalid flag in #cgo CXXFLAGS`. Cross builds also need `CGO_ENABLED=1` and a C++ toolchain for the target. There is no pure-Go fallback.

`just check` runs gofmt, vet, `go test -race ./...`, and the amd64 tests under Rosetta when the host has it. `just bench` runs the decode and CRC benchmarks. `just bench-gate` runs `BenchmarkGate`, the decode, CRC and decode-then-CRC rows over generated articles, reported as MB/s of decoded output. `just fuzz` runs `FuzzDecode`, which checks the decoder against a plain Go model of it, for one minute. `just xeon-kit` cross-compiles the test binary to a static linux/amd64 executable with zig, for benchmarking on an x86 server.

## Layout

- The package sits at the module root, so cgo compiles `rapidyenc.cc` plus the `go_*.cc` files. Each `go_*.cc` file `#include`s one file from `src/`. All of them use the base flags.
- Each SIMD kernel is its own package under `internal/kern/`, because cgo applies one flag set per package. Each package's `.cc` file includes one file from `src/`, and its `#cgo CXXFLAGS` copy that file's flags from `CMakeLists.txt`. rapidyenc's own CPU detection picks the kernel at init.
- Kernels are `ssse3`, `avx`, `avx2`, `vbmi2`, `clmul` and `vpclmul` on amd64, and `armcrc` and `armpmull` on arm64. NEON decode is in the base package on arm64, and SSE2 decode is in the base package on amd64.
- Everything is built with `-DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv`, so the result needs libc only.
- Upstream files are unchanged, so upstream merges stay clean.
