package install

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pinballillusions/internal/amiga"
)

// TestImport imports PI_SOURCE, a GOG installer or anything else that has the
// game, and compares the files with PI_GAME_DIR, which tools/pmax.py unpacked.
func TestImport(t *testing.T) {
	source, dir := os.Getenv("PI_SOURCE"), os.Getenv("PI_GAME_DIR")
	if source == "" || dir == "" {
		t.Skip("PI_SOURCE or PI_GAME_DIR is not set")
	}
	to := filepath.Join(t.TempDir(), "Data")
	if err := Import(source, to); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		n++
		rel, _ := filepath.Rel(dir, path)
		want, _ := os.ReadFile(path)
		if got, err := os.ReadFile(filepath.Join(to, rel)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs: %v", rel, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(n, "files,", len(tracks(filepath.Join(to, music))), "tracks")
	if entries, _ := os.ReadDir(filepath.Dir(to)); len(entries) != 2 {
		t.Errorf("the import leaves something behind: %v", entries)
	}
}

// TestImportAmiga imports PI_CD32_DIR, the files of the Amiga CD32 version, as
// they are and in a disc image.
func TestImportAmiga(t *testing.T) {
	dir := os.Getenv("PI_CD32_DIR")
	if dir == "" {
		t.Skip("PI_CD32_DIR is not set")
	}
	names := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			names[strings.ToUpper(e.Name())] = b
		}
	}
	disc := t.TempDir()
	cue := filepath.Join(disc, "game.cue")
	sound := func(value byte, sectors int) []byte { return bytes.Repeat([]byte{value}, rawSector*sectors) }
	const sheet = "FILE \"game (Track 01).bin\" BINARY\r\n  TRACK 01 MODE1/2352\r\n    INDEX 01 00:00:00\r\n" +
		"FILE \"game (Track 02).bin\" BINARY\r\n  TRACK 02 AUDIO\r\n    INDEX 00 00:00:00\r\n    INDEX 01 00:00:20\r\n" +
		"FILE \"game (Track 03).bin\" BINARY\r\n  TRACK 03 AUDIO\r\n    INDEX 01 00:00:00\r\n"
	for name, b := range map[string][]byte{"game (Track 01).bin": rawImage(names), "game (Track 02).bin": sound(2, 100), "game (Track 03).bin": sound(3, 100),
		"game.cue": []byte(sheet)} {
		if err := os.WriteFile(filepath.Join(disc, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{dir, disc, cue, filepath.Join(disc, "game (Track 01).bin")} {
		to := filepath.Join(t.TempDir(), "Data")
		if err := Import(source, to); err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		b, _ := os.ReadFile(filepath.Join(to, image))
		if tables, err := checkImage(b); tables != amiga.Tables || err != nil {
			t.Errorf("%s: %d tables, %v", source, tables, err)
		}
		if _, err := os.Stat(filepath.Join(to, "INTRO", "CD32.INT")); err != nil {
			t.Error(err)
		}
		if source == dir { // no tracks there
			continue
		}
		for name, want := range map[string][]byte{"Track02.bin": sound(2, 80), "Track03.bin": sound(3, 100)} {
			if b, err := os.ReadFile(filepath.Join(to, music, name)); !bytes.Equal(b, want) {
				t.Errorf("%s: %s has %d bytes, %v", source, name, len(b), err)
			}
		}
	}
	// what is missing or damaged is refused
	for _, name := range []string{"Table002.bin", "tables.bin", "flipdat1.bin", "main.bin"} {
		bad := t.TempDir()
		for n, b := range names {
			if strings.EqualFold(n, name) {
				b = b[:len(b)/2]
			}
			os.WriteFile(filepath.Join(bad, n), b, 0o644)
		}
		if err := Import(bad, filepath.Join(t.TempDir(), "Data")); err == nil {
			t.Errorf("the game is imported with half of %s", name)
		}
	}
}

// TestImportDOSFloppy imports PI_DOS_FLOPPY_DIR, the DOS version on floppy disks,
// and compares it with that of the CD in PI_GAME_DIR: the files are the same but
// for the fourth table, and so are the program's data but for the menu's pages.
func TestImportDOSFloppy(t *testing.T) {
	source, dir := os.Getenv("PI_DOS_FLOPPY_DIR"), os.Getenv("PI_GAME_DIR")
	if source == "" || dir == "" {
		t.Skip("PI_DOS_FLOPPY_DIR or PI_GAME_DIR is not set")
	}
	to := filepath.Join(t.TempDir(), "Data")
	if err := Import(source, to); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := filepath.WalkDir(to, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		n++
		rel, _ := filepath.Rel(to, path)
		got, _ := os.ReadFile(path)
		want, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Error(err)
			return nil
		}
		if rel != image {
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs", rel)
			}
			return nil
		}
		if tables, err := checkImage(got); tables != amiga.Tables || err != nil {
			t.Errorf("%d tables, %v", tables, err)
		}
		const head, menu, menuEnd = 0x24, 0x18F8, 0x2016
		for i := head; i < len(got); i++ {
			// what is 0 is the code, which the port does without
			if at := i - head; got[i] != 0 && got[i] != want[i] && (at < menu || at >= menuEnd) {
				t.Fatalf("the program differs at %X", at)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(n, "files")
}

// TestImportDisks imports PI_DISKS_DIR, a folder with the images of the floppy
// version, and refuses it with one of them missing.
func TestImportDisks(t *testing.T) {
	dir := os.Getenv("PI_DISKS_DIR")
	if dir == "" {
		t.Skip("PI_DISKS_DIR is not set")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	part := t.TempDir()
	var disks []string
	for _, e := range entries {
		if isDisk(e.Name()) {
			disks = append(disks, filepath.Join(dir, e.Name()))
		}
	}
	for _, name := range disks[1:] {
		if err := copyFile(name, filepath.Join(part, filepath.Base(name))); err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{dir, disks[2]} {
		to := filepath.Join(t.TempDir(), "Data")
		if err := Import(source, to); err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		b, _ := os.ReadFile(filepath.Join(to, image))
		if tables, err := checkImage(b); tables != amiga.Tables || err != nil {
			t.Errorf("%s: %d tables, %v", source, tables, err)
		}
	}
	if err := Import(part, filepath.Join(t.TempDir(), "Data")); err == nil || !strings.Contains(err.Error(), "four images") {
		t.Errorf("with a disk missing: %v", err)
	}
}

// TestCue reads the sheet of an image in one file.
func TestCue(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "ALL.BIN")
	os.WriteFile(image, make([]byte, 400*rawSector), 0o644)
	sheet := filepath.Join(dir, "all.cue")
	os.WriteFile(sheet, []byte("FILE \"C:\\old\\all.bin\" BINARY\nTRACK 01 MODE1/2352\nINDEX 01 00:00:00\n"+
		"TRACK 02 AUDIO\nINDEX 00 00:01:00\nINDEX 01 00:02:00\nTRACK 03 AUDIO\nINDEX 01 00:04:10\n"), 0o644)
	data, list, err := readCue(sheet)
	want := []audioTrack{{2, image, 150 * rawSector, 310 * rawSector}, {3, image, 310 * rawSector, 0}}
	if err != nil || data != image || !slices.Equal(list, want) {
		t.Errorf("%s: %v, %v", data, list, err)
	}
	if err := list[1].copyTo(dir); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "Track03.bin")); err != nil || info.Size() != 90*rawSector {
		t.Error(info, err)
	}
	os.WriteFile(sheet, []byte("FILE nothing.bin BINARY\nTRACK 02 AUDIO\nINDEX 01 99:99\nINDEX 01 00:00:00"), 0o644)
	if _, list, _ := readCue(sheet); len(list) != 0 {
		t.Error("tracks without a file:", list)
	}
}

// rawImage makes a CD's data track with files in its root, in sectors of 2352
// bytes.
func rawImage(files map[string][]byte) []byte {
	const user, raw, head, first = 2048, 2352, 16, 20
	le := binary.LittleEndian
	record := func(name string, lba, size, flags int) []byte {
		r := make([]byte, (33+len(name)+1)&^1)
		r[0], r[25], r[32] = byte(len(r)), byte(flags), byte(len(name))
		le.PutUint32(r[2:], uint32(lba))
		le.PutUint32(r[10:], uint32(size))
		copy(r[33:], name)
		return r
	}
	var root, data []byte
	for name, b := range files {
		root = append(root, record(name+";1", first+len(data)/user, len(b), 0)...)
		data = append(data, b...)
		data = append(data, make([]byte, -len(b)&(user-1))...)
	}
	volume := make([]byte, first*user)
	copy(volume[16*user:], "\x01CD001\x01")
	copy(volume[16*user+156:], record("\x00", 18, user, 2))
	copy(volume[18*user:], root)
	volume = append(volume, data...)
	var out []byte
	for ; len(volume) > 0; volume = volume[user:] {
		out = append(append(append(out, make([]byte, head)...), volume[:user]...), make([]byte, raw-head-user)...)
	}
	return out
}

func TestDamaged(t *testing.T) {
	dir := t.TempDir()
	to := filepath.Join(dir, "Data")
	if err := Import(dir, to); err == nil {
		t.Error("an empty folder is imported")
	}
	for _, size := range []int{10, archiveAt + 4, archiveAt + 5000} {
		if err := os.WriteFile(filepath.Join(dir, "illusion.exe"), bytes.Repeat([]byte{0x47}, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Import(dir, to); err == nil {
			t.Errorf("a damaged program of %d bytes is imported", size)
		}
	}
	a := archived{name: "x", size: 1000, packed: 500}
	for _, b := range []byte{0, 0x55, 0xFF} {
		if _, err := a.read(bytes.NewReader(bytes.Repeat([]byte{b}, 600))); err != nil {
			t.Log(err) // but no panic
		}
	}
}
