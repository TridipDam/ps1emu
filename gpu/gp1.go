package gpu

// WriteGP1 processes control commands written to GP1 (MMIO address 0x1F801814).
func (g *GPU) WriteGP1(val uint32) {
	cmd := (val >> 24) & 0xFF

	switch cmd {
	case 0x00: // Reset GPU
		g.resetGPU()

	case 0x01: // Reset Command Buffer
		g.gp0Mode = ModeCommand
		g.gp0Buffer = g.gp0Buffer[:0]
		g.gp0WordsRemaining = 0

	case 0x02: // Acknowledge GPU Interrupt
		g.IRQSignal = false
		g.GPUSTAT &= ^uint32(1 << 24)

	case 0x03: // Display Enable
		if (val & 1) != 0 {
			g.GPUSTAT |= (1 << 23) // Display Disabled
		} else {
			g.GPUSTAT &= ^uint32(1 << 23) // Display Enabled
		}

	case 0x04: // DMA Direction
		g.GPUSTAT = (g.GPUSTAT &^ (3 << 29)) | ((val & 3) << 29)

	case 0x05: // Start of Display Area in VRAM
		g.DisplayStartX = val & 0x3FF
		g.DisplayStartY = (val >> 10) & 0x1FF

	case 0x06: // Horizontal Display Range
		g.DisplayRangeX1 = val & 0xFFF
		g.DisplayRangeX2 = (val >> 12) & 0xFFF

	case 0x07: // Vertical Display Range
		g.DisplayRangeY1 = val & 0x3FF
		g.DisplayRangeY2 = (val >> 10) & 0x3FF

	case 0x08: // Display Mode
		// Res1 (bits 0-1) -> GPUSTAT bits 17-18
		res1 := val & 3
		// Res2 (bit 6) -> GPUSTAT bit 16
		res2 := (val >> 6) & 1
		// Video Mode (bit 3) -> GPUSTAT bit 20
		vmode := (val >> 3) & 1
		// Color Depth (bit 4) -> GPUSTAT bit 21
		cdepth := (val >> 4) & 1
		// Interlace (bit 5) -> GPUSTAT bit 22
		interlace := (val >> 5) & 1
		// Reverse (bit 7) -> GPUSTAT bit 14
		reverse := (val >> 7) & 1

		g.GPUSTAT = (g.GPUSTAT &^ (3 << 17)) | (res1 << 17)
		g.GPUSTAT = (g.GPUSTAT &^ (1 << 16)) | (res2 << 16)
		g.GPUSTAT = (g.GPUSTAT &^ (1 << 20)) | (vmode << 20)
		g.GPUSTAT = (g.GPUSTAT &^ (1 << 21)) | (cdepth << 21)
		g.GPUSTAT = (g.GPUSTAT &^ (1 << 22)) | (interlace << 22)
		g.GPUSTAT = (g.GPUSTAT &^ (1 << 14)) | (reverse << 14)

	default:
		if cmd >= 0x10 && cmd <= 0x1F {
			g.getGPUInfo(val & 0xF)
		}
	}
}

func (g *GPU) resetGPU() {
	g.GPUSTAT = 0x1C000000
	g.ReadData = 0
	g.IRQSignal = false
	g.gp0Mode = ModeCommand
	g.gp0Buffer = g.gp0Buffer[:0]
	g.gp0WordsRemaining = 0

	g.DisplayStartX = 0
	g.DisplayStartY = 0
	g.DisplayRangeX1 = 0x200
	g.DisplayRangeX2 = 0xC00
	g.DisplayRangeY1 = 0x10
	g.DisplayRangeY2 = 0x100

	g.DrawingAreaX1 = 0
	g.DrawingAreaY1 = 0
	g.DrawingAreaX2 = 0
	g.DrawingAreaY2 = 0
	g.DrawingOffsetX = 0
	g.DrawingOffsetY = 0
}

func (g *GPU) getGPUInfo(param uint32) {
	switch param {
	case 0x02: // Texture Window
		g.ReadData = 0
	case 0x03: // Drawing Area Top-Left
		g.ReadData = g.DrawingAreaX1 | (g.DrawingAreaY1 << 10)
	case 0x04: // Drawing Area Bottom-Right
		g.ReadData = g.DrawingAreaX2 | (g.DrawingAreaY2 << 10)
	case 0x05: // Drawing Offset
		g.ReadData = uint32(g.DrawingOffsetX&0x7FF) | (uint32(g.DrawingOffsetY&0x7FF) << 11)
	case 0x07: // GPU Version
		g.ReadData = 0x2
	default:
		g.ReadData = 0
	}
}
