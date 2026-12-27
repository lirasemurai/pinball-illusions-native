package port

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"

	"pinballillusions/internal/amiga/intro"
)

// amigaTitle is the same picture in a game made from an Amiga version, whose
// intro shows it at half the height in the middle of the screen.
func amigaTitle(path string) (*image.RGBA, error) {
	file, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	half, err := intro.Title(file)
	if err != nil {
		return nil, err
	}
	const w, h, above = intro.Width / 2, intro.Height, intro.Height / 4
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, half.RGBAAt(2*x, above+y/2))
		}
	}
	return img, nil
}

// TitlePicture reads the intro's picture with the game's name from an
// imported game: 320x240 dots, in the DOS versions in four planes.
func TitlePicture(data string) (*image.RGBA, error) {
	const title, w, h, size = 1, 320, 240, 240 * introRow
	path := filepath.Join(data, "INTRO", "INTROPIX.MGL")
	file, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return amigaTitle(filepath.Join(data, "INTRO", "CD32.INT"))
	}
	if err != nil {
		return nil, err
	}
	at := 0
	if len(file) >= 4*title+4 {
		at = int(binary.LittleEndian.Uint32(file[4*title:]))
	}
	if at == 0 || at > len(file)-fullPictures-4*size {
		return nil, fmt.Errorf("invalid pictures %s", path)
	}
	colours, dots := file[at:][:fullPictures], file[at+fullPictures:]
	wide := func(x uint8) uint8 { return uint8(int(x&63) * 255 / 63) }
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := colours[3*int(dots[x%4*size+y*introRow+x/4]):]
			img.SetRGBA(x, y, color.RGBA{wide(c[0]), wide(c[1]), wide(c[2]), 0xFF})
		}
	}
	return img, nil
}
