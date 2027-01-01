//go:build ebitentest && !editor && !js

package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
)

// writeBox writes a white square as a picture.
func writeBox(file string) error {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return err
	}
	return os.WriteFile(file, data.Bytes(), 0o644)
}

// hasWhite reports whether img shows a white pixel, such as one of the box.
func hasWhite(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); r&g&b == 0xffff {
				return true
			}
		}
	}
	return false
}
