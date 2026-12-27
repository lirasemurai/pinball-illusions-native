package sound

// fade is how many frames a jump of the sound is spread over, 5 ms.
const fade = Rate / 200

// fading goes from 1<<16 to 0, flat at both ends.
var fading = func() (f [fade]int) {
	for i := range f {
		x := float64(fade-i) / fade
		f[i] = int(x * x * (3 - 2*x) * (1 << 16))
	}
	return f
}()

// Smooth takes the clicks out of a sound that is cut off, starts in the middle
// of a wave or changes its volume at once: it goes on from the last value and
// fades the difference out. The new sound itself starts without a delay.
type Smooth struct {
	last, rest int
	at         int // in fading, plus 1; 0 when there is nothing to fade
}

// Next is the sound's next value; jump tells that v does not follow the last.
func (s *Smooth) Next(v int, jump bool) int {
	if jump {
		s.rest, s.at = s.last-v, 1
	}
	if s.at > 0 {
		v += s.rest * fading[s.at-1] >> 16
		if s.at++; s.at > fade {
			s.at = 0
		}
	}
	s.last = v
	return v
}

// Quiet tells whether silence can go on without Next.
func (s *Smooth) Quiet() bool { return s.last == 0 && s.at == 0 }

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
