package rapidyenc

import (
	"bytes"
	"testing"
)

// BenchmarkGate is the benchmark set that decides whether a change lands.
// Rows are op/workload/chunk. Throughput is MB/s of decoded output.
//
//	decode   Decoder.Decode in place over the article, fed in chunks
//	crc      CRC32 over the decoded part, in chunks
//	article  per chunk: decode in place, then CRC the decoded bytes, stopping
//	         and resuming at each =y line, up to the terminator
//
// Chunks are 16 KiB (one TLS record) or the whole article in one piece. The
// small workload is under 16 KiB, so it has only a 16k row.
func BenchmarkGate(b *testing.B) {
	rows := []struct{ op, work, chunk string }{
		{"decode", "typical", "16k"},
		{"decode", "typical", "whole"},
		{"decode", "escapes", "16k"},
		{"decode", "small", "16k"},
		{"crc", "typical", "16k"},
		{"crc", "typical", "whole"},
		{"crc", "small", "16k"},
		{"article", "typical", "16k"},
		{"article", "typical", "whole"},
		{"article", "escapes", "16k"},
		{"article", "escapes", "whole"},
		{"article", "small", "16k"},
	}
	for _, r := range rows {
		w := gateWorkload(r.work)
		chunk := gateChunk
		if r.chunk == "whole" {
			chunk = len(w.raw)
		}
		b.Run(r.op+"/"+r.work+"/"+r.chunk, func(b *testing.B) {
			switch r.op {
			case "decode":
				benchStream(b, w, chunk, decodeOnly, false)
			case "article":
				benchStream(b, w, chunk, decodeCRC, true)
			case "crc":
				benchCRC(b, w, chunk)
			}
		})
	}
}

// gateChunk is the largest TLS record payload.
const gateChunk = 16 << 10

// stepFunc is the per-chunk work: decode src into dst and fold the decoded
// bytes into crc.
type stepFunc func(d *Decoder, crc uint32, dst, src []byte) (nDst, nSrc int, end End, crcOut uint32)

// decodeCRC is the per-chunk work snzbd does: decode in place, then CRC the
// decoded bytes while they are still in cache.
func decodeCRC(d *Decoder, crc uint32, dst, src []byte) (int, int, End, uint32) {
	nd, ns, end := d.Decode(dst, src)
	return nd, ns, end, CRC32(crc, dst[:nd])
}

func decodeOnly(d *Decoder, crc uint32, dst, src []byte) (int, int, End, uint32) {
	nd, ns, end := d.Decode(dst, src)
	return nd, ns, end, crc
}

// articleStream is the reading side of one connection for one article, as in
// snzbd. Each chunk is read into buf just past the decoded bytes and decoded
// back in place, so the decoded part builds up at the front of buf. =y lines
// are skipped here; snzbd parses them in Go.
type articleStream struct {
	buf    []byte
	n      int // decoded bytes at the front of buf
	d      Decoder
	crc    uint32
	inLine bool // inside a =y line
	done   bool // the terminator was consumed
}

func (s *articleStream) reset() {
	s.n, s.crc, s.inLine, s.done = 0, 0, false, false
	s.d.Reset()
}

// feed reads one chunk and processes it. It returns the bytes of chunk not
// consumed, which are non-empty only after the terminator.
func (s *articleStream) feed(chunk []byte, step stepFunc) []byte {
	// Stands in for the TLS read, which writes the plaintext into buf.
	src := s.buf[s.n : s.n+copy(s.buf[s.n:], chunk)]
	for len(src) > 0 {
		if s.inLine {
			i := bytes.IndexByte(src, '\n')
			if i < 0 {
				return nil
			}
			src = src[i+1:]
			s.inLine = false
			s.d.Reset()
			continue
		}
		nd, ns, end, crc := step(&s.d, s.crc, s.buf[s.n:], src)
		s.n += nd
		s.crc = crc
		src = src[ns:]
		switch end {
		case EndControl:
			s.inLine = true
		case EndArticle:
			s.done = true
			return src
		}
	}
	return nil
}

// run feeds raw in chunks of size chunk until the terminator.
func (s *articleStream) run(raw []byte, chunk int, step stepFunc) {
	s.reset()
	for off := 0; off < len(raw) && !s.done; off += chunk {
		s.feed(raw[off:min(off+chunk, len(raw))], step)
	}
}

func benchStream(b *testing.B, w workload, chunk int, step stepFunc, wantCRC bool) {
	s := &articleStream{buf: make([]byte, len(w.raw))}
	b.SetBytes(int64(len(w.data)))
	for b.Loop() {
		s.run(w.raw, chunk, step)
	}
	if !s.done || !bytes.Equal(s.buf[:s.n], w.data) {
		b.Fatalf("decoded %d bytes, done %v; want %d bytes", s.n, s.done, len(w.data))
	}
	if wantCRC && s.crc != w.crc {
		b.Fatalf("crc %08x, want %08x", s.crc, w.crc)
	}
}

func benchCRC(b *testing.B, w workload, chunk int) {
	b.SetBytes(int64(len(w.data)))
	var crc uint32
	for b.Loop() {
		crc = 0
		for off := 0; off < len(w.data); off += chunk {
			crc = CRC32(crc, w.data[off:min(off+chunk, len(w.data))])
		}
	}
	if crc != w.crc {
		b.Fatalf("crc %08x, want %08x", crc, w.crc)
	}
}

// TestGateWorkloads checks the workloads' shape and that the benchmark loop
// decodes them correctly at any chunk size.
func TestGateWorkloads(t *testing.T) {
	for _, w := range gateWorkloads() {
		lines := bytes.Split(w.raw, []byte("\r\n"))
		long, dots, esc := 0, 0, bytes.Count(w.raw, []byte("="))-3
		for _, l := range lines {
			long = max(long, len(l))
			if len(l) > 1 && l[0] == '.' && l[1] == '.' {
				dots++
			}
		}
		t.Logf("%s: %d decoded, %d raw, %d lines, longest %d, %d escapes, %d stuffed dots",
			w.name, len(w.data), len(w.raw), len(lines), long, esc, dots)
		if w.name == "escapes" && 2*(esc+dots) < len(w.data) {
			t.Errorf("escapes: only %d of %d bytes escaped or stuffed", esc+dots, len(w.data))
		}
		if long > workLineLen+2 {
			t.Errorf("%s: a line has %d characters", w.name, long)
		}
		s := &articleStream{buf: make([]byte, len(w.raw))}
		for _, chunk := range []int{1, 2, 7, 1000, gateChunk, len(w.raw)} {
			if chunk < 7 && len(w.raw) > 1<<16 {
				continue
			}
			s.run(w.raw, chunk, decodeCRC)
			if !s.done || !bytes.Equal(s.buf[:s.n], w.data) || s.crc != w.crc {
				t.Errorf("%s chunk %d: done %v, %d bytes, data equal %v, crc %08x want %08x",
					w.name, chunk, s.done, s.n, bytes.Equal(s.buf[:s.n], w.data), s.crc, w.crc)
			}
		}
	}
}
