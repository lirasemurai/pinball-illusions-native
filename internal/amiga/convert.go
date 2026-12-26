// Package amiga makes the files of the DOS version of Pinball Illusions of those
// of the Amiga CD32 version, which came first and has the same tables but The
// Vikings. The port then plays them as it does those of DOS.
package amiga

import (
	"fmt"
	"maps"
)

// Tables is how many the Amiga version has.
const Tables = 3

// Convert gives the files by their names in the DOS version, with slashes. read
// reads one of the CD.
func Convert(read func(name string) ([]byte, error)) (map[string][]byte, error) {
	out := map[string][]byte{}
	var balls [][]byte
	for no := 1; no <= Tables; no++ {
		d, err := read(fmt.Sprintf("Table%03d.bin", no))
		if err != nil {
			return nil, err
		}
		files, ball, err := convertTable(no, d)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, files)
		balls = append(balls, ball)
	}
	files, err := convertProgram(read, balls)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, files)
	return out, nil
}
