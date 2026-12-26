package dos

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/internal/sound"
)

// TestRawTracks plays a made tone in pieces and compares it with the same tone
// at the other rate.
func TestRawTracks(t *testing.T) {
	const sectors = 30
	dir := t.TempDir()
	tone := func(i, rate int) int16 { return int16(10000 * math.Sin(2*math.Pi*441*float64(i)/float64(rate))) }
	var b []byte
	for i := range sectors * rawSector / rawFrame {
		v := uint16(tone(i, rawRate))
		b = binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(b, v), -v)
	}
	for _, n := range []int{2, 5} {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf(rawName, n)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := openDisc(dir)
	if err != nil || len(p.Disc().Tracks) != 2 {
		t.Fatal(p, err)
	}
	const skip = 4
	start, ok := p.Disc().Start(5)
	if !ok {
		t.Fatal("no track 5")
	}
	if err := p.Play(start+skip, sectors); err != nil {
		t.Fatal(err)
	}
	total := (sectors - skip) * sectorFrames
	var out []byte
	for i := 0; p.Playing(); i++ {
		out = append(out, p.Render(685+i%3)...)
	}
	if len(out) < total*rawFrame || len(out) > (total+700)*rawFrame {
		t.Fatalf("%d frames, not %d", len(out)/rawFrame, total)
	}
	for i := range total - 2 {
		want := int(tone(i+skip*sectorFrames, sound.Rate))
		l, r := int(int16(binary.LittleEndian.Uint16(out[4*i:]))), int(int16(binary.LittleEndian.Uint16(out[4*i+2:])))
		if d := l - want; d < -40 || d > 40 || l+r < -2 || l+r > 2 {
			t.Fatalf("frame %d: %d and %d, not %d", i, l, r, want)
		}
	}
	if s := p.Render(3); len(s) != 12 || s[0] != 0 {
		t.Error("not silent at the end")
	}
}
