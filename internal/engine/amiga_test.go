package engine

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/internal/amiga"
	"pinballillusions/internal/dos"
)

// amigaGame converts the files of PI_CD32_DIR.
func amigaGame(t *testing.T) (dir string) {
	from := os.Getenv("PI_CD32_DIR")
	if from == "" {
		t.Skip("PI_CD32_DIR is not set")
	}
	files, err := amiga.Convert(func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(from, name)) })
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	for name, b := range files {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestAmigaIntro sees and hears the intro of the CD32 version to its end, and
// skips it in another run. PI_SHOTS is a folder for some of its pictures.
func TestAmigaIntro(t *testing.T) {
	dir := amigaGame(t)
	for _, skip := range []bool{false, true} {
		e, err := Load(dos.Program{}, dir, Start{}, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		var ns int64
		loud, seen, frames := 0, 0, 0
		for ; e.m.Screen() == dos.Intro && frames < 6000; frames++ {
			if skip && frames == 1000 {
				e.Key(keySpace)
			}
			ns = e.Next()
			peak := 0
			if err := e.Advance(ns, func(pcm []byte) error {
				for i := 1; i < len(pcm); i += 2 {
					peak = max(peak, int(int8(pcm[i])))
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if peak > 4 {
				loud++
			}
			f := e.Frame()
			if f.Rect.Size() != image.Pt(640, 240) {
				continue
			}
			for i := 0; i < len(f.Pix); i += 4 * 97 {
				if f.Pix[i] > 8 || f.Pix[i+2] > 8 {
					seen++
					break
				}
			}
			if d := os.Getenv("PI_SHOTS"); d != "" && !skip && frames%100 == 0 {
				w, err := os.Create(filepath.Join(d, fmt.Sprintf("intro-%04d.png", frames)))
				if err != nil {
					t.Fatal(err)
				}
				png.Encode(w, f)
				w.Close()
			}
		}
		t.Log(frames, "frames,", loud, "loud,", seen, "seen, of", ns/1e9, "seconds")
		if e.Err() != nil || e.m.Screen() != dos.Menu {
			t.Errorf("no menu after the intro: %v", e.Err())
		}
		if skip != (frames < 1100) || !skip && (seen < 3500 || loud < 3500) {
			t.Errorf("%d frames, %d of them seen and %d heard", frames, seen, loud)
		}
		loud = 0
		for range 300 {
			ns = e.Next()
			e.Advance(ns, func(pcm []byte) error {
				for i := 1; i < len(pcm); i += 2 {
					if int8(pcm[i]) > 4 {
						loud++
					}
				}
				return nil
			})
		}
		if loud == 0 {
			t.Error("the menu is silent")
		}
		e.Close()
	}
}

// TestAmigaCD plays made tracks like those of the CD32 disc, in the menu and on
// the tables, and changes to the modules and back.
func TestAmigaCD(t *testing.T) {
	const first, last, seconds = 2, 39, 12
	dir := amigaGame(t)
	if err := os.Mkdir(filepath.Join(dir, "MUSIC"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n := first; n <= last; n++ {
		b := bytes.Repeat([]byte{0, byte(n)}, seconds*2*44100)
		if err := os.WriteFile(filepath.Join(dir, "MUSIC", fmt.Sprintf("Track%02d.bin", n)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for table := range amiga.Tables + 1 {
		e, err := Load(dos.Program{}, dir, Start{Table: table, NoIntro: true}, true, 0)
		if err != nil {
			t.Fatal(err)
		}
		var ns int64
		run := func(seconds int) {
			t.Helper()
			for range seconds * 70 {
				ns = e.Next()
				if err := e.Advance(ns, nil); err != nil {
					t.Fatal(err)
				}
			}
			if e.Err() != nil {
				t.Fatal(e.Err())
			}
		}
		check := func(when string, cd bool) {
			t.Helper()
			if (e.audio.Track() > 1) != cd || (e.audio.Driver.Volume() == 0) != cd {
				t.Errorf("table %d, %s: %v", table, when, e.audio)
			}
			if table == 0 && cd && e.audio.Track() != last {
				t.Errorf("track %d in the menu", e.audio.Track())
			}
		}
		run(3)
		t.Log(table, e.audio)
		check("at the start", true)
		e.Key(keyF9)
		run(1)
		check("without the CD", false)
		e.Key(keyF9)
		run(1)
		check("with the CD again", true)
		if table > 0 {
			run(seconds + 1)
			check("when the track has ended", true)
		}
		e.Close()
	}
}
