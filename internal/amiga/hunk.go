package amiga

import (
	"encoding/binary"
	"errors"
)

var big = binary.BigEndian

// packedMark begins a program in the form of the floppy version.
const packedMark = "TSL!"

// readHunks gives the parts of an Amiga program, which the system may load
// anywhere, without the lists of the pointers in them.
func readHunks(d []byte) ([][]byte, error) {
	if len(d) >= len(packedMark) && string(d[:len(packedMark)]) == packedMark {
		return readPacked(d)
	}
	const (
		header, code, data, bss, relocs, end = 0x3F3, 0x3E9, 0x3EA, 0x3EB, 0x3EC, 0x3F2

		mostBytes = 1 << 24
	)
	bad := errors.New("a damaged Amiga program")
	long := func() (uint32, bool) {
		if len(d) < 4 {
			return 0, false
		}
		v := big.Uint32(d)
		d = d[4:]
		return v, true
	}
	if v, ok := long(); !ok || v != header {
		return nil, errors.New("not an Amiga program")
	}
	if v, ok := long(); !ok || v != 0 || len(d) < 12 {
		return nil, bad
	}
	count := big.Uint32(d)
	d = d[12:]
	if uint64(count)*4 > uint64(len(d)) {
		return nil, bad
	}
	d = d[4*count:]
	var hunks [][]byte
	for len(d) > 0 {
		kind, ok := long()
		if !ok {
			return nil, bad
		}
		switch kind & 0x3FFFFFFF {
		case code, data:
			n, ok := long()
			if !ok || uint64(n)*4 > uint64(len(d)) {
				return nil, bad
			}
			hunks = append(hunks, d[:4*n])
			d = d[4*n:]
		case bss:
			n, ok := long()
			if !ok || n > mostBytes/4 {
				return nil, bad
			}
			hunks = append(hunks, make([]byte, 4*n))
		case relocs:
			for {
				n, ok := long()
				if !ok {
					return nil, bad
				}
				if n == 0 {
					break
				}
				if uint64(n)*4+4 > uint64(len(d)) {
					return nil, bad
				}
				d = d[4+4*n:]
			}
		case end:
		default:
			return nil, bad
		}
	}
	if len(hunks) != int(count) {
		return nil, bad
	}
	return hunks, nil
}

// readPacked does it for the floppy version, whose loader has a form of its own:
// how many parts there are, the kind and the size of each, and then the parts,
// packed. Unpacked, a part has its size, its bytes, and the pointers in them.
func readPacked(d []byte) ([][]byte, error) {
	const (
		countAt, first = 4, 6
		record         = 8
		empty          = 1 << 16 // in the kind: the part is not in the file

		packedEnd = 8 // in a packed part, whose trailer and checksum follow
		behind    = 46 + 4
		mostBytes = 1 << 24
	)
	bad := errors.New("a damaged Amiga program")
	if len(d) < first {
		return nil, bad
	}
	count := int(big.Uint16(d[countAt:]))
	at := first + count*record
	if at > len(d) {
		return nil, bad
	}
	var hunks [][]byte
	for i := range count {
		kind, size := big.Uint32(d[first+i*record:]), big.Uint32(d[first+i*record+4:])
		if kind&empty != 0 {
			if size > mostBytes {
				return nil, bad
			}
			hunks = append(hunks, make([]byte, size))
			continue
		}
		part, err := explode(d[at:])
		if err != nil {
			return nil, err
		}
		if len(part) < 4 || uint64(big.Uint32(part)) > uint64(len(part)-4) {
			return nil, bad
		}
		hunks = append(hunks, part[4:][:big.Uint32(part)])
		at = min(at+int(big.Uint32(d[at+packedEnd:]))+behind, len(d))
	}
	return hunks, nil
}
