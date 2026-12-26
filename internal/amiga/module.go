package amiga

import "errors"

// The CD32 version keeps its music packed as ProRunner 2 does. songHeader is
// from the start, and the patterns follow it.
const (
	songSamples  = 0x04 // where the samples are
	songHeads    = 0x08 // 31 of 8 bytes, as in a module
	songLength   = 0x100
	songOrder    = 0x102
	songPatterns = 0x302

	songHeadSize = 8
	songVoices   = 4
	songRows     = 64
	mostOrders   = 128
	instruments  = 31
)

// periods are those of a module's three octaves.
var periods = [36]uint16{
	856, 808, 762, 720, 678, 640, 604, 570, 538, 508, 480, 453,
	428, 404, 381, 360, 339, 320, 302, 285, 269, 254, 240, 226,
	214, 202, 190, 180, 170, 160, 151, 143, 135, 127, 120, 113}

// unpackSong makes a module of the song at the start of d.
func unpackSong(d []byte, name string) ([]byte, error) {
	const (
		empty, again = 0x80, 0xC0 // instead of a note

		titleSize, nameSize = 20, 22
		jump, setSpeed      = 0x0B, 0x0F
	)
	bad := errors.New("the music is damaged")
	if len(d) < songPatterns || string(d[:4]) != "SNT!" {
		return nil, bad
	}
	length := int(d[songLength])
	if length == 0 || length > mostOrders {
		return nil, bad
	}
	out := make([]byte, titleSize)
	copy(out, name)
	samples := 0
	for i := range instruments {
		head := d[songHeads+i*songHeadSize:][:songHeadSize]
		out = append(append(out, make([]byte, nameSize)...), head...)
		samples += 2 * int(big.Uint16(head))
	}
	out = append(out, d[songLength:songOrder+mostOrders]...)
	out = append(out, "M.K."...)

	patterns := 0
	for _, p := range d[songOrder:][:length] {
		patterns = max(patterns, int(p)+1)
	}
	var last [songVoices][4]byte
	at := songPatterns
	for i := range patterns * songRows * songVoices {
		if at+3 > len(d) {
			return nil, bad
		}
		var c [4]byte
		switch d[at] {
		case empty:
			at++
		case again:
			c = last[i%songVoices]
			at++
		default:
			note, effect, param := int(d[at]>>1), d[at+1]&15, d[at+2]
			instrument := d[at+1]>>4<<1 | d[at]&1
			at += 3
			if note > len(periods) {
				return nil, bad
			}
			if effect == jump && int(param) >= length {
				effect, param = setSpeed, 0 // the end
			}
			if note > 0 {
				big.PutUint16(c[:], periods[note-1])
			}
			c[0] |= instrument & 0x10
			c[2], c[3] = instrument<<4|effect, param
			last[i%songVoices] = c
		}
		out = append(out, c[:]...)
	}
	from := int(big.Uint32(d[songSamples:]))
	if from > len(d) || samples > len(d)-from {
		return nil, bad
	}
	return append(out, d[from:from+samples]...), nil
}
