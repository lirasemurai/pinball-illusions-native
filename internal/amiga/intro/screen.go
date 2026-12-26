package intro

import (
	"encoding/binary"
	"image"
)

// The size of the picture, in dots of the high resolution. The original's
// pictures have 120, 201 or 240 lines and end above the middle of a PAL
// screen; here they are in the middle.
const (
	Width  = 640
	Height = 240

	lowWidth  = Width / 2
	maxPlanes = 8
	colours   = 256
)

var big = binary.BigEndian

// What a copper list sets, of the registers that matter here.
const (
	regPlanes  = 0x0E0 // where each lies, two words
	regMode    = 0x100
	regBank    = 0x106 // of the colours
	regColours = 0x180

	bankSize = 32
	lowBits  = 1 << 9 // of regBank: the colours' other four bits

	highRes   = 1 << 15 // of regMode
	holds     = 1 << 11 // hold and modify
	anyPlanes = 0x7010
)

// screen is the part of the Amiga's AGA chips that the intro uses.
type screen struct {
	list      []byte // the copper's instructions
	video     []byte // the bit planes
	high, low [colours]uint16
	image     *image.RGBA
}

// draw shows what the list says.
func (s *screen) draw() {
	var (
		planes [maxPlanes]uint32
		mode   uint16
		bank   int
		low    bool
		line   int // where the last picture ended or this one begins
		waited int // the line that the copper has reached
		later  int // lines, when the counter of the list has started over
	)
	for i := range s.image.Pix {
		s.image.Pix[i] = 0
		if i%4 == 3 {
			s.image.Pix[i] = 0xFF
		}
	}
	until := func(end int) {
		if above := (Height - (end - line)) / 2; mode&anyPlanes != 0 {
			for y := range end - line {
				s.drawLine(above+y, mode, &planes)
			}
		}
		line = end
	}
	for at := 0; ; at += 4 {
		reg, value := big.Uint16(s.list[at:]), big.Uint16(s.list[at+2:])
		switch {
		case reg == 0xFFFF: // the end
			return
		case reg&1 != 0: // wait for a line
			if waited = later + int(reg>>8); reg>>8 == 0xFF {
				later = 0x100
			}
		case reg >= regPlanes && reg < regPlanes+4*maxPlanes:
			p := &planes[(reg-regPlanes)/4]
			if reg&2 == 0 {
				*p = uint32(value)<<16 | *p&0xFFFF
			} else {
				*p = *p&^0xFFFF | uint32(value)
			}
		case reg == regMode: // a picture begins or ends
			until(waited)
			mode = value
		case reg == regBank:
			bank, low = int(value>>13)*bankSize, value&lowBits != 0
		case reg >= regColours && reg < regColours+2*bankSize:
			i := bank + int(reg-regColours)/2
			s.low[i] = value
			if !low {
				s.high[i] = value
			}
		}
	}
}

func (s *screen) colour(i uint8) (c [3]uint8) {
	for j := range c {
		shift := 8 - 4*j
		c[j] = uint8(s.high[i]>>shift&15<<4 | s.low[i]>>shift&15)
	}
	return c
}

// drawLine shows one line of the planes and moves them on.
func (s *screen) drawLine(y int, mode uint16, planes *[maxPlanes]uint32) {
	var (
		dots  [Width]uint8
		out   = s.image.Pix[y*s.image.Stride:][:4*Width]
		width = lowWidth
		count = int(mode>>12&7 | mode>>4&1<<3)
	)
	if mode&highRes != 0 {
		width = Width
	}
	for p := range min(count, maxPlanes) {
		for x, b := range s.video[planes[p]:][:width/8] {
			for i := range 8 {
				dots[8*x+i] |= b >> (7 - i) & 1 << p
			}
		}
		planes[p] += uint32(width / 8)
	}
	now := s.colour(0)
	for x := range width {
		dot := dots[x]
		switch {
		case mode&holds == 0 || dot&3 == 0:
			if mode&holds != 0 {
				dot >>= 2
			}
			now = s.colour(dot)
		default: // change one: blue, red or green
			c := &now[[...]int{1: 2, 2: 0, 3: 1}[dot&3]]
			*c = dot&^3 | *c&3
		}
		for i := x * Width / width; i < (x+1)*Width/width; i++ {
			copy(out[4*i:], []uint8{now[0], now[1], now[2], 0xFF})
		}
	}
}
