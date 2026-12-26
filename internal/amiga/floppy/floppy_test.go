package floppy

import (
	"bytes"
	"errors"
	"io/fs"
	"math/rand/v2"
	"testing"
)

const (
	testName = "Table001.bin"
	header   = 100 // the file's block
	chained  = 101 // another file with the same hash, before it
	more     = 102
	hash     = 30
	perBlock = 72
)

// testDisk makes a disk with one file, in the fast file system or the old one.
func testDisk(fast bool, content []byte) []byte {
	d := make([]byte, adfSize)
	put := func(block, at, v int) { big.PutUint32(d[block*sectorSize+at:], uint32(v)) }
	copy(d, "DOS")
	begin := oldDataBegin
	if fast {
		d[3], begin = 1, 0
	}
	put(rootBlock, kindAt, kindRoot)
	put(rootBlock, tableFirst+4*hash, chained)
	for block, name := range map[int]string{chained: "other", header: testName} {
		put(block, kindAt, kindFile)
		d[block*sectorSize+nameAt] = byte(len(name))
		copy(d[block*sectorSize+nameAt+1:], name)
	}
	put(chained, nextInChain, header)
	put(header, fileSize, len(content))
	put(header, extension, more)
	for i := 0; len(content) > 0; i++ {
		block := header
		if i >= perBlock {
			block = more
		}
		data := 200 + 3*i
		put(block, blockCount, i%perBlock+1)
		put(block, tableEnd-4-4*(i%perBlock), data)
		content = content[copy(d[data*sectorSize+begin:][:sectorSize-begin], content):]
	}
	return d
}

// split is the opposite of weave.
func split(d []byte) []byte {
	out := make([]byte, len(d))
	for i := range len(d) / 2 {
		w := big.Uint16(d[2*i:])
		for bit := range 8 {
			out[i] |= byte(w>>(2*bit+1)&1) << bit
			out[len(d)/2+i] |= byte(w>>(2*bit)&1) << bit
		}
	}
	return out
}

// ipf makes such an image of an ADF.
func ipf(adf []byte) []byte {
	record := func(name string, longs ...int) []byte {
		b := append([]byte(name), 0, 0, 0, byte(12+4*len(longs)), 0, 0, 0, 0)
		for _, v := range longs {
			b = big.AppendUint32(b, uint32(v))
		}
		return b
	}
	out := record(ipfMark)
	for track := range sectors / trackSectors {
		key := track + 1
		longs := make([]int, 17)
		longs[0], longs[1], longs[10], longs[13] = track/sides, track%sides, trackSectors, key
		out = append(out, record("IMGE", longs...)...)
		heads := make([]byte, 32*trackSectors)
		var parts []byte
		for i := range trackSectors {
			n := (i + 5) % trackSectors // they begin anywhere
			big.PutUint32(heads[32*i+28:], uint32(len(heads)+len(parts)))
			parts = append(parts, 1<<5|1, 4, 0x44, 0x89, 0x44, 0x89)
			d := make([]byte, 28, 540)
			copy(d, split([]byte{0xFF, byte(track), byte(n), 11}))
			d = append(d, split(adf[(track*trackSectors+n)*sectorSize:][:sectorSize])...)
			parts = append(append(parts, 2<<5|2, 540>>8, 540&0xFF), d...)
			parts = append(parts, 0)
		}
		blocks := append(heads, parts...)
		out = append(append(out, record("DATA", len(blocks), 0, 0, key)...), blocks...)
	}
	return out
}

func TestReadFile(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	content := make([]byte, 100*400+7)
	for i := range content {
		content[i] = byte(r.Uint32())
	}
	for _, fast := range []bool{true, false} {
		adf := testDisk(fast, content)
		for form, image := range map[string][]byte{"ADF": adf, "IPF": ipf(adf)} {
			d, err := Open(image)
			if err != nil {
				t.Fatal(form, err)
			}
			if got, err := d.ReadFile("TABLE001.BIN"); err != nil || !bytes.Equal(got, content) {
				t.Errorf("%s, fast %v: %d bytes, %v", form, fast, len(got), err)
			}
			if _, err := d.ReadFile("main.bin"); !errors.Is(err, fs.ErrNotExist) {
				t.Error(form, err)
			}
		}
	}
}

// TestDamaged changes images: this may give an error, but no panic or endless
// loop.
func TestDamaged(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	adf := testDisk(true, make([]byte, 30000))
	small := ipf(adf)[:60000]
	for n := range 600 {
		image, from, size := bytes.Clone(small), 0, 7000
		if n%2 == 0 {
			image = bytes.Clone(adf)
			from, size = []int{header, more, rootBlock}[n/2%3]*sectorSize, sectorSize
		}
		for range 1 + n%8 {
			image[from+r.IntN(size)] = byte(r.Uint32())
		}
		if d, err := Open(image); err == nil {
			d.ReadFile(testName)
		}
	}
	for _, b := range [][]byte{nil, []byte("CAPS"), make([]byte, adfSize)} {
		if d, err := Open(b); err == nil {
			if _, err := d.ReadFile(testName); err == nil {
				t.Error("a file is read from nothing")
			}
		}
	}
}
