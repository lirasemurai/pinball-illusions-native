// Package amiga makes the files of the DOS version of Pinball Illusions of those
// of the Amiga versions, on floppy disks and for the CD32, which came first and
// have the same tables but The Vikings. The port then plays them as it does those
// of DOS.
package amiga

import (
	"bytes"
	"fmt"
	"maps"
)

// Tables is how many the Amiga version has.
const Tables = 3

// An edition is one of the Amiga's. They have the same data, in part at other
// places. Its name is that of the folder with the layouts.
type edition string

const (
	cd32   edition = "cd32"
	floppy edition = "floppy"
)

// Convert gives the files by their names in the DOS version, with slashes. read
// reads one of the disc or the disks.
func Convert(read func(name string) ([]byte, error)) (map[string][]byte, error) {
	program, err := read("main.bin")
	if err != nil {
		return nil, err
	}
	version := cd32
	if bytes.HasPrefix(program, []byte(packedMark)) {
		version = floppy
	}
	out := map[string][]byte{}
	var balls [][]byte
	for no := 1; no <= Tables; no++ {
		d, err := read(fmt.Sprintf("Table%03d.bin", no))
		if err != nil {
			return nil, err
		}
		files, ball, err := convertTable(version, no, d)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, files)
		balls = append(balls, ball)
	}
	files, err := convertProgram(version, read, balls)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, files)
	return out, nil
}
