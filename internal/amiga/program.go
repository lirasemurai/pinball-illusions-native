package amiga

import (
	"bytes"
	"fmt"
	"maps"
	"slices"

	"pinballillusions/internal/amiga/intro"
)

// Places in the DOS version's program, which the port reads its data from.
const (
	ballPictures  = 0x26957 // where the code is that draws each table's
	ballCode      = 0xE80
	introPictures = 0x7792 // names of files, which the program lacks at first
	introSong     = 0x80BC
	flipperShape  = 0x14E4E // rows of a flipper at each angle, in the third byte

	fontHunk  = "m5"
	menuHunk  = "n3"
	menuTexts = "n4"
)

// fonts are those of the display: place and size.
var fonts = [...]struct {
	name     string
	at, size int
}{
	{"FONT1A.M", 0x1404, 1410}, {"FONT1B.M", 0x198A, 1128}, {"FONT2A.M", 0x1DF6, 1260},
	{"FONT2B.M", 0x22E6, 1008}, {"FONT3.M", 0x26DA, 390}}

// figures are the pictures behind the menu.
var figures = [...]struct {
	name string
	at   int
}{{"CUBE.RIX", 0x1D20}, {"TUBE.RIX", 0xD528}, {"TORUS.RIX", 0x18D30}}

// ballCodeOf writes a ball's picture as the DOS version has it: as code that
// sets its pixels, for every fourth column in turn, first in the even ones of
// these and then in the odd. The port reads the pixels from it.
func ballCodeOf(d []byte) ([]byte, error) {
	const (
		rowBytes = 4
		rows     = 17
		row      = 336 / 4 // of the screen
	)
	if len(d) < rowBytes*rows*stagePlanes {
		return nil, errOther
	}
	pixels := planes(d, rowBytes, rows)
	var code []byte
	for half := range 8 {
		for y := range rows {
			for x := half / 2; x < 8*rowBytes; x += 4 {
				at := y*row + x/4
				colour := pixels[y*8*rowBytes+x]
				if colour == 0 || at&1 != half&1 {
					continue
				}
				// test gs:[eax], al; jne over; mov [eax+at], colour
				code = append(code, 0x65, 0x84, 0x00, 0x75, 0x07, 0xC6, 0x80)
				code = append(little.AppendUint32(code, uint32(at)), colour)
			}
		}
	}
	if len(code) > ballCode-16 {
		return nil, errOther
	}
	return code, nil
}

// flippers puts the planes of the flippers' pictures in the DOS version's order.
// Between the angles that they go through there are some without a picture.
func flippers(d []byte, shapes []byte) ([]byte, error) {
	const (
		angles          = 120
		firstGap, after = 85, 96 // these have none
		row             = 8      // bytes
		spare           = 2      // rows
	)
	rows := func(angle int) int { return int(shapes[4*angle+2]) + spare }
	size, end := 0, len(d)
	for a := range angles {
		size += 4 * row * rows(a)
		if a >= after {
			end -= 4 * row * rows(a)
		}
	}
	out := make([]byte, size)
	from, to := 0, 0
	for a := range angles {
		n := rows(a)
		if a == after {
			from = end
		}
		if a < firstGap || a >= after {
			if from < 0 || from+4*row*n > len(d) {
				return nil, errOther
			}
			for y := range n {
				copy(out[to+4*row*y:], d[from+2*row*y:][:2*row])
				copy(out[to+4*row*y+2*row:], d[from+2*row*(n+y):][:2*row])
			}
			from += 4 * row * n
		}
		to += 4 * row * n
	}
	return out, nil
}

// convertProgram makes ILLUSION.386 and the files with fonts and pictures.
// balls are those of the tables.
func convertProgram(version edition, read func(string) ([]byte, error), balls [][]byte) (map[string][]byte, error) {
	sources := map[string][]byte{}
	for name, prefix := range map[string]string{"main.bin": "m", "menudata.bin": "n"} {
		d, err := read(name)
		if err != nil {
			return nil, err
		}
		hunks, err := readHunks(d)
		if err != nil {
			return nil, err
		}
		for i, h := range hunks {
			sources[fmt.Sprint(prefix, i)] = h
		}
	}
	program, err := version.build("program", sources)
	if err != nil {
		return nil, err
	}
	image := program.data
	for i, b := range balls {
		code, err := ballCodeOf(b)
		if err != nil {
			return nil, err
		}
		at := little.Uint32(image[ballPictures+4*i:])
		if uint64(at)+ballCode > uint64(len(image)) {
			return nil, errOther
		}
		copy(image[at:][:ballCode], append(code, make([]byte, ballCode-len(code))...))
	}

	out := map[string][]byte{}
	cut := func(hunk string, at, size int) []byte {
		if at+size > len(sources[hunk]) {
			err = errOther
			return nil
		}
		return sources[hunk][at:][:size]
	}
	for _, f := range fonts {
		out["DATA/MISC/"+f.name] = cut(fontHunk, f.at, f.size)
	}
	flips, e := read("flipdat1.bin")
	if e != nil {
		return nil, e
	}
	if out["DATA/MISC/FLIPDAT1.M"], e = flippers(flips, image[flipperShape:]); e != nil {
		return nil, e
	}

	const (
		pictureHead = 0x3A
		figureSize  = 23552
		charRows    = 1446
	)
	for _, f := range figures {
		out["CHOOSER/"+f.name] = slices.Concat(make([]byte, pictureHead), cut(menuHunk, f.at+version.figures, figureSize))
	}
	// The menu's font has two planes; DOS has four.
	font := make([]byte, pictureHead, pictureHead+8*charRows)
	font[4] = 16 // dots in a row
	chars := cut(menuHunk, 0, 4*charRows)
	for i := 0; i < len(chars); i += 4 {
		font = append(append(font, chars[i:i+4]...), 0, 0, 0, 0)
	}
	out["CHOOSER/MENUCHAR.RIX"] = font
	if err != nil {
		return nil, err
	}

	const headerSize = 0x24
	small, err := version.build("font", sources)
	if err != nil {
		return nil, err
	}
	out["CHOOSER/TINYFONT.FNT"] = small.data
	addLoading(image, small.data)
	names, err := read("tables.bin")
	if err != nil {
		return nil, err
	}
	tables, err := tableNames(names)
	if err != nil {
		return nil, err
	}
	if err := addMenu(image, sources[menuTexts], tables); err != nil {
		return nil, err
	}
	var pages [][]byte
	for no := range Tables {
		d, err := read(fmt.Sprintf("table%03d.mnu", no+1))
		if err != nil {
			return nil, err
		}
		pages = append(pages, d)
	}
	if out["CHOOSER/INFODATA.MGL"], err = infoPages(pages); err != nil {
		return nil, err
	}
	song, err := read("music001.bin")
	if err != nil {
		return nil, err
	}
	if out["CHOOSER/MOD.MUS"], err = menuSong(song); err != nil {
		return nil, err
	}
	if d, err := read("intro.bin"); err == nil {
		if files, err := introFiles(d, version.intro); err == nil { // else the game goes without
			maps.Copy(out, files)
			copy(image[introPictures:], "intro\\CD32.INT\x00")
			copy(image[introSong:], "intro\\MOD.INT\x00")
		}
	}
	out["SETSOUND/SETSOUND.DAT"] = optionTexts()
	out["NOSOUND.SDR"] = []byte{0xCB} // a driver that returns; the port has its own

	header := make([]byte, headerSize)
	little.PutUint32(header[4:], uint32(len(image)))
	out["ILLUSION.386"] = append(header, image...)
	return out, nil
}

// introFiles makes the files of the intro.
func introFiles(d []byte, by intro.Earlier) (map[string][]byte, error) {
	const sizeBefore = 4
	var parts [4][]byte // the program, the pictures, the copper lists and the music
	for i := range parts {
		at := bytes.Index(d, []byte("ATN!"))
		if at < 0 {
			return nil, errOther
		}
		d = d[at:]
		p, err := explode(d)
		if err != nil {
			return nil, err
		}
		if len(p) < sizeBefore {
			return nil, errOther
		}
		parts[i], d = p[sizeBefore:], d[1:]
	}
	pictures, err := intro.Pack(parts[0], parts[1], parts[2], by)
	if err != nil {
		return nil, err
	}
	song, err := unpackSong(parts[3], "")
	return map[string][]byte{"INTRO/CD32.INT": pictures, "INTRO/MOD.INT": song}, err
}
