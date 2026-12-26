package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/original"
)

// audioTrack is one of a disc image: a part of a file, as on the CD.
type audioTrack struct {
	number   int
	file     string
	from, to int64 // to is 0 for the file's end
}

const (
	rawSector     = 2352
	sectorsSecond = 75
)

var (
	cueFile  = regexp.MustCompile(`(?i)^\s*FILE\s+(?:"([^"]+)"|(\S+))`)
	cueTrack = regexp.MustCompile(`(?i)^\s*TRACK\s+(\d+)\s+(\S+)`)
	cueIndex = regexp.MustCompile(`(?i)^\s*INDEX\s+(\d+)\s+(\d+):(\d+):(\d+)`)
)

// readCue gives the audio tracks of a cue sheet, and the file with track 1.
func readCue(name string) (data string, list []audioTrack, err error) {
	const mostSize = 1 << 20
	if info, err := os.Stat(name); err != nil || info.Size() > mostSize {
		return "", nil, err
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return "", nil, err
	}
	var file string
	audio, number := false, 0
	open := -1 // the track in list whose end is not yet known
	for _, line := range strings.Split(string(b), "\n") {
		if m := cueFile.FindStringSubmatch(line); m != nil {
			// only the name counts: sheets are moved about with their files
			at := strings.ReplaceAll(m[1]+m[2], `\`, "/")
			file, open = find(filepath.Dir(name), at[strings.LastIndex(at, "/")+1:]), -1
			continue
		}
		if m := cueTrack.FindStringSubmatch(line); m != nil {
			number, _ = strconv.Atoi(m[1])
			audio = strings.EqualFold(m[2], "AUDIO")
			if number == 1 {
				data = file
			}
			continue
		}
		m := cueIndex.FindStringSubmatch(line)
		if m == nil || file == "" {
			continue
		}
		minute, _ := strconv.Atoi(m[2])
		second, _ := strconv.Atoi(m[3])
		frame, _ := strconv.Atoi(m[4])
		at := int64((minute*60+second)*sectorsSecond+frame) * rawSector
		if open >= 0 && list[open].number != number { // ends where the gap before the next one begins
			list[open].to, open = at, -1
		}
		if index, _ := strconv.Atoi(m[1]); index == 1 && audio && number > 1 {
			open = len(list)
			list = append(list, audioTrack{number: number, file: file, from: at})
		}
	}
	return data, list, nil
}

// amigaDisc finds the cue sheet of the CD32 disc in dir, and gives its audio
// tracks.
func amigaDisc(dir string) []audioTrack {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".cue") {
			continue
		}
		data, list, err := readCue(filepath.Join(dir, e.Name()))
		if err != nil || data == "" || len(list) == 0 {
			continue
		}
		disc, err := original.OpenImage(data)
		if err != nil {
			continue
		}
		ours := disc.Has("main.bin") && disc.Has("menudata.bin") && disc.Has("Table001.bin")
		disc.Close()
		if ours {
			return list
		}
	}
	return nil
}

// copyTo writes the track as a file of its own into dir.
func (t audioTrack) copyTo(dir string) error {
	r, err := os.Open(t.file)
	if err != nil {
		return err
	}
	defer r.Close()
	info, err := r.Stat()
	if err != nil {
		return err
	}
	to := info.Size()
	if t.to != 0 {
		to = min(to, t.to)
	}
	if t.from >= to {
		return nil // the image is cut off
	}
	w, err := os.Create(filepath.Join(dir, fmt.Sprintf("Track%02d.bin", t.number)))
	if err != nil {
		return err
	}
	_, err = io.Copy(w, io.NewSectionReader(r, t.from, to-t.from))
	if e := w.Close(); err == nil {
		err = e
	}
	return err
}
