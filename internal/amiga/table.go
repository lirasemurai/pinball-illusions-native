package amiga

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// Hunks of a table's file.
const (
	hunkHeader  = 0 // pointers to all the rest, as in the DOS version
	hunkLinks   = 1 // where the balls meet something, for both layers
	hunkMasks   = 2
	hunkStage   = 3
	hunkData    = 4 // the table's records and rules
	hunkDisplay = 5
	hunkMarks   = 6 // lamps, targets
	hunkMusic   = 7
	tableHunks  = 8 // or more

	// Places in the header.
	links2      = 4 * 6
	groupsOf    = 4 * 14
	ballAt      = 4 * 21
	lampNext    = 0x10
	lampNumber  = 0x1C // only in the DOS version
	linkSize    = 4800
	angleSize   = 3150
	halfMasks   = 0x65B8
	hide1       = 0xCB70
	hide2       = 0x12DE0
	mask1Size   = 34416
	mask2Size   = 25200
	bigPicture  = 160 * 16 / 4 // the video games' pictures, in bytes of both planes
	smallPart   = 32 * 16 / 4
	soundTracks = 2
)

const mostLamps = 255

type part struct{ hunk, at, size int }

// A game is a picture of a video game's: where its planes are, and the bytes of
// one.
type game struct{ hunk, plane1, plane2, size int }

// A table says what the header does not.
type table struct {
	later    int    // bytes that the pictures in hunkData lie behind on the floppy disks
	targets  part   // size is their number
	shapes   []part // of the drop targets
	pictures []game
}

var tables = [...]table{
	{
		later:    6,
		targets:  part{hunkMarks, 0x744, 14},
		shapes:   []part{{hunkMarks, 0x730, 20}},
		pictures: []game{{hunkData, 0x8BAA, 0x8BAA + bigPicture, bigPicture}},
	},
	{
		later:   4,
		targets: part{hunkMarks, 0x622, 8},
		shapes:  []part{{}}, // none
		pictures: []game{{hunkData, 0x8786, 0x8786 + bigPicture, bigPicture},
			{hunkData, 0x8C86, 0x8C86 + bigPicture, bigPicture},
			{hunkData, 0x9186, 0x9186 + bigPicture, bigPicture}},
	},
	{
		targets: part{hunkMarks, 0x692, 10},
		shapes: []part{{hunkMarks, 0x60E, 132}, {hunkMarks, 0x60E, 132}, {hunkMarks, 0x60E, 132},
			{hunkMarks, 0x60E, 132}, {hunkMarks, 0x60E, 132}},
	},
}

func init() {
	t := &tables[0]
	for i := range 12 {
		at := 0x90AA + 2*smallPart*i
		t.pictures = append(t.pictures, game{hunkData, at, at + smallPart, smallPart})
	}
	t.pictures = append(t.pictures, game{hunkDisplay, 0x78, 0, 60})
}

// shootOut is where Law 'n Justice has the order in which windows open in its
// video game.
const shootOut, shootOutSize = 0x898A, 0x200

// convertTable makes the DOS version's files of table no, from 1, of the
// Amiga's, and gives the picture of its ball.
func convertTable(version edition, no int, program []byte) (files map[string][]byte, ball []byte, err error) {
	hunks, err := readHunks(program)
	if err != nil {
		return nil, nil, err
	}
	if len(hunks) < tableHunks {
		return nil, nil, errOther
	}
	var (
		t       = tables[no-1]
		sources = map[string][]byte{}
		out     = map[string][]byte{}
		dir     = fmt.Sprintf("DATA/S%03d/", no)
		short   = false
	)
	for i, h := range hunks {
		sources[fmt.Sprint(i)] = h
	}
	later := 0
	if version == floppy {
		later = t.later
	}
	cut := func(hunk, at, size int) []byte {
		d := hunks[hunk]
		if at < 0 || size < 0 || at+size > len(d) {
			short = true
			return nil
		}
		return d[at : at+size]
	}
	header := func(at int) int {
		if d := cut(hunkHeader, at, 4); d != nil {
			return int(big.Uint32(d))
		}
		return 0
	}

	module, err := version.build(fmt.Sprintf("table%d", no), sources)
	if err != nil {
		return nil, nil, err
	}
	name := fmt.Sprintf("SOURCE/T%03d.", no)
	out[name+"BPC"] = module.data
	for _, p := range module.pointers {
		out[name+"REL"] = little.AppendUint32(out[name+"REL"], p)
	}

	second := header(links2)
	out[dir+"LINK1"] = cut(hunkLinks, 0, linkSize)
	out[dir+"PIXELS1"] = cut(hunkLinks, linkSize, second-linkSize)
	out[dir+"LINK2"] = cut(hunkLinks, second, linkSize)
	out[dir+"PIXELS2"] = cut(hunkLinks, second+linkSize, len(hunks[hunkLinks])-second-linkSize)
	out[dir+"MASK1"] = cut(hunkMasks, 0, mask1Size)
	out[dir+"MASK2"] = cut(hunkMasks, halfMasks, mask2Size)
	out[dir+"HIDE1.M"] = cut(hunkMasks, hide1, mask2Size)
	out[dir+"HIDE2.M"] = cut(hunkMasks, hide2, mask2Size)
	if no == 1 {
		out[dir+"SPECIAL/VM_RANDO.BIN"] = cut(hunkData, shootOut+later, shootOutSize)
	}
	out[dir+"ANGLE1"] = cut(hunkData, 0, angleSize)
	out[dir+"ANGLE2"] = cut(hunkData, angleSize, angleSize)
	stage := cut(hunkStage, 0, stageSize)
	out[dir+"STAGE.M"] = stage
	out[dir+"STAGE.C"] = cut(hunkStage, coloursAt, coloursSize)
	if short {
		return nil, nil, errOther
	}

	data := hunks[hunkData]
	theirs, err := lampRecords(data, header(groupsOf), big)
	if err != nil {
		return nil, nil, err
	}
	ours, err := lampRecords(module.data, int(little.Uint32(module.data[groupsOf:])), little)
	if err != nil {
		return nil, nil, err
	}
	numbers := make([]int, len(ours))
	for i, l := range ours {
		numbers[i] = int(little.Uint16(module.data[l+lampNumber:]))
	}
	out[dir+"MASKS/LIGHTS.MGL"], err = lamps(planes(stage, stageRow, stageRows), data,
		hunks[hunkMarks], theirs, numbers)
	if err != nil {
		return nil, nil, err
	}
	if t.targets.at > len(hunks[hunkMarks]) {
		return nil, nil, errOther
	}
	if out[dir+"MASKS/DROPS.MGL"], err = targets(hunks[hunkMarks][t.targets.at:], t.targets.size); err != nil {
		return nil, nil, err
	}
	var shapes, pictures [][]byte
	for _, p := range t.shapes {
		shapes = append(shapes, cut(p.hunk, p.at, p.size))
	}
	for _, p := range t.pictures {
		if p.hunk == hunkData {
			p.plane1 += later
			p.plane2 += later
		}
		planes := slices.Concat(cut(p.hunk, p.plane1, p.size), cut(p.hunk, p.plane2, p.size))
		if !short {
			pictures = append(pictures, dots(planes, 4*p.size, p.size))
		}
	}
	out[dir+"MASKS/MASKS.MGL"] = list(shapes)
	out[dir+"SPECIAL/VM_DATA.MGL"] = list(pictures)

	if out[dir+"ANIMS/ALLANIMS.MGL"], err = animations(hunks[hunkDisplay], module.animations); err != nil {
		return nil, nil, err
	}

	songs := 0
	for _, h := range hunks[hunkMusic:] {
		for d := h; ; {
			i := bytes.Index(d, []byte("SNT!"))
			if i < 0 {
				break
			}
			d = d[i:]
			songs++
			song, err := unpackSong(d, "")
			if err != nil {
				return nil, nil, err
			}
			out[dir+[...]string{"MUSIC.MOD", "MUSIC2.MOD"}[min(songs, soundTracks)-1]] = song
			d = d[4:]
		}
	}
	if short || songs != soundTracks {
		return nil, nil, errOther
	}
	ball = cut(hunkMarks, header(ballAt), len(hunks[hunkMarks])-header(ballAt))
	return out, ball, nil
}

// lampRecords finds those of all lamps, by the groups that light up together.
func lampRecords(d []byte, groups int, order binary.ByteOrder) ([]uint32, error) {
	var (
		all  []uint32
		seen = map[uint32]bool{}
		bad  = false
	)
	long := func(at uint32) uint32 {
		if uint64(at)+lampNumber+2 > uint64(len(d)) {
			bad = true
			return 0
		}
		return order.Uint32(d[at:])
	}
	for g := long(uint32(groups)); g != 0 && !bad; g = long(uint32(groups)) {
		for l := long(g); l != 0 && !bad; l = long(l + lampNext) {
			if seen[l] || len(all) >= mostLamps {
				break
			}
			seen[l] = true
			all = append(all, l)
		}
		groups += 4
	}
	if bad || len(all) == 0 {
		return nil, errOther
	}
	return all, nil
}
