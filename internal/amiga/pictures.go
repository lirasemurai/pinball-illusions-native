package amiga

import (
	"bytes"
	"encoding/binary"
	"errors"
)

var little = binary.LittleEndian

var errPicture = errors.New("a damaged picture")

// The table's picture has eight bit planes, by turns for each row.
const (
	stageRow    = 48 // bytes of a row in a plane
	stageRows   = 600
	stagePlanes = 8
	stageSize   = stageRow * stagePlanes * stageRows
	coloursAt   = 0x3A200 // behind it
	coloursSize = 768
)

// planes joins the planes of n rows of width bytes each: a byte for each pixel.
func planes(d []byte, width, rows int) []byte {
	out := make([]byte, 8*width*rows)
	for y := range rows {
		for p := range stagePlanes {
			for x := range 8 * width {
				out[y*8*width+x] |= d[(y*stagePlanes+p)*width+x/8] << (x & 7) >> 7 << p
			}
		}
	}
	return out
}

// fourPlanes takes a picture apart as VGA does: every fourth pixel, from each
// of the first four.
func fourPlanes(pixels []byte) []byte {
	out := make([]byte, 0, len(pixels))
	for p := range 4 {
		for i := p; i < len(pixels); i += 4 {
			out = append(out, pixels[i])
		}
	}
	return out
}

// list makes a file of several parts: how many, the place of each, the parts.
func list(parts [][]byte) []byte {
	out := little.AppendUint32(nil, uint32(len(parts)))
	at := uint32(4 + 4*len(parts))
	for _, p := range parts {
		out = little.AppendUint32(out, at)
		at += uint32(len(p))
	}
	return append(out, bytes.Join(parts, nil)...)
}

// A lamp has no picture, only a mask for where the colours of the table are
// the bright ones. DOS has a bright and a dark picture instead, and in the
// lamp's record the number of these. dark is the bit of a colour for it.
const dark = 0x80

// lamps makes the lamps' pictures, from the records at the given places and the
// numbers of these in the DOS version, from 1.
func lamps(stage, records, masks []byte, at []uint32, numbers []int) ([]byte, error) {
	const (
		shiftAt, placeAt, maskAt = 0x06, 0x08, 0x0C // in a lamp's record
		maskHeader               = 4                // what the blitter skips, and its size

		width = 8 * stageRow
	)
	var bright, darker [][]byte
	if len(at) != len(numbers) {
		return nil, errOther
	}
	for i, l := range at {
		no := numbers[i] - 1
		if no < 0 {
			continue // it has none
		}
		if no >= mostLamps {
			return nil, errOther
		}
		for len(bright) <= no {
			bright, darker = append(bright, nil), append(darker, nil)
		}
		if bright[no] != nil {
			continue
		}
		place, mask := int(big.Uint32(records[l+placeAt:])), int(big.Uint32(records[l+maskAt:]))
		if mask < 0 || mask+maskHeader > len(masks) {
			return nil, errPicture
		}
		size := int(big.Uint16(masks[mask+2:]))
		mask += maskHeader
		rows, words := size>>6, size&63-1 // the blitter shifts into one more
		x := place%stageRow*8 + int(big.Uint16(records[l+shiftAt:]))>>12
		y := place / (stageRow * stagePlanes)
		left, right := x&^3, (x+16*words+3)&^3
		if words <= 0 || mask+2*words*rows > len(masks) || y+rows > stageRows || right > width {
			return nil, errPicture
		}
		var pictures [2][]byte
		for i, bit := range []byte{0, dark} {
			pixels := make([]byte, 0, (right-left)*rows)
			for row := range rows {
				for column := left; column < right; column++ {
					colour, k := byte(0), column-x
					if k >= 0 && k < 16*words && masks[mask+row*2*words+k/8]<<(k&7)&0x80 != 0 {
						colour = stage[(y+row)*width+column] | bit
					}
					pixels = append(pixels, colour)
				}
			}
			d := make([]byte, 16)
			for k, v := range []int{left / 4, y, (right - left) / 4, rows} {
				little.PutUint32(d[4*k:], uint32(v))
			}
			pictures[i] = append(d, fourPlanes(pixels)...)
		}
		bright[no], darker[no] = pictures[0], pictures[1]
	}
	return list(append(bright, darker...)), nil
}

// targets makes those of targets, which are count pictures from the start of d.
// They come in pairs; DOS has them the other way round, and only draws what
// differs.
func targets(d []byte, count int) ([]byte, error) {
	const (
		header = 6 // the last word is its size
		none   = 0xFF
	)
	type picture struct {
		width, rows  int
		pixels, mask []byte
	}
	var all []picture
	for range count {
		if len(d) < header {
			return nil, errPicture
		}
		rows, size := int(big.Uint16(d[2:]))>>6/stagePlanes, int(big.Uint16(d[4:]))
		if rows == 0 || size%(rows*stagePlanes) != 0 || len(d) < header+2*size {
			return nil, errPicture
		}
		width := size / rows / stagePlanes
		all = append(all, picture{8 * width, rows, planes(d[header:], width, rows), planes(d[header+size:], width, rows)})
		d = d[header+2*size:]
	}
	parts := make([][]byte, count)
	for i, p := range all {
		other := all[i^1]
		if len(other.pixels) != len(p.pixels) {
			return nil, errPicture
		}
		pixels := bytes.Clone(p.pixels)
		for k := range pixels {
			if p.mask[k] == 0 || p.pixels[k] == other.pixels[k] {
				pixels[k] = none
			}
		}
		h := little.AppendUint32(nil, uint32(p.width))
		h = little.AppendUint32(h, uint32(p.rows))
		parts[i^1] = append(h, fourPlanes(pixels)...)
	}
	return list(parts), nil
}

// The display's dots have two bits, of which the first is the dot's in each
// plane. dots gives count of them, with DOS's numbers for the colours.
func dots(d []byte, count, plane int) []byte {
	out := make([]byte, count)
	for i := range out {
		shift := i & 3 * 2
		out[i] = [4]byte{0, 3, 1, 2}[d[i/4]<<shift>>7|d[plane+i/4]<<shift>>7<<1]
	}
	return out
}

// animations makes the display's, whose places in d are given by number.
func animations(d []byte, at map[uint32]uint32) ([]byte, error) {
	const (
		widthAt, heightAt, countAt, dataAt = 0x16, 0x18, 0x1A, 0x1C

		mostPlane = 160 / 4 * 16
		mostSkip  = 0xFF - 4
	)
	last := uint32(0)
	for n := range at {
		last = max(last, n)
	}
	if last == 0 || last > 1000 {
		return nil, errOther
	}
	parts := make([][]byte, last+1) // DOS never shows the last one
	for n, from := range at {
		if n == 0 || int(from)+dataAt > len(d) {

			return nil, errPicture
		}
		width, height := int(big.Uint16(d[from+widthAt:])), int(big.Uint16(d[from+heightAt:]))
		count := int(big.Uint16(d[from+countAt:]))
		row := width / 4
		if width%4 != 0 || height == 0 || row*height > mostPlane || row == 0 {
			return nil, errPicture
		}
		out := little.AppendUint16(nil, uint16(width))
		out = little.AppendUint16(out, uint16(height))
		out = little.AppendUint16(out, uint16(count))
		var (
			now     = make([]byte, 2*row*height) // both planes
			before  []byte
			changed = make([]bool, 2*row*height)
			in      = append(bytes.Clone(d[from+dataAt:]), 0, 0, 0) // so that the end is noticed
		)
		for i := range count {
			if i == 0 {
				if len(in) < len(now) {
					return nil, errPicture
				}
				in = in[copy(now, in):]
			} else {
				clear(changed)
				for r := range 2 * height {
					line, marks := now[r*row:][:row], changed[r*row:][:row]
					for x := 0; x < row; {
						if len(in) < 3 {
							return nil, errPicture
						}
						n := int(in[0])
						in = in[1:]
						switch {
						case n == 0: // the same byte several times
							n = int(in[0])
							if n == 0 || x+n > row {
								return nil, errPicture
							}
							for k := range n {
								line[x+k], marks[x+k] = in[1], true
							}
							in = in[2:]
						case x+n > row && n < 0x80:
							return nil, errPicture
						case n < 0x80:
						default:
							n &= 0x7F
							if n == 0 || x+n > row || n > len(in) {
								return nil, errPicture
							}
							for k := range n {
								line[x+k], marks[x+k] = in[k], true
							}
							in = in[n:]
						}
						x += n
					}
				}
			}
			picture := dots(now, width*height, row*height)
			for y := range height {
				same := 0
				flush := func() {
					for same > 0 {
						n := min(same, mostSkip)
						out = append(out, byte(n+4))
						same -= n
					}
				}
				for x := range width {
					k := y*width + x
					if before != nil && before[k] == picture[k] {
						same++
						continue
					}
					flush()
					out = append(out, picture[k])
				}
				flush()
			}
			before = picture
		}
		parts[n-1] = out
	}
	for i, p := range parts {
		if p == nil {
			parts[i] = make([]byte, 6)
		}
	}
	return list(parts), nil
}
