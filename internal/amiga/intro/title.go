package intro

import "image"

// titleTime is a moment, in pictures, at which the game's title stands still.
const titleTime = 2720

// Title is the game's title as the intro shows it.
func Title(file []byte) (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	var last *player
	at := 0
	err := play(file, func(bool) bool {
		at++
		return at <= titleTime
	}, nil, func(p *player) { last = p })
	if err != nil {
		return nil, err
	}
	if at <= titleTime {
		return nil, errDamaged
	}
	last.image = img
	last.draw()
	return img, nil
}
