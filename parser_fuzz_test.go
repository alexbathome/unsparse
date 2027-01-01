package unsparse

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"testing"
)

func fuzzHeader(size int64) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, Unsparsed{Magic: Magic, Version: Version, ApparentSize: size})
	return b.Bytes()
}

func fuzzExtent(offset, size int64, data []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, Extent{Offset: offset, Size: size})
	b.Write(data)
	return b.Bytes()
}

// validFuzzHeader checks the documented wire format without calling ReadHeader.
func validFuzzHeader(data []byte) bool {
	return len(data) >= 20 && bytes.Equal(data[:8], Magic[:]) &&
		binary.BigEndian.Uint16(data[8:10]) == Version &&
		binary.BigEndian.Uint16(data[10:12]) == 0 &&
		binary.BigEndian.Uint64(data[12:20]) <= math.MaxInt64
}

func FuzzReadHeader(f *testing.F) {
	f.Add([]byte(nil))
	f.Add(fuzzHeader(0)[:19])
	f.Add(fuzzHeader(-1))
	f.Add(fuzzHeader(math.MaxInt64))
	f.Add(append(fuzzHeader(12), fuzzExtent(1, 2, []byte("ab"))...))
	badMagic := fuzzHeader(0)
	badMagic[0] = 0
	f.Add(badMagic)
	badVersion := fuzzHeader(0)
	badVersion[9] = 99
	f.Add(badVersion)
	badFlags := fuzzHeader(0)
	badFlags[11] = 1
	f.Add(badFlags)

	f.Fuzz(func(t *testing.T, data []byte) {
		r := bytes.NewReader(data)
		h, err := ReadHeader(r)
		if (err == nil) != validFuzzHeader(data) {
			t.Fatalf("header validity disagrees with wire format: %v", err)
		}
		if err == nil {
			if h.Magic != Magic || h.Version != Version || h.Flags != 0 ||
				h.ApparentSize != int64(binary.BigEndian.Uint64(data[12:20])) ||
				r.Len() != len(data)-20 {
				t.Fatalf("decoded wrong header or consumed extent bytes: %+v, remaining %d", h, r.Len())
			}
		}
	})
}

// fuzzSpans checks the extent ordering, bounds and data against the wire format.
// It stores only actual input bytes; an arbitrarily large apparent size is safe.
func fuzzSpans(data []byte) (int64, []bufExtent, bool) {
	if !validFuzzHeader(data) {
		return 0, nil, false
	}
	size := int64(binary.BigEndian.Uint64(data[12:20]))
	payload := data[20:]
	var end int64
	var spans []bufExtent
	for len(payload) != 0 {
		if len(payload) < 16 {
			return 0, nil, false
		}
		off := int64(binary.BigEndian.Uint64(payload[:8]))
		n := int64(binary.BigEndian.Uint64(payload[8:16]))
		payload = payload[16:]
		if off < end || off > size || n < 0 || n > size-off || n > int64(len(payload)) {
			return 0, nil, false
		}
		if n > 0 {
			spans = append(spans, bufExtent{off: off, data: payload[:n]})
		}
		payload = payload[n:]
		end = off + n
	}
	return size, spans, true
}

func FuzzSparse(f *testing.F) {
	f.Add([]byte(nil))
	f.Add(fuzzHeader(0))
	f.Add(fuzzHeader(math.MaxInt64))
	f.Add(append(fuzzHeader(math.MaxInt64), fuzzExtent(math.MaxInt64-3, 2, []byte("xy"))...))
	f.Add(append(fuzzHeader(10), fuzzExtent(2, 3, []byte("abc"))...))
	f.Add(append(fuzzHeader(5), fuzzExtent(0, 0, nil)...))
	f.Add(append(fuzzHeader(1), fuzzExtent(0, 2, []byte("ab"))...))
	f.Add(append(fuzzHeader(10), fuzzExtent(0, 4, []byte("ab"))...))
	f.Add(append(fuzzHeader(10), fuzzExtent(-1, 1, []byte("a"))...))
	f.Add(append(fuzzHeader(10), fuzzExtent(0, -1, nil)...))
	f.Add(append(append(fuzzHeader(5), fuzzExtent(1, 2, []byte("ab"))...), fuzzExtent(2, 1, []byte("c"))...))
	f.Add(append(append(fuzzHeader(5), fuzzExtent(1, 2, []byte("ab"))...), fuzzExtent(3, 1, []byte("c"))...))

	f.Fuzz(func(t *testing.T, data []byte) {
		// Bound the input corpus, not the apparent file size.
		if len(data) > 64<<10 {
			t.Skip()
		}
		size, spans, valid := fuzzSpans(data)
		dst := NewBuffer(1)
		if _, err := dst.WriteAt([]byte{0xff}, 0); err != nil {
			t.Fatal(err)
		}
		err := Sparse(dst, bytes.NewReader(data))
		if (err == nil) != valid {
			t.Fatalf("extent validity disagrees with wire format: %v", err)
		}
		if err != nil {
			return
		}
		if dst.Size() != size {
			t.Fatalf("size = %d, want %d", dst.Size(), size)
		}

		// Check each data region and hole, including huge offsets, without
		// allocating memory proportional to the apparent size.
		var end int64
		for _, span := range spans {
			if span.off > end {
				if start, _, err := dst.NextData(end); err != nil || start != span.off {
					t.Fatalf("hole at %d: next data = %d, %v; want %d", end, start, err, span.off)
				}
			}
			got := make([]byte, len(span.data))
			if n, err := dst.ReadAt(got, span.off); err != nil || n != len(got) || !bytes.Equal(got, span.data) {
				t.Fatalf("data mismatch at %d: read %d, %v", span.off, n, err)
			}
			end = span.end()
		}
		if _, _, err := dst.NextData(end); err != io.EOF {
			t.Fatalf("unexpected data after last extent: %v", err)
		}

		// The sparse buffer must not retain data for holes. Inspect the
		// serialized representation as well as its in-memory storage.
		var allocated int
		for _, e := range dst.extents {
			allocated += cap(e.data)
		}
		if allocated > 4*len(data)+64 {
			t.Fatalf("stored %d bytes for %d input bytes", allocated, len(data))
		}
		var packed bytes.Buffer
		if err := Unsparse(&packed, dst); err != nil {
			t.Fatal(err)
		}
		if packed.Len() > len(data) {
			t.Fatalf("repacked %d bytes from %d input bytes", packed.Len(), len(data))
		}
		again := NewBuffer(0)
		if err := Sparse(again, bytes.NewReader(packed.Bytes())); err != nil {
			t.Fatal(err)
		}
		var canonical bytes.Buffer
		if err := Unsparse(&canonical, again); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(canonical.Bytes(), packed.Bytes()) {
			t.Fatal("canonical data changed on round-trip")
		}
	})
}
