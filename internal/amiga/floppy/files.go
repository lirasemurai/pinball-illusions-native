package floppy

import (
	"errors"
	"io/fs"
	"strings"
)

// Places in the block of a file or folder. The last ones count from its end.
const (
	blockCount   = 8 // of the data blocks in this block's table
	tableFirst   = 24
	tableEnd     = sectorSize - 200 // the data blocks go backwards from here
	fileSize     = sectorSize - 188
	nameAt       = sectorSize - 80
	nextInChain  = sectorSize - 16 // with the same hash
	extension    = sectorSize - 8  // more data blocks
	kindAt       = sectorSize - 4
	rootBlock    = sectors / 2
	mostName     = 30
	kindRoot     = 1
	kindFile     = 0xFFFFFFFD
	oldDataBegin = 24 // in a data block of the old file system
)

// ReadFile gives the file with that name in the disk's root, whatever its case.
func (k *Disk) ReadFile(name string) ([]byte, error) {
	if string(k.data[:3]) != "DOS" || k.long(rootBlock, kindAt) != kindRoot {
		return nil, errors.New("the disk has no files")
	}
	seen := 0
	for at := uint32(tableFirst); at < tableEnd; at += 4 {
		for b := k.long(rootBlock, at); b != 0 && b < sectors; b = k.long(b, nextInChain) {
			if seen++; seen > sectors {
				return nil, errDamaged
			}
			d := k.data[b*sectorSize:][:sectorSize]
			n := min(int(d[nameAt]), mostName)
			if k.long(b, kindAt) == kindFile && strings.EqualFold(string(d[nameAt+1:][:n]), name) {
				return k.file(b)
			}
		}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (k *Disk) long(block, at uint32) uint32 { return big.Uint32(k.data[block*sectorSize+at:]) }

// file reads the data of the one that begins with that block.
func (k *Disk) file(block uint32) ([]byte, error) {
	size := int(k.long(block, fileSize))
	if size > adfSize {
		return nil, errDamaged
	}
	from := 0
	if k.data[3]&1 == 0 {
		from = oldDataBegin
	}
	var out []byte
	for range sectors {
		if len(out) >= size {
			return out[:size], nil
		}
		count := k.long(block, blockCount)
		if count == 0 || count > (tableEnd-tableFirst)/4 {
			break
		}
		for i := range count {
			b := k.long(block, tableEnd-4-4*i)
			if b >= sectors {
				return nil, errDamaged
			}
			out = append(out, k.data[b*sectorSize:][from:sectorSize]...)
		}
		if block = k.long(block, extension); block == 0 || block >= sectors {
			break
		}
	}
	if len(out) >= size {
		return out[:size], nil
	}
	return nil, errDamaged
}
