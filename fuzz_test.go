package rapidyenc

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// refDecoder is a plain byte-at-a-time model of upstream's raw incremental
// decoder (do_decode_end_scalar with isRaw in src/decoder.cc). Its states
// mirror RapidYencDecoderState, and the zero value starts at line start.
type refDecoder struct{ state int }

const (
	refCRLF     = iota // at line start
	refEQ              // after '='
	refCR              // after '\r'
	refNone            // mid-line
	refCRLFDT          // after "\r\n."
	refCRLFDTCR        // after "\r\n.\r"
	refCRLFEQ          // after "\r\n=" or "\r\n.="
)

// decode follows Decoder.Decode's contract.
func (r *refDecoder) decode(dst, src []byte) (nDst, nSrc int, end End) {
	for i, c := range src {
		switch e := r.step(c, dst, &nDst); e {
		case EndNone:
		default:
			return nDst, i + 1, e
		}
	}
	return nDst, len(src), EndNone
}

// step consumes one input byte, writing any output byte to dst[*nd].
func (r *refDecoder) step(c byte, dst []byte, nd *int) End {
	emit := func(b byte) { dst[*nd] = b; *nd++ }
	switch r.state {
	case refCRLF:
		switch c {
		case '.':
			r.state = refCRLFDT
			return EndNone
		case '=':
			r.state = refCRLFEQ
			return EndNone
		}
	case refCRLFDT:
		switch c {
		case '\r':
			r.state = refCRLFDTCR
			return EndNone
		case '=':
			r.state = refCRLFEQ
			return EndNone
		}
	case refCRLFDTCR:
		if c == '\n' {
			r.state = refCRLF
			return EndArticle
		}
	case refCRLFEQ:
		if c == 'y' {
			r.state = refNone
			return EndControl
		}
		fallthrough
	case refEQ:
		emit(c - 42 - 64)
		// An escaped '\r' is also read again as a line break candidate.
		if c == '\r' {
			r.state = refCR
		} else {
			r.state = refNone
		}
		return EndNone
	case refCR:
		if c == '\n' {
			r.state = refCRLF
			return EndNone
		}
	}
	// Mid-line.
	switch c {
	case '\r':
		r.state = refCR
	case '\n':
		r.state = refNone
	case '=':
		r.state = refEQ
	default:
		emit(c - 42)
		r.state = refNone
	}
	return EndNone
}

// fuzzSeeds are inputs that reach the decoder's edge cases.
func fuzzSeeds() [][]byte {
	stuffed := append(dotStuff(encodeBody(tricky(600), 64)), ".\r\n"...)
	s := [][]byte{
		stuffed,
		append(encodeBody(randBytes(300, 3), 128), "=yend size=300\r\n.\r\n"...),
		[]byte(".\r\n"),
		[]byte("\r\n.\r\n" + next),
		[]byte("ab\r\n.\r\n" + next),
		[]byte("=ybegin line=128\r\nabc\r\n"),
		[]byte("ab\r\n..cd\r\n.=ye\r\n=\r\n.\r\n"),
		[]byte("ab=\r\ncd\r\n.\r\r\n.\r\n"),
		[]byte("a=\r\n.\r\n"),
		[]byte("ab\r\n=\r\n=y"),
		[]byte("\r\n.=\r\n.\r\n"),
		[]byte("\n.\r\n.\n\r\n.\r\n"),
		[]byte("x=="),
	}
	for _, w := range gateWorkloads() {
		s = append(s, w.raw)
	}
	return s
}

// FuzzDecode checks Decoder against refDecoder on fuzzed input fed in fuzzed
// chunks, decoding in place, into the same buffer from before src, or into a
// separate buffer. After a stop it resumes on the rest, like a caller that
// skips the control line or starts the next article.
func FuzzDecode(f *testing.F) {
	for i, s := range fuzzSeeds() {
		f.Add(s, uint64(i), uint8(i))
	}
	f.Fuzz(func(t *testing.T, in []byte, seed uint64, mode uint8) {
		r := rand.New(rand.NewPCG(seed, 0))
		// Short inputs take the scalar path; repeating one drives the
		// fuzzed byte patterns through the SIMD loop too.
		if reps := 1 + int(seed>>32&0xff)%64; len(in)*reps <= 1<<16 {
			in = bytes.Repeat(in, reps)
		}
		maxChunk := 1 + int(seed>>48)%(len(in)+1)
		var d Decoder
		var ref refDecoder
		for off := 0; off < len(in); {
			n := min(1+r.IntN(maxChunk), len(in)-off)
			chunk := in[off : off+n]
			off += n
			for len(chunk) > 0 {
				want := make([]byte, len(chunk))
				wd, ws, we := ref.decode(want, chunk)

				const gap = 64
				buf := make([]byte, gap+len(chunk))
				src := buf[gap:]
				copy(src, chunk)
				var dst []byte
				switch mode % 3 {
				case 0:
					dst = src
				case 1:
					dst = buf[r.IntN(gap+1):]
				case 2:
					dst = make([]byte, len(chunk))
				}
				gd, gs, ge := d.Decode(dst, src)
				if gd != wd || gs != ws || ge != we || !bytes.Equal(dst[:gd], want[:wd]) {
					t.Fatalf("mode %d, chunk at %d (%q): got nDst %d nSrc %d end %d, want %d %d %d; output equal %v",
						mode%3, off-n, chunk, gd, gs, ge, wd, ws, we, gd == wd && bytes.Equal(dst[:gd], want[:wd]))
				}
				if !bytes.Equal(src[gs:], chunk[gs:]) {
					t.Fatalf("mode %d: bytes after nSrc were modified", mode%3)
				}
				chunk = chunk[gs:]
			}
		}
	})
}

// TestRefDecoder checks the reference against the fixtures it is used with.
func TestRefDecoder(t *testing.T) {
	for _, w := range gateWorkloads() {
		var ref refDecoder
		out := make([]byte, len(w.raw))
		var got []byte
		src := w.raw
		stops := 0
		for len(src) > 0 {
			nd, ns, end := ref.decode(out, src)
			got = append(got, out[:nd]...)
			src = src[ns:]
			if end == EndArticle {
				break
			}
			if end == EndControl {
				stops++
				src = src[bytes.IndexByte(src, '\n')+1:]
				ref.state = refCRLF
			}
		}
		if stops != 3 || len(src) != 0 || !bytes.Equal(got, w.data) {
			t.Errorf("%s: %d control stops, %d bytes left, data equal %v", w.name, stops, len(src), bytes.Equal(got, w.data))
		}
	}
}
