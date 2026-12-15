package clipproject

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// BlackPNG is the picture of a black piece: a small black PNG that the render fits to the project's size, like any picture of the user's.
func BlackPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
