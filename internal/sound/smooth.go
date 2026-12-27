package sound

// heard is what a voice played last. The voice jumps where it does not go on
// from there.
type heard struct {
	pcm            *int8
	pos            uint64
	volume         int // of the voice and the music
	effect, sounds bool
}

// tone is a voice's next frame, left and right.
func (d *Driver) tone(k, volume int, on bool) (left, right int) {
	v := &d.voices[k]
	was := d.heard[k]
	now := heard{pos: v.pos, volume: v.volume >> 8 * volume, effect: v.effect}
	if v.effect {
		now.volume = v.volume >> 8 << 8
	}
	if len(v.pcm) > 0 {
		now.pcm = &v.pcm[0]
	}
	s := 0
	if on {
		s, now.sounds = d.next(v)
	}
	jump := now != was
	now.pos = v.pos
	d.heard[k] = now
	switch {
	case now.effect:
		left, right = s, s
	case k == 0 || k == 3:
		left = s * volume >> 8
	default:
		right = s * volume >> 8
	}
	return d.smooth[k][0].Next(left, jump), d.smooth[k][1].Next(right, jump)
}

// quiet tells whether the voices have faded out.
func (d *Driver) quiet() bool {
	for k := range d.smooth {
		if !d.smooth[k][0].Quiet() || !d.smooth[k][1].Quiet() {
			return false
		}
	}
	return true
}
