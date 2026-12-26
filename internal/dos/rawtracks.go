package dos

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"

	"pinballillusions/internal/sound"
)

// Tracks as they are on a CD, which internal/install takes from the image of
// the Amiga's disc: 16-bit stereo, little-endian.
const (
	rawName    = "Track%02d.bin"
	rawRate    = 44100
	rawFrame   = 4 // bytes
	rawSector  = rawRate / cdaudio.SectorsPerSecond * rawFrame
	rawGap     = 2 * cdaudio.SectorsPerSecond
	mostTracks = 99
)

// discPlayer plays the sectors of a disc, at sound.Rate.
type discPlayer interface {
	Disc() *cdaudio.Disc
	Playing() bool
	Play(start, count int) error
	Stop()
	Render(n int) []byte
}

// openDisc finds the tracks in dir, packed or not.
func openDisc(dir string) (discPlayer, error) {
	disc, err := cdaudio.Open(dir, dataSectors)
	if err != nil {
		return nil, err
	}
	if len(disc.Tracks) > 0 {
		return cdaudio.NewPlayer(disc, sound.Rate), nil
	}
	at := dataSectors
	for n := 2; n <= mostTracks; n++ {
		name := filepath.Join(dir, fmt.Sprintf(rawName, n))
		info, err := os.Stat(name)
		if err != nil {
			continue
		}
		t := cdaudio.Track{Number: n, Path: name, Start: at + rawGap, Sectors: int(info.Size() / rawSector)}
		disc.Tracks = append(disc.Tracks, t)
		at = t.Start + t.Sectors
	}
	return &rawPlayer{disc: disc}, nil
}

type rawPlayer struct {
	disc *cdaudio.Disc
	f    *os.File
	in   []byte // what was read and not yet played
	from int    // where the next frame of sound is, in 1/sound.Rate of a frame of in
	left int    // frames of sound
}

func (p *rawPlayer) Disc() *cdaudio.Disc { return p.disc }

func (p *rawPlayer) Playing() bool { return p.left > 0 }

func (p *rawPlayer) Stop() {
	if p.f != nil {
		p.f.Close()
	}
	p.f, p.in, p.from, p.left = nil, nil, 0, 0
}

// Play plays count sectors from sector start, within a track.
func (p *rawPlayer) Play(start, count int) error {
	p.Stop()
	t, ok := p.disc.Find(start)
	if !ok {
		return nil
	}
	from := max(0, start-t.Start)
	if count = min(count, t.Sectors-from); count <= 0 {
		return nil
	}
	f, err := os.Open(t.Path)
	if err != nil {
		return err
	}
	if _, err := f.Seek(int64(from)*rawSector, io.SeekStart); err != nil {
		f.Close()
		return err
	}
	p.f, p.left = f, count*sectorFrames
	return nil
}

// Render gives n stereo frames, silent ones when it is stopped.
func (p *rawPlayer) Render(n int) []byte {
	out := make([]byte, n*rawFrame)
	n = min(n, p.left)
	if n == 0 {
		return out
	}
	// between two frames of the CD, so one more than those passed
	need := ((p.from+(n-1)*rawRate)/sound.Rate + 2) * rawFrame
	if have := len(p.in); have < need {
		p.in = append(p.in, make([]byte, need-have)...)
		io.ReadFull(p.f, p.in[have:]) // behind the end it is silent
	}
	sample := func(at int) int { return int(int16(binary.LittleEndian.Uint16(p.in[at:]))) }
	for i := range n {
		at, part := p.from/sound.Rate*rawFrame, p.from%sound.Rate
		for c := 0; c < rawFrame; c += 2 {
			a, b := sample(at+c), sample(at+rawFrame+c)
			binary.LittleEndian.PutUint16(out[i*rawFrame+c:], uint16(int16(a+(b-a)*part/sound.Rate)))
		}
		p.from += rawRate
	}
	passed := p.from / sound.Rate
	p.in = append(p.in[:0], p.in[min(passed*rawFrame, len(p.in)):]...)
	p.from %= sound.Rate
	if p.left -= n; p.left == 0 {
		p.Stop()
	}
	return out
}
