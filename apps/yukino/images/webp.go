package images

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"io"

	"golang.org/x/image/riff"
	"golang.org/x/image/webp"
)

func uint24LE(b []byte) int {
	return int(b[0]) | int(b[1])<<8 | int(b[2])<<16
}

// An ANMF frame contains still WebP chunks, possibly covering only part of the canvas.
func decodeFirstWebPFrame(ctx context.Context, data []byte, config image.Config) (image.Image, error) {
	input := bytes.NewReader(data)
	_, chunks, err := riff.NewReader(input)
	if err != nil {
		return nil, err
	}
	animation := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, n, _, err := chunks.Next()
		if err != nil {
			return nil, err
		}
		switch string(id[:]) {
		case "ANIM":
			if animation || n != 6 {
				return nil, errors.New("Invalid WebP animation header.")
			}
			animation = true
		case "ANMF":
			if !animation || n < 24 || uint64(n) > uint64(input.Len()) {
				return nil, errors.New("Invalid WebP animation frame.")
			}
			frame := data[len(data)-input.Len():][:n]
			x, y := 2*uint24LE(frame), 2*uint24LE(frame[3:])
			w, h := 1+uint24LE(frame[6:]), 1+uint24LE(frame[9:])
			canvas := image.Rect(0, 0, config.Width, config.Height)
			rect := image.Rect(x, y, x+w, y+h)
			if !rect.In(canvas) {
				return nil, errors.New("WebP frame exceeds canvas.")
			}

			// Keep VP8X so the decoder checks the bitstream dimensions before allocation.
			var header [30]byte
			copy(header[:], data[:30])
			binary.LittleEndian.PutUint32(header[4:], n+6)
			header[20] = 0
			if string(frame[16:20]) == "ALPH" {
				header[20] = 0x10
			}
			copy(header[24:], frame[6:12])
			img, err := webp.Decode(io.MultiReader(bytes.NewReader(header[:]), bytes.NewReader(frame[16:])))
			if err != nil {
				return nil, err
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if rect == canvas {
				return img, nil
			}
			out := image.NewNRGBA(canvas)
			draw.Draw(out, rect, img, img.Bounds().Min, draw.Src)
			return out, nil
		}
	}
}
