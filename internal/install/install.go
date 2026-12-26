// Package install imports the player's own game: ILLUSION.EXE, whose archive
// holds all of its files, and the CD's music as GOG ships it, or the files of
// an Amiga version, on the CD32 disc or floppy disks, which are converted. The files are unpacked into the
// app's storage; the source is never changed.
package install

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/original"

	"pinballillusions/internal/amiga"
)

const (
	program = "ILLUSION.EXE"
	image   = "ILLUSION.386" // the game's program, in the archive
	music   = "MUSIC"        // the folder of the CD's tracks
)

// needed are files without which the game does not start, tableNeeded those of
// each table.
var (
	needed      = []string{"NOSOUND.SDR", "SETSOUND/SETSOUND.DAT", "CHOOSER/MOD.MUS", "DATA/MISC/FONT3.M"}
	tableNeeded = []string{"SOURCE/T%03d.BPC", "DATA/S%03d/MUSIC.MOD"}
)

const (
	intro     = "INTRO/MOD.INT"
	dosTables = 4
)

// find is the path of name in dir, compared without case, or "".
func find(dir, name string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// Check accepts an unpacked game, as Copy makes it.
func Check(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, image))
	if err != nil {
		return fmt.Errorf("%s is missing", image)
	}
	tables, err := checkImage(b)
	if err != nil {
		return err
	}
	names := slices.Clone(needed)
	if tables == dosTables {
		names = append(names, intro)
	}
	for i := range tables {
		for _, name := range tableNeeded {
			names = append(names, fmt.Sprintf(name, i+1))
		}
	}
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil || info.Size() == 0 {
			return fmt.Errorf("%s is missing", name)
		}
	}
	return nil
}

// Complete tells whether dir holds an unpacked game.
func Complete(dir string) bool { return Check(dir) == nil }

// program reads ILLUSION.386. That of the version on floppy disks is made into
// one like the CD's.
func (a archived) program(f io.ReaderAt) ([]byte, error) {
	b, err := a.read(f)
	if err == nil && amiga.IsDOSFloppy(b) {
		return amiga.FromDOSFloppy(b)
	}
	return b, err
}

// checkImage looks for a few texts where the port expects them. It works on
// the variables and data of the program, so they must lie where they do in the
// CD version. It gives the number of tables, which is less in what
// internal/amiga makes.
func checkImage(b []byte) (tables int, err error) {
	const header, size, tableCount = 0x24, 0x46480, 0x18F8
	if len(b) >= header+size && binary.LittleEndian.Uint32(b[4:]) == size {
		b = b[header:]
		if bytes.HasPrefix(b[0x7B4:], []byte("Thank you for playing")) && bytes.HasPrefix(b[0x2A934:], []byte("GAME OVER\x00")) {
			if n := int(b[tableCount]); n == amiga.Tables || n == dosTables {
				return n, nil
			}
		}
	}
	return 0, errors.New("this version of Pinball Illusions is not supported: the port needs the files of a DOS version or of an Amiga one")
}

// Source finds the game in what the player chooses. The CD's program and its
// tracks lie in two places of a GOG installation, so that it notes the tracks
// that it passes on the way to the program.
type Source struct {
	tracks string
	amiga  []audioTrack // of the CD32 disc's image
}

// Has tells whether dir has the game, packed or not.
func (s *Source) Has(dir string) bool {
	for _, at := range []string{dir, find(dir, music)} {
		if at != "" && len(tracks(at)) > 0 {
			s.tracks = at
		}
	}
	if list := amigaDisc(dir); list != nil {
		s.amiga = list
	}
	return s.Check(dir) == nil
}

// Check is Has, and says what is wrong.
func (s *Source) Check(dir string) error {
	if Complete(dir) {
		return nil
	}
	if find(dir, program) == "" {
		if read := amigaFiles(dir); read != nil {
			_, err := amiga.Convert(read)
			return err
		}
	}
	f, files, err := openProgram(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, a := range files {
		if a.name == image {
			b, err := a.program(f)
			if err != nil {
				return err
			}
			_, err = checkImage(b)
			return err
		}
	}
	return errArchive
}

// Copy unpacks the game in dir into the empty folder stage, with the tracks.
func (s *Source) Copy(dir, stage string) error {
	if Complete(dir) {
		return os.CopyFS(stage, os.DirFS(dir))
	}
	if find(dir, program) == "" {
		if read := amigaFiles(dir); read != nil {
			return s.copyAmiga(read, stage)
		}
	}
	f, files, err := openProgram(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, a := range files {
		if a.filler() {
			continue
		}
		name := strings.ReplaceAll(a.name, `\`, "/")
		if !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, ":") {
			return errArchive
		}
		read := a.read
		if a.name == image {
			read = a.program
		}
		b, err := read(f)
		if err != nil {
			return err
		}
		if err := write(stage, name, b); err != nil {
			return err
		}
	}
	if s.tracks == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(stage, music), 0o755); err != nil {
		return err
	}
	for _, name := range tracks(s.tracks) {
		if err := copyFile(name, filepath.Join(stage, music, filepath.Base(name))); err != nil {
			return err
		}
	}
	return nil
}

// copyAmiga writes the files made of an Amiga version's into stage, and the
// tracks of its disc.
func (s *Source) copyAmiga(read reader, stage string) error {
	files, err := amiga.Convert(read)
	if err != nil {
		return err
	}
	for name, b := range files {
		if err := write(stage, name, b); err != nil {
			return err
		}
	}
	if len(s.amiga) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(stage, music), 0o755); err != nil {
		return err
	}
	for _, t := range s.amiga {
		if err := t.copyTo(filepath.Join(stage, music)); err != nil {
			return err
		}
	}
	return nil
}

// write puts a file with folders in its name, between slashes, into dir.
func write(dir, name string, b []byte) error {
	to := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

func tracks(dir string) (names []string) {
	disc, err := cdaudio.Open(dir, 0)
	if err != nil {
		return nil
	}
	for _, t := range disc.Tracks {
		names = append(names, t.Path)
	}
	return names
}

func copyFile(from, to string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return errors.Join(err, w.Close())
}

// sourceNote is the file beside an import that names what it was made from.
const sourceNote = ".source"

// Import takes the game from what the player chose, a folder, an image or an
// installer, and puts it at the folder to. The same choice is not unpacked
// again.
func Import(chosen, to string) error {
	if b, err := os.ReadFile(to + sourceNote); err == nil && string(b) == chosen && Complete(to) {
		return nil
	}
	parent := filepath.Dir(to)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	s := &Source{}
	if info, err := os.Stat(chosen); err == nil && !info.IsDir() {
		s.amiga = amigaDisc(filepath.Dir(chosen))
	}
	dir, cleanup, err := original.Find(chosen, parent, s.Has)
	if errors.Is(err, original.ErrNotFound) {
		if info, e := os.Stat(chosen); e == nil && info.IsDir() {
			err = s.Check(chosen) // says what is missing
		} else if e == nil && isDisk(chosen) {
			err = s.Check(filepath.Dir(chosen))
		}
	}
	if err != nil {
		return err
	}
	defer cleanup()
	stage, err := os.MkdirTemp(parent, ".import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := s.Copy(dir, stage); err != nil {
		return err
	}
	if err := Check(stage); err != nil {
		return err
	}
	previous := to + ".previous"
	os.RemoveAll(previous)
	if err := os.Rename(to, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(stage, to); err != nil {
		os.Rename(previous, to)
		return err
	}
	os.RemoveAll(previous)
	os.WriteFile(to+sourceNote, []byte(chosen), 0o600) // else it is only unpacked again
	return nil
}
