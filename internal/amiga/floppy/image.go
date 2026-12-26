// Package floppy reads the files on images of Amiga floppy disks: ADF, which
// holds the sectors, and IPF, which holds the tracks as they are on the disk.
package floppy

import (
	"encoding/binary"
	"errors"
)

const (
	sectorSize   = 512
	trackSectors = 11
	sides        = 2
	sectors      = 80 * sides * trackSectors

	adfSize = sectors * sectorSize
)

var (
	big = binary.BigEndian

	errDamaged = errors.New("the disk image is damaged")
)

// A Disk is the sectors of a disk.
type Disk struct{ data []byte }

// Open takes the contents of an image.
func Open(image []byte) (*Disk, error) {
	if len(image) >= len(ipfMark) && string(image[:len(ipfMark)]) == ipfMark {
		return readIPF(image)
	}
	if len(image) < adfSize {
		return nil, errors.New("not an image of an Amiga disk")
	}
	return &Disk{image[:adfSize]}, nil
}

const ipfMark = "CAPS"

// readIPF decodes the tracks of an IPF. It is a row of records, each with a
// name, its size and a checksum. An IMGE record describes a track, and the DATA
// record with the same key has its blocks, which are the sectors: a descriptor
// for each, and lists of the parts of a block, such as marks and data.
func readIPF(image []byte) (*Disk, error) {
	const (
		recordHead = 12
		dataHead   = 28 // of a DATA record: the size of what follows it, bits, checksum, key

		cylinder, side = 12, 16 // in an IMGE record
		blockCount     = 52
		imageKey       = 64
		imageSize      = 68

		descriptor = 32
		partsAt    = 28 // in a descriptor

		mostKeys = 1 << 10
	)
	type track struct{ number, blocks int }
	var (
		tracks = map[uint32]track{}
		disk   = &Disk{make([]byte, adfSize)}
	)
	for len(image) >= recordHead {
		size := int(big.Uint32(image[4:]))
		if size < recordHead || size > len(image) {
			return nil, errDamaged
		}
		record := image[:size]
		image = image[size:]
		switch string(record[:4]) {
		case "IMGE":
			if len(record) < imageSize || len(tracks) >= mostKeys {
				return nil, errDamaged
			}
			at := func(i int) int { return int(big.Uint32(record[i:])) }
			tracks[big.Uint32(record[imageKey:])] = track{sides*at(cylinder) + at(side), at(blockCount)}
		case "DATA":
			if len(record) < dataHead {
				return nil, errDamaged
			}
			extra := int(big.Uint32(record[recordHead:]))
			if extra < 0 || extra > len(image) {
				return nil, errDamaged
			}
			blocks := image[:extra]
			image = image[extra:]
			t := tracks[big.Uint32(record[dataHead-4:])]
			if t.blocks < 0 || t.blocks > len(blocks)/descriptor {
				return nil, errDamaged
			}
			for i := range t.blocks {
				parts := int(big.Uint32(blocks[i*descriptor+partsAt:]))
				if parts < 0 || parts > len(blocks) {
					return nil, errDamaged
				}
				disk.sector(t.number, blockData(blocks[parts:]))
			}
		}
	}
	return disk, nil
}

// blockData joins the data of a block's parts. A part begins with a byte, its
// kind and the size of its size.
func blockData(d []byte) (data []byte) {
	const (
		kinds     = 0x1F
		kindData  = 2
		sizeShift = 5
	)
	for len(d) > 0 && d[0] != 0 {
		kind, bytes := d[0]&kinds, int(d[0]>>sizeShift)
		d = d[1:]
		if bytes > len(d) {
			return nil
		}
		size := 0
		for _, b := range d[:bytes] {
			size = size<<8 | int(b)
		}
		d = d[bytes:]
		if size < 0 || size > len(d) {
			return nil
		}
		if kind == kindData {
			data = append(data, d[:size]...)
		}
		d = d[size:]
	}
	return data
}

// sector puts one into its place, if it is one of AmigaDOS: a head with the
// track and the sector, a label, checksums and the data. Its longs have their
// odd bits first and then the even ones. A disk may have other tracks too.
func (k *Disk) sector(track int, d []byte) {
	const (
		dataAt = 28
		size   = dataAt + sectorSize
		format = 0xFF
	)
	if len(d) < size {
		return
	}
	head := weave(d[:4])
	if head[0] != format || int(head[1]) != track || head[2] >= trackSectors {
		return
	}
	if at := (track*trackSectors + int(head[2])) * sectorSize; at < len(k.data) {
		copy(k.data[at:], weave(d[dataAt:size]))
	}
}

// weave joins the odd bits in the first half of d with the even ones in the
// second.
func weave(d []byte) []byte {
	out := make([]byte, len(d))
	for i := range len(d) / 2 {
		var w uint16
		for bit := range 8 {
			w |= uint16(d[i]>>bit&1)<<(2*bit+1) | uint16(d[len(d)/2+i]>>bit&1)<<(2*bit)
		}
		big.PutUint16(out[2*i:], w)
	}
	return out
}
