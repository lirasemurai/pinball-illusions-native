package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/internal/amiga"
	"pinballillusions/internal/dos"
)

// TestDOSFloppyMenu takes the program of the DOS floppy version, the file
// PI_DOS_FLOPPY_386, with the other files of PI_GAME_DIR. The menu after the
// intro has to sound as the CD version's, and the app is told of three tables.
func TestDOSFloppyMenu(t *testing.T) {
	program, game := os.Getenv("PI_DOS_FLOPPY_386"), os.Getenv("PI_GAME_DIR")
	if program == "" || game == "" {
		t.Skip("PI_DOS_FLOPPY_386 or PI_GAME_DIR is not set")
	}
	b, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	if b, err = amiga.FromDOSFloppy(b); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(game)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ILLUSION.386"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	var heard [2][]byte
	for i, dir := range []string{game, dir} {
		e, err := Load(dos.Program{}, dir, Start{}, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		for frame := range 1500 {
			switch frame {
			case 100: // the intro
				e.Key(keySpace)
			case 700: // the credits
				e.Key(keySpace)
			}
			if err := e.Advance(e.Next(), func(pcm []byte) error {
				heard[i] = append(heard[i], pcm...)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		if got, want := e.State(), uint32(TableCount-i); got.Mode != modeSelector || got.Table != want {
			t.Errorf("mode %d with %d tables, not the menu with %d", got.Mode, got.Table, want)
		}
	}
	end := heard[0][len(heard[0])/2:]
	if bytes.Count(end, end[:1]) == len(end) || !bytes.Equal(heard[0], heard[1]) {
		t.Error("the menu does not sound as in the CD version")
	}
}
