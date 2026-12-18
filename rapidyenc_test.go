package rapidyenc

import (
	"bytes"
	"hash/crc32"
	"math/rand/v2"
	"runtime"
	"testing"
)

// encodeBody yEnc-encodes data into CRLF lines. A '.' at line start is left
// unescaped, so dotStuff has to double it.
func encodeBody(data []byte, lineLen int) []byte {
	var out []byte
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

func dotStuff(b []byte) []byte {
	var out []byte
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

func randBytes(n int, seed uint64) []byte {
	r := rand.New(rand.NewPCG(seed, 1))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

// tricky is random data where half the bytes encode to '.', '=', CR, LF, NUL,
// tab or space, so lines often start with a stuffed dot.
func tricky(n int) []byte {
	specials := []byte(".=\r\n\x00\t ")
	r := rand.New(rand.NewPCG(7, 1))
	b := randBytes(n, 7)
	for i := range b {
		if r.IntN(2) == 0 {
			b[i] = specials[r.IntN(len(specials))] - 42
		}
	}
	return b
}

const next = "222 0 <next@x> body\r\n"

type dstMode int

const (
	inPlace dstMode = iota
	before
	separate
)

// decodeSplit feeds src to a fresh Decoder in two calls split at i and returns
// the decoded bytes, the bytes consumed and the final End.
func decodeSplit(t *testing.T, src []byte, i int, mode dstMode) ([]byte, int, End) {
	t.Helper()
	var d Decoder
	var out []byte
	used := 0
	for _, chunk := range [][]byte{src[:i], src[i:]} {
		const gap = 8
		buf := make([]byte, gap+len(chunk))
		copy(buf[gap:], chunk)
		in := buf[gap:]
		var dst []byte
		switch mode {
		case inPlace:
			dst = in
		case before:
			dst = buf
		case separate:
			dst = make([]byte, len(chunk))
		}
		nd, ns, end := d.Decode(dst, in)
		out = append(out, dst[:nd]...)
		used += ns
		if !bytes.Equal(in[ns:], chunk[ns:]) {
			t.Fatalf("split %d: bytes after nSrc were modified", i)
		}
		if end != EndNone {
			return out, used, end
		}
		if ns != len(chunk) {
			t.Fatalf("split %d: EndNone but consumed %d of %d", i, ns, len(chunk))
		}
	}
	return out, used, EndNone
}

func TestDecodeEverySplit(t *testing.T) {
	data := tricky(2000)
	body := append(dotStuff(encodeBody(data, 64)), ".\r\n"...)
	if bytes.Count(body, []byte("\r\n..")) == 0 {
		t.Fatal("fixture has no stuffed dots")
	}
	src := append(append([]byte(nil), body...), next...)
	for _, mode := range []dstMode{inPlace, before, separate} {
		for i := 0; i <= len(src); i++ {
			out, used, end := decodeSplit(t, src, i, mode)
			if end != EndArticle || used != len(body) {
				t.Fatalf("mode %d split %d: end %d used %d, want %d used %d", mode, i, end, used, EndArticle, len(body))
			}
			if !bytes.Equal(out, data) {
				t.Fatalf("mode %d split %d: decoded data differs", mode, i)
			}
		}
	}
}

func TestDecodeStopsAtControlLine(t *testing.T) {
	data := randBytes(500, 3)
	body := encodeBody(data, 128)
	src := append(append([]byte(nil), body...), "=yend size=500\r\n"...)
	for i := 0; i <= len(src); i++ {
		out, used, end := decodeSplit(t, src, i, inPlace)
		if end != EndControl || used != len(body)+2 || !bytes.Equal(out, data) {
			t.Fatalf("split %d: end %d used %d (want %d), data equal %v", i, end, used, len(body)+2, bytes.Equal(out, data))
		}
	}
}

func TestDecodeShortDstPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	var d Decoder
	d.Decode(make([]byte, 1), []byte("ab"))
}

func TestCRC32EverySplit(t *testing.T) {
	data := randBytes(4096, 5)
	want := crc32.ChecksumIEEE(data)
	for i := 0; i <= len(data); i++ {
		if got := CRC32(CRC32(0, data[:i]), data[i:]); got != want {
			t.Fatalf("split %d: crc %08x want %08x", i, got, want)
		}
	}
}

func TestKernelNames(t *testing.T) {
	t.Logf("decode kernel %s, crc kernel %s", Kernel(), CRCKernel())
	if runtime.GOARCH == "arm64" && Kernel() != "neon" {
		t.Errorf("arm64 decode kernel %s, want neon", Kernel())
	}
	if Kernel() == "unknown" || CRCKernel() == "unknown" {
		t.Errorf("unknown kernel")
	}
}

func BenchmarkDecode(b *testing.B) {
	data := randBytes(700_000, 1)
	body := append(dotStuff(encodeBody(data, 128)), ".\r\n"...)
	dst := make([]byte, len(body))
	b.SetBytes(int64(len(data)))
	b.Logf("kernel %s, encoded %d bytes", Kernel(), len(body))
	for b.Loop() {
		var d Decoder
		nd, _, end := d.Decode(dst, body)
		if end != EndArticle || nd != len(data) {
			b.Fatal("bad decode")
		}
	}
}

func BenchmarkCRC32(b *testing.B) {
	data := randBytes(700_000, 1)
	b.SetBytes(int64(len(data)))
	b.Logf("crc kernel %s", CRCKernel())
	for b.Loop() {
		CRC32(0, data)
	}
}
