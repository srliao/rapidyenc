package rapidyenc

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"math/rand/v2"
	"sync"
)

// The benchmark workloads. Each is one NNTP article body as it arrives after
// the "222" status line: =ybegin and =ypart lines, the yEnc body at 128
// characters per line, dot-stuffed, the =yend line and the terminator.
// Everything is generated from fixed seeds, so every build sees the same bytes.

// workload is one generated article.
type workload struct {
	name string
	data []byte // the decoded part
	raw  []byte // the article as read from the wire
	crc  uint32 // CRC32 (IEEE) of data
}

const (
	workLineLen  = 128
	workPartSize = 716_800 // one part of a 5,734,400-byte file in 8 parts
)

// gateWorkloads returns the workloads in a fixed order: typical, escapes, small.
var gateWorkloads = sync.OnceValue(func() []workload {
	return []workload{
		newWorkload("typical", workRandom(workPartSize, 1)),
		newWorkload("escapes", workEscapes(workPartSize, 2)),
		newWorkload("small", workRandom(4096, 3)),
	}
})

func gateWorkload(name string) workload {
	for _, w := range gateWorkloads() {
		if w.name == name {
			return w
		}
	}
	panic("no workload " + name)
}

func newWorkload(name string, data []byte) workload {
	crc := crc32.ChecksumIEEE(data)
	var raw []byte
	raw = fmt.Appendf(raw, "=ybegin part=3 total=8 line=%d size=%d name=gate-%s.bin\r\n", workLineLen, 8*workPartSize, name)
	raw = fmt.Appendf(raw, "=ypart begin=%d end=%d\r\n", 2*workPartSize+1, 2*workPartSize+len(data))
	raw = append(raw, workStuff(workEncode(data, workLineLen))...)
	raw = fmt.Appendf(raw, "=yend size=%d part=3 pcrc32=%08x\r\n", len(data), crc)
	raw = append(raw, ".\r\n"...)
	return workload{name: name, data: data, raw: raw, crc: crc}
}

// workRandom returns n uniformly random bytes.
func workRandom(n int, seed uint64) []byte {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

// workEscapes returns n bytes of which about half encode to a character that
// needs an escape (NUL, LF, CR, '=') or to a '.' at the start of a line, which
// dot stuffing doubles. It tracks the encoder's column to place the dots.
func workEscapes(n int, seed uint64) []byte {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	b := make([]byte, n)
	col := 0
	for i := range b {
		var c byte
		switch {
		case col == 0 && r.IntN(2) == 0:
			c = '.'
		case r.IntN(2) == 0:
			c = "\x00\n\r="[r.IntN(4)]
		default:
			c = byte(r.Uint32())
		}
		b[i] = c - 42
		col += workEncodedLen(c, col, i == n-1)
		if col >= workLineLen {
			col = 0
		}
	}
	return b
}

// workEncodedLen is the encoded width of output character c at column col.
func workEncodedLen(c byte, col int, final bool) int {
	last := col+1 >= workLineLen || final
	if c == 0 || c == '\n' || c == '\r' || c == '=' || ((col == 0 || last) && (c == '\t' || c == ' ')) {
		return 2
	}
	return 1
}

// workEncode yEnc-encodes data into CRLF-terminated lines of lineLen
// characters (one more when the line ends in an escape). A '.' at line start
// is left as is; workStuff doubles it.
func workEncode(data []byte, lineLen int) []byte {
	out := make([]byte, 0, len(data)+len(data)/16+64)
	col := 0
	for i, b := range data {
		c := b + 42
		last := col+1 >= lineLen || i == len(data)-1
		if c == 0 || c == '\n' || c == '\r' || c == '=' || ((col == 0 || last) && (c == '\t' || c == ' ')) {
			out = append(out, '=', c+64)
			col += 2
		} else {
			out = append(out, c)
			col++
		}
		if col >= lineLen && i != len(data)-1 {
			out = append(out, '\r', '\n')
			col = 0
		}
	}
	return append(out, '\r', '\n')
}

// workStuff applies NNTP dot stuffing to CRLF-terminated lines.
func workStuff(b []byte) []byte {
	out := make([]byte, 0, len(b)+len(b)/64)
	for len(b) > 0 {
		i := bytes.Index(b, []byte("\r\n")) + 2
		if b[0] == '.' {
			out = append(out, '.')
		}
		out = append(out, b[:i]...)
		b = b[i:]
	}
	return out
}
