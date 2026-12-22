package worker

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
)

// PNG converts the screen to a PNG image of the same size.
func (s *Screen) PNG() ([]byte, error) {
	if s.Width <= 0 || s.Height <= 0 || len(s.RGB565) != s.Width*s.Height*2 {
		return nil, fmt.Errorf("invalid screen: %d bytes for %dx%d", len(s.RGB565), s.Width, s.Height)
	}
	img := image.NewRGBA(image.Rect(0, 0, s.Width, s.Height))
	for i, o := 0, 0; i < len(s.RGB565); i, o = i+2, o+4 {
		v := uint16(s.RGB565[i]) | uint16(s.RGB565[i+1])<<8
		r, g, b := byte(v>>11), byte(v>>5&0x3f), byte(v&0x1f)
		// Repeat the high bits in the low ones, so that full intensity becomes 255.
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = r<<3|r>>2, g<<2|g>>4, b<<3|b>>2, 0xff
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
