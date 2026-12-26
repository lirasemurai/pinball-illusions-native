package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pinballillusions/internal/amiga/floppy"
)

// amigaNames are files by which an Amiga version is known.
var amigaNames = []string{"main.bin", "menudata.bin", "Table001.bin"}

// A reader gives the files of an Amiga version by their names.
type reader func(name string) ([]byte, error)

// amigaFiles finds an Amiga version in dir: its files, or the images of its
// floppy disks. It is nil if there is none.
func amigaFiles(dir string) reader {
	loose := func(name string) ([]byte, error) {
		b, err := os.ReadFile(find(dir, name))
		if err != nil {
			return nil, fmt.Errorf("%s is missing", name)
		}
		return b, nil
	}
	if has(func(name string) bool { return find(dir, name) != "" }) {
		return loose
	}
	disks := openDisks(dir)
	if len(disks) == 0 {
		return nil
	}
	return func(name string) ([]byte, error) {
		for _, d := range disks {
			if b, err := d.ReadFile(name); err == nil {
				return b, nil
			}
		}
		return nil, fmt.Errorf("%s is not on the disks: all four images have to be in one folder", name)
	}
}

func has(one func(name string) bool) bool {
	for _, name := range amigaNames {
		if !one(name) {
			return false
		}
	}
	return true
}

func isDisk(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".adf" || ext == ".ipf"
}

// openDisks opens the images in dir, if one of them has a file of the game.
func openDisks(dir string) (disks []*floppy.Disk) {
	const mostSize = 4 << 20
	ours := false
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !isDisk(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > mostSize {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		d, err := floppy.Open(b)
		if err != nil {
			continue
		}
		disks = append(disks, d)
		for _, name := range amigaNames {
			if _, err := d.ReadFile(name); err == nil {
				ours = true
			}
		}
	}
	if !ours {
		return nil
	}
	return disks
}
