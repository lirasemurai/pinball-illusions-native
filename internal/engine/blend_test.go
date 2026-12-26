package engine

import (
	"image"
	"testing"
)

// TestBlend shows pictures of 1/50 s at 60, 75 and 144 Hz: each gets the same
// share of the light, however the clocks stand to each other.
func TestBlend(t *testing.T) {
	const length, pictures = 20e6, 40
	for _, rate := range []float64{60, 75, 144} {
		for _, phase := range []float64{0, 3e6, 11e6, 16e6} {
			b := &blend{}
			p := image.NewRGBA(image.Rect(0, 0, pictures, 1))
			light := make([]float64, pictures) // of each picture, which is a white dot
			next := 0
			for ns := phase; ; ns += 1e9 / rate {
				for ; next < pictures && float64(next)*length <= ns; next++ {
					clear(p.Pix)
					p.Pix[4*next] = 0xFF
					b.change(p, int64(next)*length)
				}
				if ns >= (pictures-1)*length {
					break
				}
				f := b.frame(int64(ns))
				for i := range light {
					light[i] += float64(f.Pix[4*i]) / 0xFF / rate * 1e9
				}
			}
			for i, x := range light[3 : pictures-3] {
				if x < length*0.95 || x > length*1.05 {
					t.Errorf("%v Hz, phase %v: picture %d is seen for %.1f ms", rate, phase/1e6, i+3, x/1e6)
				}
			}
		}
	}
}
