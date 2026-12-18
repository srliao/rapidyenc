// Package rapidyenc is a Go binding for rapidyenc's raw (NNTP) yEnc decoder
// and its CRC32. It builds on amd64 and arm64 with cgo. Upstream's exact
// kernel flags need CGO_CXXFLAGS_ALLOW; see README.go.md.
package rapidyenc

/*
#cgo CXXFLAGS: -DRAPIDYENC_DISABLE_ENCODE=1 -DYENC_DISABLE_CRCUTIL=1 -fno-exceptions -fno-rtti -fwrapv -Wno-unused-function
#cgo noescape ry_decode
#cgo nocallback ry_decode
#cgo noescape ry_crc
#cgo nocallback ry_crc
#include <stdint.h>
#include "rapidyenc.h"

// The wrappers take byte pointers rather than void*: cgo then knows the
// pointed-to memory holds no Go pointers and skips its per-call runtime
// pointer check, which an unsafe.Pointer argument would trigger.
static int ry_decode(const unsigned char* src, unsigned char* dst, size_t n, int* state, size_t* nsrc, size_t* ndst) {
	const void* s = src;
	void* d = dst;
	RapidYencDecoderState st = (RapidYencDecoderState)*state;
	RapidYencDecoderEnd end = rapidyenc_decode_incremental(&s, &d, n, &st);
	*state = (int)st;
	*nsrc = (size_t)((const char*)s - (const char*)src);
	*ndst = (size_t)((char*)d - (char*)dst);
	return (int)end;
}

static uint32_t ry_crc(const unsigned char* src, size_t n, uint32_t crc) {
	return rapidyenc_crc(src, n, crc);
}
*/
import "C"

func init() {
	// Both do CPU detection and fill global tables without locking, so they
	// must run once before any other call.
	C.rapidyenc_decode_init()
	C.rapidyenc_crc_init()
}

// End reports why Decoder.Decode stopped.
type End int

const (
	EndNone    End = iota // all of src was consumed
	EndControl            // a "=y" at line start; nSrc includes the "=y"
	EndArticle            // the "\r\n.\r\n" terminator; nSrc includes it
)

// Decoder is an incremental raw yEnc decoder. It undoes NNTP dot stuffing and
// stops at "=y" control lines and at the article terminator. State carries
// across calls, so input may be split anywhere. The zero value starts at the
// beginning of a line.
type Decoder struct {
	state C.int
}

// Reset returns the decoder to start-of-line state.
func (d *Decoder) Reset() { d.state = C.RYDEC_STATE_CRLF }

// Decode decodes src into dst and reports nDst bytes written and nSrc bytes
// consumed. len(dst) must be at least len(src). dst may be src itself, or
// start before it in the same buffer, but must not start after it. On
// EndControl or EndArticle, src[nSrc:] has not been read.
func (d *Decoder) Decode(dst, src []byte) (nDst, nSrc int, end End) {
	if len(src) == 0 {
		return 0, 0, EndNone
	}
	if len(dst) < len(src) {
		panic("rapidyenc: Decode dst shorter than src")
	}
	// A "=y" control line or the article terminator at the start of a line
	// produces no output, so answer it here without a call into C. Each
	// article has several of these, and a cgo call costs far more than the
	// check. The results match what the C decoder returns for the same input
	// and state; every other case falls through to it.
	if d.state == C.RYDEC_STATE_CRLF && len(src) >= 2 {
		if src[0] == '=' && src[1] == 'y' {
			d.state = C.RYDEC_STATE_NONE
			return 0, 2, EndControl
		}
		if len(src) >= 3 && src[0] == '.' && src[1] == '\r' && src[2] == '\n' {
			return 0, 3, EndArticle
		}
	}
	return d.decodeC(dst, src)
}

// decodeC runs the C decoder on a non-empty src.
func (d *Decoder) decodeC(dst, src []byte) (nDst, nSrc int, end End) {
	var ns, nd C.size_t
	e := C.ry_decode((*C.uchar)(&src[0]), (*C.uchar)(&dst[0]), C.size_t(len(src)), &d.state, &ns, &nd)
	return int(nd), int(ns), End(e)
}

// CRC32 returns crc (IEEE) updated with b, like crc32.Update with
// crc32.IEEETable.
func CRC32(crc uint32, b []byte) uint32 {
	if len(b) == 0 {
		return crc
	}
	return uint32(C.ry_crc((*C.uchar)(&b[0]), C.size_t(len(b)), C.uint32_t(crc)))
}

// Kernel names the decode kernel picked for this CPU, for logs.
func Kernel() string { return kernelName(C.rapidyenc_decode_kernel()) }

// CRCKernel names the CRC32 kernel picked for this CPU, for logs.
func CRCKernel() string { return kernelName(C.rapidyenc_crc_kernel()) }

func kernelName(k C.int) string {
	switch k {
	case C.RYKERN_GENERIC:
		return "generic"
	case C.RYKERN_SSE2:
		return "sse2"
	case C.RYKERN_SSSE3:
		return "ssse3"
	case C.RYKERN_AVX:
		return "avx"
	case C.RYKERN_AVX2:
		return "avx2"
	case C.RYKERN_VBMI2:
		return "vbmi2"
	case C.RYKERN_NEON:
		return "neon"
	case C.RYKERN_PCLMUL:
		return "pclmul"
	case C.RYKERN_VPCLMUL:
		return "vpclmul"
	case C.RYKERN_ARMCRC:
		return "armcrc"
	case C.RYKERN_ARMPMULL:
		return "armpmull"
	}
	return "unknown"
}
