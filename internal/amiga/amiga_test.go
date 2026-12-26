package amiga

import (
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
	"image"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pinballillusions/internal/dos"
)

// source gives the files of the CD32 version, in PI_CD32_DIR. Those of the floppy
// version do too.
func source(t *testing.T) func(string) ([]byte, error) {
	dir := os.Getenv("PI_CD32_DIR")
	if dir == "" {
		t.Skip("PI_CD32_DIR is not set")
	}
	return func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) }
}

func converted(t *testing.T) map[string][]byte {
	files, err := Convert(source(t))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// different are the files that are not the same as in the DOS version, apart
// from what lies on both sides of the pictures: the Amiga's have other
// collision maps, and what nobody sees differs.
var different = []string{"CHOOSER/", "FLIPDAT1.M", "ALLANIMS.MGL", "MASK1", "MUSIC", "MOD.INT", "S001/MASKS/MASKS.MGL",
	"S001/PIXELS2", "S003/LINK2", "S003/MASK2", "S003/PIXELS2", "S003/SPECIAL/", "ILLUSION.386", "SDR", "SETSOUND", "SOURCE/"}

// TestConvert compares the files with those of the DOS version in PI_GAME_DIR.
func TestConvert(t *testing.T) {
	files := converted(t)
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	same := 0
	delete(files, "INTRO/CD32.INT") // only the Amiga has it
	for _, name := range slices.Sorted(maps.Keys(files)) {
		want, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
			continue
		}
		equal := bytes.Equal(files[name], want)
		if equal {
			same++
		}
		if other := slices.ContainsFunc(different, func(s string) bool { return strings.Contains(name, s) }); !equal && !other {
			t.Errorf("%s differs: %d bytes, not %d", name, len(files[name]), len(want))
		}
	}
	t.Log(same, "of", len(files), "files are the same")
}

var seed = maphash.MakeSeed()

// play runs a table with random keys, and gives a sum of each frame.
func play(t *testing.T, dir string, table, frames int) (sums []uint64) {
	m, err := dos.Load(dir, dos.Program{}, table)
	if err != nil {
		t.Fatal(err)
	}
	const (
		start, launch = 0x3B, 0x1C
		plays         = 1 // no longer the attract mode
	)
	r := rand.New(rand.NewPCG(1, uint64(table)))
	states := map[uint16]int{}
	var img *image.Paletted
	m.OnFrame = func(m *dos.Machine) bool {
		switch f := m.Frame; {
		case f == 100 || f == 104:
			m.Key(start, f == 100)
		case f > 300 && f%240 == 0:
			m.Key(launch, true)
		case f > 300 && f%240 == 30:
			m.Key(launch, false)
		case f > 300 && f%5 == 0:
			keys := []uint8{0x2A, 0x36, 0x2A, 0x36, 0x2A, 0x36, 0x1D, 0x9D, 0x39}
			m.Key(keys[r.IntN(len(keys))], r.IntN(2) == 0)
		}
		states[m.State()]++
		img = m.VGA.Picture(img)
		sums = append(sums, maphash.Bytes(seed, img.Pix))
		return m.Frame < frames
	}
	if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
		t.Error(err)
	}
	if states[plays] == 0 || len(states) < 3 {
		t.Errorf("no game was played: %v", states)
	}
	return sums
}

// TestFloppy converts the files of the floppy version, in PI_FLOPPY_DIR. They
// have to give the same as the CD32's, but for texts that are not the same or
// that the port does not show.
func TestFloppy(t *testing.T) {
	dir := os.Getenv("PI_FLOPPY_DIR")
	if dir == "" {
		t.Skip("PI_FLOPPY_DIR is not set")
	}
	got, err := Convert(func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) })
	if err != nil {
		t.Fatal(err)
	}
	want := converted(t)
	if len(got) != len(want) {
		t.Errorf("%d files, not %d", len(got), len(want))
	}
	for name, b := range want {
		differ := 0
		for i := range min(len(b), len(got[name])) {
			if b[i] != got[name][i] {
				differ++
			}
		}
		texts := 0 // bytes
		switch {
		case name == "ILLUSION.386":
			texts = 240
		case strings.HasSuffix(name, ".BPC"):
			texts = 13
		}
		if len(b) != len(got[name]) || differ > texts {
			t.Errorf("%s: %d bytes, not %d, and %d differ", name, len(got[name]), len(b), differ)
		}
	}
}

func save(t *testing.T, files map[string][]byte) (dir string) {
	dir = t.TempDir()
	for name, b := range files {
		to := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestPlay plays the tables. With the maps and the one text of the DOS version
// in PI_GAME_DIR each frame has to be as there.
func TestPlay(t *testing.T) {
	const frames = 8000
	files := converted(t)
	dir := save(t, files)
	game := os.Getenv("PI_GAME_DIR")
	mixed := ""
	if game != "" {
		f := maps.Clone(files)
		for no := range Tables {
			for _, name := range []string{"MASK1", "MASK2", "LINK2", "PIXELS2"} {
				name = fmt.Sprintf("DATA/S%03d/%s", no+1, name)
				b, err := os.ReadFile(filepath.Join(game, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				f[name] = b
			}
			name := fmt.Sprintf("SOURCE/T%03d.BPC", no+1)
			f[name] = bytes.Replace(f[name], []byte(" AMIGA CD32  "), []byte("PC VERSION BY"), 1)
			f[name] = bytes.Replace(f[name], []byte("    AMIGA    "), []byte("PC VERSION BY"), 1)
			f[name] = bytes.Replace(f[name], []byte("    VERSION     "), []byte("FRONTLINE DESIGN"), 1)
		}
		mixed = save(t, f)
	}
	for table := 1; table <= Tables; table++ {
		t.Run(fmt.Sprint(table), func(t *testing.T) {
			t.Parallel()
			play(t, dir, table, frames)
			if game == "" {
				return
			}
			want, got := play(t, game, table, frames), play(t, mixed, table, frames)
			if len(want) != len(got) {
				t.Fatalf("%d frames, not %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("frame %d differs", i)
				}
			}
		})
	}
}

// TestDOSFloppy plays the tables with the program of the DOS floppy version,
// which is the file PI_DOS_FLOPPY_386 (from tools/pmax.py), and the other files
// of PI_GAME_DIR, and watches the intro. Each frame has to be as with the CD's.
func TestDOSFloppy(t *testing.T) {
	const intro = 0
	program, game := os.Getenv("PI_DOS_FLOPPY_386"), os.Getenv("PI_GAME_DIR")
	if program == "" || game == "" {
		t.Skip("PI_DOS_FLOPPY_386 or PI_GAME_DIR is not set")
	}
	b, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	made, err := FromDOSFloppy(b)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(game)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ILLUSION.386"), made, 0o644); err != nil {
		t.Fatal(err)
	}
	watch := func(t *testing.T, dir string, _, frames int) (sums []uint64) {
		m, err := dos.Load(dir, dos.Program{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		var img *image.Paletted
		m.OnFrame = func(m *dos.Machine) bool {
			if m.Screen() != dos.Intro {
				return false
			}
			img = m.VGA.Picture(img)
			sums = append(sums, maphash.Bytes(seed, img.Pix))
			return m.Frame < frames
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Error(err)
		}
		return sums
	}
	for _, table := range []int{intro, 1, 2, 3} {
		t.Run(fmt.Sprint(table), func(t *testing.T) {
			t.Parallel()
			run := play
			if table == intro {
				run = watch
			}
			want, got := run(t, game, table, 8000), run(t, dir, table, 8000)
			if !slices.Equal(got, want) || len(got) < 1000 {
				t.Fatalf("%d frames are not the same as %d", len(got), len(want))
			}
			t.Log(len(got), "frames")
		})
	}
}

// TestDamaged changes the files: this may give an error, but no panic.
func TestDamaged(t *testing.T) {
	read := source(t)
	names := []string{"Table001.bin", "Table002.bin", "Table003.bin", "main.bin", "menudata.bin",
		"flipdat1.bin", "tables.bin", "table001.mnu", "table002.mnu", "table003.mnu", "music001.bin"}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(2, uint64(i)))
			for n := range 12 {
				Convert(func(asked string) ([]byte, error) {
					b, err := read(asked)
					if err != nil || asked != name {
						return b, err
					}
					switch n % 3 {
					case 0: // ends early
						return b[:r.IntN(len(b))], nil
					case 1: // begins wrong
						for range 4 {
							b[r.IntN(min(len(b), 400))] = byte(r.Uint32())
						}
					default:
						for range 1 + len(b)/300 {
							b[r.IntN(len(b))] = byte(r.Uint32())
						}
					}
					return b, nil
				})
			}
		})
	}
	if _, err := Convert(func(string) ([]byte, error) { return nil, nil }); err == nil {
		t.Error("empty files are converted")
	}
}
