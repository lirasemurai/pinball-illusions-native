package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

// steps gives the largest step between two frames of each channel, and the
// largest value.
func steps(pcm []byte) (step, peak int) {
	var last [2]int
	for i := 0; i < len(pcm); i += 2 {
		s := int(int16(binary.LittleEndian.Uint16(pcm[i:])))
		if i >= 4 {
			step = max(step, s-last[i/2&1], last[i/2&1]-s)
		}
		peak = max(peak, s, -s)
		last[i/2&1] = s
	}
	return step, peak
}

// TestNoClicks cuts a loud low wave in every way that the player and the game
// have. The wave alone moves by less than 200 from frame to frame.
func TestNoClicks(t *testing.T) {
	const most = 300
	wave := make([]int8, 6400)
	for i := range wave {
		wave[i] = int8(math.Round(127 * math.Cos(2*math.Pi*float64(i)/200)))
	}
	raw := make([]byte, 2050) // ends in the middle of a wave
	for i := range raw {
		raw[i] = byte(wave[i])
	}
	m := &module{length: 1, cells: make([]cell, 64*4)}
	m.samples[0] = sample{pcm: wave, volume: 64, end: len(wave)}
	m.samples[1] = sample{pcm: wave[:2050], volume: 64}
	row := func(n int, c cell) { m.cells[4*n+1] = c }
	row(0, cell{note: 13, sample: 1})
	row(2, cell{note: 13, sample: 1})                            // again
	row(4, cell{note: 20, sample: 2})                            // another, which ends
	row(8, cell{note: 13, sample: 1})                            //
	row(10, cell{effect: 0xC})                                   // off
	row(12, cell{effect: 0xC, param: 64})                        // on
	row(14, cell{effect: 0xE, param: 0x93})                      // retrigger
	row(16, cell{note: 13, sample: 1, effect: 0xE, param: 0xD3}) // delay
	row(18, cell{note: 13, sample: 1, effect: 0x9, param: 1})    // from the middle

	for _, c := range []struct {
		name string
		do   func(d *Driver, silent *bool)
	}{
		{"notes", func(*Driver, *bool) {}},
		{"effect", func(d *Driver, _ *bool) { d.Raw(2, raw, 13, 64) }},
		{"volume", func(d *Driver, _ *bool) { d.SetVolume(256 - d.Volume()) }},
		{"mute", func(_ *Driver, silent *bool) { *silent = !*silent }},
		{"pause", func(d *Driver, _ *bool) { d.Pause() }},
		{"stop", func(d *Driver, _ *bool) { d.Stop() }},
		{"other position", func(d *Driver, _ *bool) { d.Play(0, 0) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, silent := New(), false
			d.modules[0] = m
			d.Silent = func(bool) bool { return silent }
			d.Start()
			var pcm []byte
			for i := range 200 {
				if i%23 == 22 {
					c.do(d, &silent)
				}
				pcm = append(pcm, d.Render(701)...)
			}
			step, peak := steps(pcm)
			if step > most || peak < 7000 {
				t.Errorf("a step of %d, the loudest value is %d", step, peak)
			}
		})
	}
}

// TestSmoothAttack wants a note after silence to be as it is in the module.
func TestSmoothAttack(t *testing.T) {
	var s Smooth
	for i, v := range []int{0, 5000, -5000, 3000} {
		if got := s.Next(v, i == 0); got != v {
			t.Fatalf("value %d is %d, not %d", i, got, v)
		}
	}
}
