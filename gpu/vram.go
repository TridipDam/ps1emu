package gpu

// ReadVRAM retrieves a 16-bit pixel from VRAM at coordinate (x, y).
func (g *GPU) ReadVRAM(x, y uint32) uint16 {
	x %= VRAMWidth
	y %= VRAMHeight
	return g.VRAM[y*VRAMWidth+x]
}

// WriteVRAM sets a 16-bit pixel in VRAM at coordinate (x, y).
func (g *GPU) WriteVRAM(x, y uint32, pixel uint16) {
	x %= VRAMWidth
	y %= VRAMHeight
	g.VRAM[y*VRAMWidth+x] = pixel
}

// FillRect fills a rectangular region in VRAM with a 16-bit pixel value.
func (g *GPU) FillRect(x, y, width, height uint32, pixel uint16) {
	for curY := y; curY < y+height; curY++ {
		for curX := x; curX < x+width; curX++ {
			g.WriteVRAM(curX, curY, pixel)
		}
	}
}

// RGB24To16 converts 24-bit RGB components (R, G, B) to PS1 16-bit 1:5:5:5 RGB format.
func RGB24To16(r, g, b uint8) uint16 {
	r5 := uint16(r >> 3)
	g5 := uint16(g >> 3)
	b5 := uint16(b >> 3)
	return r5 | (g5 << 5) | (b5 << 10)
}
