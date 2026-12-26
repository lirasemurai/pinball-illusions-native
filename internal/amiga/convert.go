// Package amiga makes the files of the DOS version of Pinball Illusions of those
// of the Amiga versions, on floppy disks and for the CD32, which came first and
// have the same tables but The Vikings. The port then plays them as it does those
// of DOS.
package amiga

import (
	"fmt"
	"maps"

	"pinballillusions/internal/amiga/intro"
)

// Tables is how many the Amiga version has.
const Tables = 3

// An edition is one of the Amiga's. They have the same data, in part at other
// places.
type edition struct {
	name string // of the folder with the layouts
	data int    // size of the first table's records and rules, by which it is known

	// How many bytes later than on the CD32 disc things are.
	pictures [Tables]int // of the video games, in a table's data
	figures  int         // of the menu

	intro intro.Earlier
}

var editions = [...]edition{
	{name: "cd32", data: 0xA06C},                                   // 1.7
	{name: "floppy", data: 0x9FC8, pictures: [Tables]int{6, 4, 0}}, // 1.6
	{name: "early", data: 0x9FA0, pictures: [Tables]int{-34, -28, 0}, figures: -0xC0,
		intro: intro.Earlier{Lists: 20, Routines: 16}}, // 1.5, on floppy disks too
}

// editionOf tells which one the file of the first table is from.
func editionOf(table []byte) (edition, error) {
	hunks, err := readHunks(table)
	if err != nil {
		return edition{}, err
	}
	if len(hunks) >= tableHunks {
		for _, e := range editions {
			if len(hunks[hunkData]) == e.data {
				return e, nil
			}
		}
	}
	return edition{}, errOther
}

// Convert gives the files by their names in the DOS version, with slashes. read
// reads one of the disc or the disks.
func Convert(read func(name string) ([]byte, error)) (map[string][]byte, error) {
	first, err := read("Table001.bin")
	if err != nil {
		return nil, err
	}
	version, err := editionOf(first)
	if err != nil {
		return nil, err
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
