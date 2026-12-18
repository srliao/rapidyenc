package rapidyenc

import (
	"bytes"
	"testing"
)

// TestDecodeLineStartMatchesC checks Decode, which answers some line-start
// inputs without calling into C, against the C decoder for every decoder
// state and every short prefix built from the bytes that matter at a line
// start, both alone and followed by a tail long enough to reach the SIMD path
// at several alignments.
func TestDecodeLineStartMatchesC(t *testing.T) {
	alphabet := []byte{'=', 'y', '.', '\r', '\n', 'a'}
	var prefixes [][]byte
	cur := [][]byte{{}}
	for n := 1; n <= 4; n++ {
		var next [][]byte
		for _, p := range cur {
			for _, c := range alphabet {
				q := append(append([]byte{}, p...), c)
				next = append(next, q)
			}
		}
		prefixes = append(prefixes, next...)
		cur = next
	}
	tail := encodeBody(randBytes(300, 7), 128)
	buf := make([]byte, 512)
	for state := 0; state <= 6; state++ {
		for _, p := range prefixes {
			for _, tl := range []int{0, 1, 2, 70, len(tail)} {
				for _, off := range []int{0, 1, 15} {
					src := append(append([]byte{}, p...), tail[:tl]...)
					in := buf[off : off+len(src)]

					copy(in, src)
					var d Decoder
					setState(&d.state, state)
					dstA := make([]byte, len(src))
					nd, ns, end := d.Decode(dstA, in)
					stA := d.state

					copy(in, src)
					d = Decoder{}
					setState(&d.state, state)
					dstB := make([]byte, len(src))
					ndB, nsB, endB := d.decodeC(dstB, in)
					stB := d.state

					if nd != ndB || ns != nsB || end != endB || stA != stB || !bytes.Equal(dstA[:nd], dstB[:ndB]) {
						t.Fatalf("state %d src %q off %d: Decode=(%d,%d,%d,st%d) C=(%d,%d,%d,st%d)",
							state, src, off, nd, ns, end, stA, ndB, nsB, endB, stB)
					}
				}
			}
		}
	}
}

// setState sets a decoder state from a test file, which cannot name C.int.
func setState[T ~int32](p *T, v int) { *p = T(v) }
