package gpu

const (
	VRAMWidth  = 1024
	VRAMHeight = 512
	VRAMPixels = VRAMWidth * VRAMHeight // 524,288 16-bit pixels
)

// GP0Mode defines the active input mode for GP0 command processing.
type GP0Mode int

const (
	ModeCommand GP0Mode = iota
	ModeVRAMWrite
	ModeVRAMRead
)

// GPU implements the PlayStation 1 Graphics Processing Unit.
type GPU struct {
	// 1 MiB VRAM buffer (1024x512 16-bit 1555-RGB pixels)
	VRAM [VRAMPixels]uint16

	// Hardware Registers
	GPUSTAT  uint32
	ReadData uint32

	// Display Settings (GP1)
	DisplayStartX  uint32
	DisplayStartY  uint32
	DisplayRangeX1 uint32
	DisplayRangeX2 uint32
	DisplayRangeY1 uint32
	DisplayRangeY2 uint32

	// Drawing Environment Settings (GP0 0xE1..0xE6)
	DrawingAreaX1 uint32
	DrawingAreaY1 uint32
	DrawingAreaX2 uint32
	DrawingAreaY2 uint32
	DrawingOffsetX int32
	DrawingOffsetY int32

	// GP0 Command processing state
	gp0Mode           GP0Mode
	gp0Buffer         []uint32
	gp0WordsRemaining int

	// CPU-to-VRAM Transfer state
	vramWriteX      uint32
	vramWriteY      uint32
	vramWriteWidth  uint32
	vramWriteHeight uint32
	vramWriteCurX   uint32
	vramWriteCurY   uint32
	vramWriteWords  uint32

	// Interrupt Line
	IRQSignal bool
}

// New initializes a GPU instance with default PS1 hardware power-on state.
func New() *GPU {
	gpu := &GPU{
		// Default reset status:
		// Bit 26: Ready to receive command (1)
		// Bit 27: Ready to send VRAM to CPU (1)
		// Bit 28: Ready to receive DMA block (1)
		// Bit 23: Display Disabled (1)
		GPUSTAT: 0x1C000000,
	}

	gpu.Reset()
	return gpu
}

// Reset clears GPU state to initial power-on values.
func (g *GPU) Reset() {
	g.GPUSTAT = 0x1C000000
	g.ReadData = 0
	g.IRQSignal = false
	g.gp0Mode = ModeCommand
	g.gp0Buffer = make([]uint32, 0, 16)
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

// ReadGPUSTAT returns the 32-bit GPUSTAT register value (read from 0x1F801814).
func (g *GPU) ReadGPUSTAT() uint32 {
	stat := g.GPUSTAT

	// Update interrupt bit (bit 24)
	if g.IRQSignal {
		stat |= (1 << 24)
	} else {
		stat &= ^uint32(1 << 24)
	}

	return stat
}

// ReadGPUData returns the current ReadData register value (read from 0x1F801810).
func (g *GPU) ReadDataRegister() uint32 {
	return g.ReadData
}
