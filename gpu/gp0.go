package gpu

// WriteGP0 processes rendering commands and data written to GP0 (MMIO address 0x1F801810).
func (g *GPU) WriteGP0(val uint32) {
	if g.gp0Mode == ModeVRAMWrite {
		g.writeVRAMData(val)
		return
	}

	g.gp0Buffer = append(g.gp0Buffer, val)

	if g.gp0WordsRemaining == 0 {
		g.gp0WordsRemaining = g.getCommandLength(g.gp0Buffer[0])
	}

	g.gp0WordsRemaining--

	if g.gp0WordsRemaining == 0 {
		g.executeGP0Command()
		g.gp0Buffer = g.gp0Buffer[:0]
	}
}

func (g *GPU) getCommandLength(firstWord uint32) int {
	cmd := (firstWord >> 24) & 0xFF

	switch {
	case cmd == 0x00: // NOP
		return 1
	case cmd == 0x01: // Clear Cache
		return 1
	case cmd == 0x02: // Fill Rect in VRAM
		return 3
	case cmd == 0x1F: // Interrupt Request
		return 1

	case cmd >= 0x20 && cmd <= 0x3F: // Polygon
		isQuad := (cmd & 8) != 0
		isTextured := (cmd & 4) != 0
		isGouraud := (cmd & 16) != 0

		numVerts := 3
		if isQuad {
			numVerts = 4
		}

		wordsPerVert := 1 // X, Y
		if isTextured {
			wordsPerVert++ // U, V, CLUT/Texpage
		}
		if isGouraud {
			wordsPerVert++ // Color
		}

		total := 1 + wordsPerVert // Base color + V0
		if isGouraud {
			// First vertex color is in firstWord, so V0 only has X,Y (+UV)
			total = 1 + (wordsPerVert - 1)
		}

		for i := 1; i < numVerts; i++ {
			total += wordsPerVert
		}
		return total

	case cmd >= 0x60 && cmd <= 0x7F: // Rectangles / Sprites
		isTextured := (cmd & 4) != 0
		sizeCode := (cmd >> 3) & 3

		len := 2 // Color + TopLeft X,Y
		if isTextured {
			len++ // U, V, CLUT
		}
		if sizeCode == 0 { // Variable size
			len++ // Width, Height
		}
		return len

	case cmd == 0xA0: // CPU to VRAM Transfer
		return 3

	case cmd == 0xC0: // VRAM to CPU Transfer
		return 3

	case cmd >= 0xE1 && cmd <= 0xE6: // Environment settings
		return 1

	default:
		return 1
	}
}

func (g *GPU) executeGP0Command() {
	firstWord := g.gp0Buffer[0]
	cmd := (firstWord >> 24) & 0xFF

	switch {
	case cmd == 0x02: // Fill Rect in VRAM
		r := uint8(firstWord & 0xFF)
		gColor := uint8((firstWord >> 8) & 0xFF)
		b := uint8((firstWord >> 16) & 0xFF)
		pixel16 := RGB24To16(r, gColor, b)

		x := g.gp0Buffer[1] & 0xFFFF
		y := (g.gp0Buffer[1] >> 16) & 0xFFFF
		w := g.gp0Buffer[2] & 0xFFFF
		h := (g.gp0Buffer[2] >> 16) & 0xFFFF

		g.FillRect(x, y, w, h, pixel16)

	case cmd == 0x1F: // Interrupt Request
		g.IRQSignal = true
		g.GPUSTAT |= (1 << 24)

	case cmd == 0xA0: // CPU to VRAM Transfer
		x := g.gp0Buffer[1] & 0xFFFF
		y := (g.gp0Buffer[1] >> 16) & 0xFFFF
		w := g.gp0Buffer[2] & 0xFFFF
		h := (g.gp0Buffer[2] >> 16) & 0xFFFF

		if w == 0 {
			w = 1024
		}
		if h == 0 {
			h = 512
		}

		totalPixels := w * h
		totalWords := (totalPixels + 1) / 2

		g.vramWriteX = x & 0x3FF
		g.vramWriteY = y & 0x1FF
		g.vramWriteWidth = w
		g.vramWriteHeight = h
		g.vramWriteCurX = g.vramWriteX
		g.vramWriteCurY = g.vramWriteY
		g.vramWriteWords = totalWords

		g.gp0Mode = ModeVRAMWrite

	case cmd == 0xE1: // Draw Mode setting
		// Update GPUSTAT bits 0-10 & bit 15
		g.GPUSTAT = (g.GPUSTAT &^ 0x7FF) | (firstWord & 0x7FF)
		if (firstWord & (1 << 11)) != 0 {
			g.GPUSTAT |= (1 << 15) // Texture Disable
		} else {
			g.GPUSTAT &= ^uint32(1 << 15)
		}

	case cmd == 0xE3: // Drawing Area Top-Left
		g.DrawingAreaX1 = firstWord & 0x3FF
		g.DrawingAreaY1 = (firstWord >> 10) & 0x3FF

	case cmd == 0xE4: // Drawing Area Bottom-Right
		g.DrawingAreaX2 = firstWord & 0x3FF
		g.DrawingAreaY2 = (firstWord >> 10) & 0x3FF

	case cmd == 0xE5: // Drawing Offset
		x := int32(firstWord & 0x7FF)
		y := int32((firstWord >> 11) & 0x7FF)
		// Sign extend 11-bit
		if (x & 0x400) != 0 {
			x |= ^int32(0x7FF)
		}
		if (y & 0x400) != 0 {
			y |= ^int32(0x7FF)
		}
		g.DrawingOffsetX = x
		g.DrawingOffsetY = y

	case cmd == 0xE6: // Mask Bit setting
		g.GPUSTAT = (g.GPUSTAT &^ (3 << 11)) | ((firstWord & 3) << 11)
	}
}

func (g *GPU) writeVRAMData(val uint32) {
	pixel1 := uint16(val & 0xFFFF)
	pixel2 := uint16((val >> 16) & 0xFFFF)

	// Write Pixel 1
	g.WriteVRAM(g.vramWriteCurX, g.vramWriteCurY, pixel1)
	g.advanceVRAMWritePos()

	// Write Pixel 2 if within boundaries
	if g.vramWriteWords > 0 {
		g.WriteVRAM(g.vramWriteCurX, g.vramWriteCurY, pixel2)
		g.advanceVRAMWritePos()
	}

	if g.vramWriteWords > 0 {
		g.vramWriteWords--
	}

	if g.vramWriteWords == 0 {
		g.gp0Mode = ModeCommand
	}
}

func (g *GPU) advanceVRAMWritePos() {
	g.vramWriteCurX++
	if g.vramWriteCurX >= g.vramWriteX+g.vramWriteWidth {
		g.vramWriteCurX = g.vramWriteX
		g.vramWriteCurY++
	}
}
