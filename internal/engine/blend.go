package engine

import (
	"image"
	"slices"
)

// blend makes the pictures of the Amiga's intro last equally long. There are
// 50 in a second, and most screens show 60: some pictures would be seen twice
// as long as others, and those that flit by would be other ones each time. So
// what is shown at a refresh is the mean of the pictures since the last one.
type blend struct {
	last, now *image.RGBA // the pictures before and after the last change,
	since     int64       // which was then, on the host's clock
	shown     int64       // when the host took a frame
	mixed     *image.RGBA
}

const longestRefresh = 40e6 // ns; after more, the host has skipped some

// change notes that the picture is p from ns on.
func (b *blend) change(p *image.RGBA, ns int64) {
	b.last, b.now = b.now, b.last
	if b.now == nil || b.now.Rect != p.Rect {
		b.now = image.NewRGBA(p.Rect)
	}
	copy(b.now.Pix, p.Pix)
	b.since = ns
}

// frame is what to show at ns.
func (b *blend) frame(ns int64) *image.RGBA {
	from := b.shown
	if ns > from {
		b.shown = ns
	} else if b.mixed != nil { // asked again
		return b.mixed
	}
	b.mixed = b.now
	if b.last == nil || ns-from > longestRefresh || b.since <= from {
		return b.now
	}
	const whole = 256
	part := int(max(ns-b.since, 0) * whole / (ns - from))
	if slices.Equal(b.last.Pix, b.now.Pix) {
		return b.now
	}
	out := image.NewRGBA(b.now.Rect)
	for i, x := range b.now.Pix {
		y := int(b.last.Pix[i])
		out.Pix[i] = uint8(y + (int(x)-y)*part/whole)
	}
	b.mixed = out
	return out
}
