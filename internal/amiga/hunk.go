package amiga

import (
	"encoding/binary"
	"errors"
)

var big = binary.BigEndian

// readHunks gives the parts of an Amiga program, which the system may load
// anywhere, without the lists of the pointers in them.
func readHunks(d []byte) ([][]byte, error) {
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
