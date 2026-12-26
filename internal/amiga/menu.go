package amiga

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// The menu's files, and its pages in the program. The DOS version's pages, the
// words of its options and the picture for loading are its own; the Amiga's
// data have their texts in another form, or none.

// Places in the DOS version's program.
const (
	loadingPicture = 0x974
	loadingEnd     = 0x1250
	pageRecords    = 0x1554
	pageRecord     = 0x24
	creditList     = 0x1898
	tableCount     = 0x18F8
)

// menuPages are the places of the pages with the tables: with the cursor on
// each table, on its information, and with none.
var menuPages = [3][4]int{
	{0x1AE6, 0x1BD2, 0x1CBE, 0x1DAA}, {0x1B5C, 0x1C48, 0x1D34, 0x1E20}, {0x1E96, 0x1EF6, 0x1F56, 0x1FB6}}

// creditPages are the others: the number, the place, and the room for it.
type creditPage struct{ number, at, size int }

var (
	titlePage = creditPage{12, 0x2016, 21}
	keysPage  = creditPage{22, 0x2236, 56}
	namePages = []creditPage{{17, 0x2076, 102}, {14, 0x202B, 42}, {18, 0x20DC, 72}, {19, 0x2124, 69},
		{20, 0x2169, 92}, {21, 0x21C5, 69}, {15, 0x220A, 44}, {13, 0x226E, 274}}
)

// nameTitles begin the pages of the Amiga's credits that are shown.
var nameTitles = []string{"Concept and Design by", "Programming by", "Graphics by", "Music & Soundeffects by",
	"Managing by", "Produced by", "Additional Graphics by", "Game Testing by"}

// What the pages are made of (internal/port/pages.go).
const (
	pageText   = 0
	pageCentre = 1
	pageAcross = 2
	pageDown   = 3
	pageEnd    = 0xFF
)

func pageLine(kind, y int, text string) []byte {
	return append(append([]byte{byte(kind), byte(y)}, text...), 0)
}

// tableNames reads what the CD32's menu shows for the tables from tables.bin,
// where little else can be read.
func tableNames(d []byte) (names []string, err error) {
	const shortest = 4
	for _, t := range bytes.FieldsFunc(d, func(r rune) bool { return r < ' ' || r > '~' }) {
		if t = bytes.TrimSpace(t); len(t) >= shortest {
			names = append(names, string(t))
		}
	}
	if len(names) != Tables {
		return nil, errOther
	}
	return names, nil
}

// A pageWriter puts pages into the program's image.
type pageWriter struct {
	image []byte
	err   error
}

func (w *pageWriter) put(at, room int, page []byte) {
	page = append(page, pageEnd)
	if len(page) > room && w.err == nil {
		w.err = errOther
	}
	copy(w.image[at:at+room], page)
}

// addTables writes the pages with the tables, and how many there are.
func addTables(image []byte, tables []string) error {
	const (
		top, bottom = 0x60, 0x80 // of the row with the cursor
		row         = bottom - top
		left, info  = 4, 0xD8 // the two columns, and
		right       = 0x12A
		text        = 6 // rows below top
	)
	w := &pageWriter{image: image}
	put := w.put
	frame := func(x, end int) []byte {
		w := func(v int) []byte { return little.AppendUint16(nil, uint16(v)) }
		across := func(y int) []byte { return slices.Concat([]byte{pageAcross}, w(x), []byte{byte(y)}, w(end)) }
		down := func(x int) []byte { return slices.Concat([]byte{pageDown}, w(x), []byte{top, bottom}) }
		return slices.Concat(across(top), across(bottom), down(x), down(end))
	}
	for i := range tables {
		var lines []byte
		for j, name := range tables {
			lines = append(lines, pageLine(pageText, top+text+(j-i)*row, " "+name)...)
		}
		lines = append(lines, pageLine(pageText, top+text, strings.Repeat(" ", 24)+"Info")...)
		put(menuPages[0][i], 118, slices.Concat(frame(left, info), lines))
		put(menuPages[1][i], 118, slices.Concat(frame(info, right), lines))
		put(menuPages[2][i], 96, slices.Clone(lines))
	}
	for i := len(tables); i < len(menuPages[0]); i++ { // the port draws all pages
		for _, places := range menuPages {
			put(places[i], 1, nil)
		}
	}
	image[tableCount] = byte(len(tables))
	return w.err
}

// addMenu writes the menu's pages. texts is the hunk with the Amiga's credits.
func addMenu(image, texts []byte, tables []string) error {
	if err := addTables(image, tables); err != nil {
		return err
	}
	w := &pageWriter{image: image}
	put := w.put
	shown := []creditPage{titlePage}
	put(titlePage.at, titlePage.size, pageLine(pageCentre, 0x64, "Pinball Illusions"))
	for i, title := range nameTitles {
		lines, e := credits(texts, title)
		if e != nil {
			return e
		}
		put(namePages[i].at, namePages[i].size, lines)
		shown = append(shown, namePages[i])
	}
	put(keysPage.at, keysPage.size, slices.Concat(pageLine(pageCentre, 0x4C, "Press Space Bar"),
		pageLine(pageCentre, 0x6C, "for Table Menu"), pageLine(pageCentre, 0x8C, "Press ESC to quit")))
	shown = append(shown, keysPage)
	for i, p := range shown {
		little.PutUint32(image[creditList+4*i:], uint32(pageRecords+pageRecord*p.number))
	}
	little.PutUint32(image[creditList+4*len(shown):], ^uint32(0))
	return w.err
}

// credits gives the lines of the Amiga's page with that title. A line there is
// the word 2, the column of its middle, the row and the text, up to an even
// place, and a word 3 ends the page.
func credits(d []byte, title string) (page []byte, err error) {
	const (
		line, middle = 2, 160
		head         = 6
		higher       = 0x14 // rows that DOS has it higher
	)
	begin := []byte{0, line, 0, middle, 0}
	at := bytes.Index(d, append([]byte(title), 0)) - head
	for at >= 0 && at+head < len(d) && bytes.HasPrefix(d[at:], begin) {
		y := int(d[at+head-1])
		text, _, ok := bytes.Cut(d[at+head:], []byte{0})
		if !ok || y < higher {
			break
		}
		page = append(page, pageLine(pageCentre, y-higher, string(text))...)
		at += head + len(text) + 1
		at += at & 1
		for at+1 < len(d) && d[at] == 0 && d[at+1] == 0 {
			at += 2
		}
	}
	if len(page) == 0 {
		return nil, errOther
	}
	return page, nil
}

// addLoading writes the picture that is shown while files are read: the word,
// in the small font. A byte that comes n times is escape, n and the byte.
func addLoading(image, font []byte) {
	const (
		width, height = 240, 18
		escape        = 0xFF
		ink           = 1
		first         = 4 // row
		gap           = 2 // columns between the letters
		word          = "LOADING"
	)
	letters := func(draw func(x, y int)) (x int) {
		for _, char := range []byte(word) {
			head := font[4*int(char):]
			rows := font[little.Uint16(head):little.Uint16(head[4:])]
			for i := 0; i+1 < len(rows); i += 2 {
				for bit := range 16 {
					if big.Uint16(rows[i:])<<bit&0x8000 != 0 {
						draw(x+bit, first+int(head[3])+i/2)
					}
				}
			}
			x += int(head[2]) + gap
		}
		return x
	}
	picture := make([]byte, shortHead+3*256+width*height)
	for i := range 3 {
		picture[shortHead+3*ink+i] = 0x3F
	}
	dots := picture[shortHead+3*256:]
	left := (width - letters(func(x, y int) {})) / 2
	letters(func(x, y int) { dots[y*width+left+x] = ink })

	packed := append([]byte("TCB\x1A\x01"), escape)
	for len(picture) > 0 {
		n := 1
		for n < len(picture) && n < 0xFF && picture[n] == picture[0] {
			n++
		}
		packed = append(packed, escape, byte(n), picture[0])
		picture = picture[n:]
	}
	copy(image[loadingPicture:loadingEnd], packed)
}

// shortHead is the size of the head of a picture with 256 colours: the mark,
// the width, the height and the kind.
const shortHead = 10

// infoPages makes the file with the information about the tables of the
// Amiga's, one for each: a picture in seven planes, its colours, and the text.
func infoPages(files [][]byte) ([]byte, error) {
	const (
		width, height = 128, 128
		planes7       = 7
		colours       = 1 << planes7
		pictureSize   = planes7 * width / 8 * height
		coloursSize   = 3 * colours
		reserved      = 16 // the page sets this colour itself
	)
	out := little.AppendUint32(nil, uint32(len(files)))
	start := len(out) + 4*len(files)
	var pages []byte
	for _, f := range files {
		hunks, err := readHunks(f)
		if err != nil {
			return nil, err
		}
		d := hunks[0]
		if len(d) < pictureSize+coloursSize {
			return nil, errOther
		}
		dots := make([]byte, width*height)
		var used [colours]bool
		for i := range dots {
			x, y := i%width, i/width
			for p := range planes7 {
				b := d[(y*planes7+p)*width/8+x/8]
				dots[i] |= b >> (7 - x%8) & 1 << p
			}
			used[dots[i]] = true
		}
		palette := make([]byte, 3*256)
		for i, v := range d[pictureSize:][:coloursSize] {
			palette[i] = v >> 2
		}
		if used[reserved] {
			spare := slices.Index(used[2:], false)
			if spare < 0 {
				return nil, errOther
			}
			spare += 2
			copy(palette[3*spare:], palette[3*reserved:][:3])
			for i := range dots {
				if dots[i] == reserved {
					dots[i] = byte(spare)
				}
			}
		}
		text, _, _ := bytes.Cut(d[pictureSize+coloursSize:], []byte{0})
		text = bytes.Replace(text, []byte("BLUE button"), []byte("ESC"), 1)
		out = little.AppendUint32(out, uint32(start+len(pages)))
		head := []byte("RIX3")
		head = little.AppendUint16(little.AppendUint16(head, width), height)
		pages = slices.Concat(pages, append(head, 0xAF, 0), palette, dots, text, []byte{0})
	}
	return append(out, pages...), nil
}

// optionTexts makes the file with the words of the options screen, which the
// Amiga's version has not. All languages get the same.
func optionTexts() []byte {
	const (
		languages   = 3
		index       = 4 * languages
		title, help = 0xF0, 0xF4
		values      = 0x100
		indexSize   = values + 4
		width       = 32
	)
	texts := []string{" Pinball Illusions Options ",
		"Choose with the cursor keys.", "Enter changes a setting.", "Esc leaves the program."}
	var lines []string
	for _, o := range []struct {
		name   string
		values []string
	}{
		{"BALLS PER GAME", []string{"THREE", "FIVE"}},
		{"TABLE ANGLE", []string{"NORMAL", "HIGH", "VERY HIGH", "VERY LOW", "LOW"}},
		{"SCROLLING", []string{"MEDIUM", "SMOOTH", "FAST"}},
		{"MULTIBALL MAXIMUM", []string{"SIX", "THREE", "FOUR", "FIVE"}},
		{"TILT SENSITIVITY", []string{"NORMAL", "EARTHQUAKE"}},
		{"RESOLUTION", []string{"VGA 360x350", "SVGA 640x480", "SVGA 800x600", "VGA 320x240"}},
	} {
		for _, v := range o.values {
			lines = append(lines, fmt.Sprintf("%s%*s", o.name, width-len(o.name), v))
		}
	}
	for _, l := range []string{"EXIT WITHOUT SAVING", "SAVE AND EXIT"} {
		left := (width + len(l)) / 2
		lines = append(lines, fmt.Sprintf("%*s%*s", left, l, width-left, ""))
	}
	texts = append(texts, strings.Join(lines, "\x00"))

	out := make([]byte, index+indexSize)
	for i := range languages {
		little.PutUint32(out[4*i:], index)
	}
	for i, at := range []int{title, help, help + 4, help + 8, values} {
		little.PutUint32(out[index+at:], uint32(len(out)))
		out = append(append(out, texts[i]...), 0)
	}
	return out
}

// menuSong is the music of the menu: the only packed part of its file.
func menuSong(d []byte) ([]byte, error) {
	const mark, sizeBefore = "ATN!", 4
	i := bytes.Index(d, []byte(mark))
	if i < 0 {
		return nil, errOther
	}
	song, err := explode(d[i:])
	if err != nil {
		return nil, err
	}
	if len(song) < sizeBefore {
		return nil, errOther
	}
	return unpackSong(song[sizeBefore:], "")
}
