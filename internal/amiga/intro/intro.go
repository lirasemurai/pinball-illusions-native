// Package intro plays the intro of the Amiga CD32 version: the animations and
// pictures that the DOS version has too, but in more colours, and the names of
// the makers. It goes by the lists in the original's program; the routines
// have their addresses there.
package intro

import (
	"errors"
	"image"
	"runtime"
	"slices"
)

// Rate is how many pictures there are in a second.
const Rate = 50

// Places in the program.
const (
	eventList = 0x868  // time and routine, a word each
	tablesEnd = 0x1162 // with the start of what is behind the last one

	routineBase = 4 // what the list has more

	fadeWhite      = 0x0B6C // lists of colours: what to and where
	fadeOut        = 0x0C4C
	fadeSky        = 0x0D2C
	fadeName       = 0x0E0C
	fadeOtherName  = 0x0ED4
	fadeFirst      = 0x0F9C
	fadeCut        = 0x0FE0
	fadeLast       = 0x1024
	fadePicture    = 0x1074
	fadeLogo       = 0x10B8
	fadeGrounds    = 0x1108
	fadeGroundsOff = 0x1134
)

// Places in the pictures' data, which are packed.
const (
	animation = 0x1C0
	sky       = 0x1325C
	drawing   = 0x18654
)

// names are those of the makers, as they take turns in two places.
var names = [...]int{0x72D18, 0x738C0, 0x74323, 0x74D58, 0x75886, 0x762B5}

// Places in the video memory.
const (
	videoSize = 0x3CF00
	shownAt   = 0x4B00 // the drawing or the sky
	pictureAt = 0xE100
	nameAt    = 0x33900
	otherAt   = 0x38400

	lowSize  = 120 * lowWidth / 8 // a plane
	highSize = 120 * Width / 8
	logoSize = 201 * Width / 8

	animated = 2 * lowSize // the two planes of the animation
)

// Copper lists, and where they name the planes.
const (
	blankList     = 0
	drawingList   = 0x10
	drawingPlanes = 0x106
	animPlanes    = 0x12E
	skyList       = 0x148C
	skyPlanes     = 0x14FE
	namePlanes    = 0x151E
	otherPlanes   = 0x152E
)

// parts of the file, each behind its size.
const parts = 3

// Earlier says how many bytes nearer to its start an older program has things.
type Earlier struct{ Lists, Routines int }

// Pack makes the file that Play reads: the lists in the program, the pictures
// and the copper lists.
func Pack(program, pictures, lists []byte, by Earlier) ([]byte, error) {
	if len(program) < tablesEnd-by.Lists {
		return nil, errDamaged
	}
	tables := slices.Clone(program[eventList-by.Lists : tablesEnd-by.Lists])
	for at := 2; at < fadeWhite-eventList; at += 4 {
		big.PutUint16(tables[at:], big.Uint16(tables[at:])+uint16(by.Routines))
	}
	var out []byte
	for _, p := range [parts][]byte{tables, pictures, lists} {
		out = append(big.AppendUint32(out, uint32(len(p))), p...)
	}
	return out, Play(out, func(bool) bool { return true }, nil)
}

var (
	errDamaged = errors.New("the intro is damaged")
	errSkipped = errors.New("skipped")
)

type player struct {
	screen
	tables   []byte
	pictures []byte
	lists    []byte // the copper's
	changed  bool

	frame func(start bool) bool
	time  int // pictures so far
	start bool
	next  int // place of the animation's next picture
	shown int // which of its two places in the video memory is seen
}

// Play plays the file. frame is called after every picture, for the first
// time before there is one, and tells whether to go on; start is true when the
// music begins. Without an image, nothing is drawn.
func Play(file []byte, frame func(start bool) bool, img *image.RGBA) error {
	return play(file, frame, img, func(*player) {})
}

// play is Play, and gives begin the player before it starts.
func play(file []byte, frame func(start bool) bool, img *image.RGBA, begin func(*player)) (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case runtime.Error: // a place outside of the data
			err = errDamaged
		default:
			if r != errSkipped {
				panic(r)
			}
		}
	}()
	var p [parts][]byte
	for i := range p {
		if len(file) < 4 || uint64(big.Uint32(file)) > uint64(len(file)-4) {
			return errDamaged
		}
		n := big.Uint32(file)
		p[i], file = file[4:][:n:n], file[4+n:]
	}
	pl := &player{tables: p[0], pictures: p[1], lists: slices.Clone(p[2]), frame: frame, next: animation}
	pl.video, pl.image = make([]byte, videoSize), img
	pl.list = pl.lists[blankList:]
	begin(pl)
	return pl.play()
}

// wait lets the picture be seen.
func (p *player) wait() {
	if p.image != nil && p.changed {
		p.draw()
	}
	p.changed = false
	if !p.frame(p.start) {
		panic(errSkipped)
	}
	p.start = false
	p.time++
}

// play runs the events, one in a picture at most. The original is late after a
// fade, and then rushes through some pictures of the animation; here they keep
// their distance, and the next pause makes up for it.
func (p *player) play() error {
	const animated = 3 // at most, from one picture of the animation to the next
	due, last := 0, 0  // the last event: when it was to be, and when it was
	for at := 0; ; {
		p.wait()
		next := int(big.Uint16(p.tables[at:]))
		if p.time < next || next-due <= animated && p.time < last+next-due {
			continue
		}
		due, last = next, p.time
		routine := int(big.Uint16(p.tables[at+2:])) - routineBase
		at += 4
		switch routine {
		case 0x26A:
			p.start = true
		case 0x274:
			p.animate()
		case 0x2B8:
			p.showNames()
			return nil
		case 0x46A:
			p.showDrawing(fadeFirst)
		case 0x4D6:
			p.showDrawing(fadeCut)
		case 0x542:
			p.showDrawing(fadeLast)
		case 0x5AE: // Dreams
			p.showPicture(0x1D054, 0x2E8, 0x35A, highSize, fadePicture)
		case 0x5F6: // Fantasies
			p.showPicture(0x2CF0E, 0x5C4, 0x636, highSize, fadePicture)
		case 0x63E: // Illusions
			p.showPicture(0x3E868, 0x197C, 0x19EE, highSize, fadePicture)
		case 0x686: // 21st Century
			p.showPicture(0x4FD40, 0x8A0, 0x912, logoSize, fadeLogo)
		case 0x6CE: // Digital Illusions
			p.showPicture(0x61C86, 0x11AC, 0x121E, highSize, fadeLogo)
		case 0x716:
			p.fade(fadeGrounds)
		case 0x722:
			p.fade(fadeGroundsOff)
		case 0x72E:
			p.setColours(fadeGroundsOff)
		case 0x1CE: // the end
			return nil
		default:
			return errDamaged
		}
	}
}

// unpack puts a picture into the video memory, where the bytes that it skips
// stay. It gives the place behind it.
func (p *player) unpack(from, to int) (next int) {
	in := p.pictures[from:]
	size := len(in)
	take := func(n int) []byte {
		b := in[:n]
		in = in[n:]
		return b
	}
	for range int(big.Uint16(take(2))) + 1 {
		switch n := int(take(1)[0]); {
		case n == 0:
			to += int(big.Uint16(take(2)))
		case n < 0x80:
			b := take(1)[0]
			for i := range n {
				p.video[to+i] = b
			}
			to += n
		default:
			n = n&0x7F + 1
			copy(p.video[to:][:n], take(n))
			to += n
		}
	}
	p.changed = true
	return from + size - len(in)
}

// planes has a copper list show some, one behind the other.
func (p *player) planes(list, count, at, size int) {
	for i := range count {
		big.PutUint16(p.lists[list+8*i:], uint16(at>>16))
		big.PutUint16(p.lists[list+8*i+4:], uint16(at))
		at += size
	}
	p.changed = true
}

func (p *player) show(list int) {
	p.list = p.lists[list:]
	p.changed = true
}

// animate draws the next picture of the animation over a copy of the last.
func (p *player) animate() {
	hidden := animated - p.shown
	copy(p.video[hidden:][:animated], p.video[p.shown:][:animated])
	p.next = p.unpack(p.next, hidden)
	p.shown = hidden
	p.planes(animPlanes, 2, p.shown, lowSize)
}

func (p *player) showDrawing(colours int) {
	p.unpack(drawing, shownAt)
	p.planes(animPlanes, 2, p.shown, lowSize)
	p.planes(drawingPlanes, 5, shownAt, lowSize)
	p.show(drawingList)
	p.fade(colours)
}

// showPicture fades what is on the screen out and shows another picture.
func (p *player) showPicture(from, list, planes, size, colours int) {
	p.unpack(from, pictureAt)
	p.planes(planes, 8, pictureAt, size)
	p.fade(colours)
	p.show(list)
}

// showNames has the names of the makers come and go over a sky.
func (p *player) showNames() {
	const first, long = 185, 175 // pictures
	rest := func(n int, work func()) {
		until := p.time + n
		work()
		for p.time < until {
			p.wait()
		}
	}
	nothing := func() {}
	places := [...]int{nameAt, otherAt}
	fades := [...]int{fadeName, fadeOtherName}

	p.unpack(sky, shownAt)
	p.unpack(names[0], places[0])
	p.unpack(names[1], places[1])
	p.planes(skyPlanes, 4, shownAt, highSize)
	p.planes(namePlanes, 2, places[0], highSize)
	p.planes(otherPlanes, 2, places[1], highSize)
	p.show(skyList)
	p.setColours(fadeWhite)
	p.fade(fadeSky)
	rest(first, nothing)
	for i := range names {
		p.fade(fades[i%2])
		rest(long, func() {
			if next := i + 1; i > 0 && next < len(names) { // where nothing is seen now
				p.unpack(names[next], places[next%2])
			}
		})
	}
	p.fade(fadeSky)
	rest(long, nothing)
	p.fade(fadeOut)
}

// ramp is some colours in a row: where they are, and where in the lists.
type ramp struct{ from, to, step, count int }

// ramps reads a list of them: how many steps, a time that the original does
// not take, and the ramps. A zero is behind them, and then the next list; the
// ramps may begin with a zero too, but not go on like a list.
func (p *player) ramps(list int) (steps int, out []ramp) {
	d := p.tables[list-eventList:]
	steps = int(big.Uint16(d))
	for d = d[4:]; ; d = d[12:] {
		out = append(out, ramp{int(big.Uint32(d)), int(big.Uint32(d[4:])),
			int(big.Uint16(d[8:])), int(big.Uint16(d[10:])) + 1})
		if big.Uint32(d[12:]) == 0 && big.Uint16(d[16:]) != 0 {
			return steps, out
		}
	}
}

func (p *player) setColours(list int) {
	_, ramps := p.ramps(list)
	for _, r := range ramps {
		for i := range r.count {
			copy(p.lists[r.to+i*r.step:][:2], p.pictures[r.from+2*i:])
		}
	}
	p.changed = true
}

// fade brings the colours nearer, by one of 16 steps in each picture.
func (p *player) fade(list int) {
	steps, ramps := p.ramps(list)
	for range steps {
		p.wait()
		for _, r := range ramps {
			for i := range r.count {
				at := p.lists[r.to+i*r.step:]
				to, now := big.Uint16(p.pictures[r.from+2*i:]), big.Uint16(at)
				for one := uint16(1); one < 1<<12; one <<= 4 {
					switch a, b := now&(15*one), to&(15*one); {
					case a < b:
						now += one
					case a > b:
						now -= one
					}
				}
				big.PutUint16(at, now)
			}
		}
		p.changed = true
	}
}
