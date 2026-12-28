package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/vga"
)

// TestShake: a nudge moves the whole table on the screen as it moves the part
// that the original shows, in every resolution, and leaves the display alone.
func TestShake(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state := t.TempDir()
	for resolution := range byte(4) {
		record := make([]byte, dos.RecordSize)
		if e, err := LoadCore(dos.Program{}, dir, state, Start{Options: true}, 0); err != nil {
			t.Fatal(err)
		} else {
			copy(record, e.record)
			e.Close()
		}
		record[5] = resolution
		if err := os.WriteFile(filepath.Join(state, recordFile), record, 0o644); err != nil {
			t.Fatal(err)
		}
		e, err := LoadCore(dos.Program{}, dir, state, Start{Table: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		run := func(frames int) {
			for range frames {
				if err := e.Advance(e.Next(), nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		run(150)
		e.Key(keyF1)
		run(250)
		// views draws the same moment in both ways.
		views := func() (part, whole []byte, width, lines int) {
			p := e.m.VGA.Picture(nil)
			e.fullTable = true
			e.render()
			return p.Pix, bytes.Clone(e.picture.Pix), p.Rect.Dx(), p.Rect.Dy() - 2*vga.DisplayLines - 8
		}
		// at is the line of the whole picture that the part begins with.
		at := func(part, whole []byte, width, lines int) int {
			const margin = (vga.TableWidth - 320) / 2
			for top := range vga.TableLines {
				for left := range margin + 1 {
					same := true
					for y := 0; y < lines && same; y++ {
						from := (vga.DisplayLines+top+y)*vga.TableWidth + left
						// what a nudge brings in at the sides is not drawn
						same = from+width <= len(whole) && bytes.Equal(part[y*width+4:][:width-8], whole[from+4:][:width-8])
					}
					if same {
						return top*1000 + left
					}
				}
			}
			return -1
		}
		part, whole, width, lines := views()
		rest := at(part, whole, width, lines)
		if rest < 0 {
			t.Fatalf("resolution %d: the part is not in the whole table", resolution)
		}
		// Space, and the original's keys for a push from the sides.
		const pushRight, pushLeft = 0x38, 0xB8
		pushed := map[[2]int]bool{}
		for n := range 90 {
			key := []uint8{keySpace, pushRight, pushLeft}[n/30]
			if n%30 == 0 {
				e.m.Key(key, true)
			} else if n%30 == 6 {
				e.m.Key(key, false)
			}
			run(1)
			x, y := e.m.Shake()
			pushed[[2]int{x, y}] = true
			part, whole, width, lines := views()
			if now := at(part, whole, width, lines); now != rest {
				t.Fatalf("resolution %d, frame %d, pushed by %d, %d: the part is at %d in the whole table, not %d", resolution, n, x, y, now, rest)
			}
		}
		up, right, left := pushed[[2]int{0, 2}], pushed[[2]int{1, 0}], pushed[[2]int{-1, 0}]
		if resolution != 3 { // a push from a side moves a line up there
			right, left = pushed[[2]int{0, 1}], true
		}
		if !up || !right || !left {
			t.Errorf("resolution %d: the table does not shake: %v", resolution, pushed)
		}
		if x, y := e.m.Shake(); x != 0 || y != 0 {
			t.Errorf("resolution %d: the table stays pushed by %d, %d", resolution, x, y)
		}
		e.Close()
	}
}
