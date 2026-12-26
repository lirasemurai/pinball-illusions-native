package install

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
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
	for name, b := range map[string][]byte{"game (Track 01).bin": rawImage(names), "game (Track 02).bin": make([]byte, 2352*100), "game.cue": []byte("FILE")} {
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
