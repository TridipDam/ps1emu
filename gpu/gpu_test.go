package gpu_test

import (
	"testing"

	"ps1emu/gpu"
)

func TestGPUInitializationAndReset(t *testing.T) {
	g := gpu.New()

	stat := g.ReadGPUSTAT()
	// Bit 26 (Ready to receive cmd), 27 (Ready to send VRAM), 28 (Ready to receive DMA) should be 1
	if (stat & (1 << 26)) == 0 {
		t.Errorf("Expected GPUSTAT bit 26 to be 1, got 0x%08X", stat)
	}
	if (stat & (1 << 27)) == 0 {
		t.Errorf("Expected GPUSTAT bit 27 to be 1, got 0x%08X", stat)
	}
	if (stat & (1 << 28)) == 0 {
		t.Errorf("Expected GPUSTAT bit 28 to be 1, got 0x%08X", stat)
	}
}

func TestGP1ControlCommands(t *testing.T) {
	g := gpu.New()

	// GP1 0x03: Display Enable (0 = Enable, 1 = Disable)
	g.WriteGP1(0x03000001) // Disable display
	if (g.ReadGPUSTAT() & (1 << 23)) == 0 {
		t.Errorf("Expected GPUSTAT bit 23 (Display Disable) to be set")
	}

	g.WriteGP1(0x03000000) // Enable display
	if (g.ReadGPUSTAT() & (1 << 23)) != 0 {
		t.Errorf("Expected GPUSTAT bit 23 (Display Disable) to be cleared")
	}

	// GP1 0x04: DMA Direction (0x2 = CPUtoGPU)
	g.WriteGP1(0x04000002)
	dmaDir := (g.ReadGPUSTAT() >> 29) & 3
	if dmaDir != 2 {
		t.Errorf("Expected DMA Direction 2 (CPUtoGPU), got %d", dmaDir)
	}

	// GP1 0x10: Get GPU Info (0x7 = GPU Version)
	g.WriteGP1(0x10000007)
	if g.ReadDataRegister() != 0x2 {
		t.Errorf("Expected GPU Version 0x2 in ReadData, got 0x%08X", g.ReadDataRegister())
	}
}

func TestGP0FillRect(t *testing.T) {
	g := gpu.New()

	// FillRect at X=10, Y=20, W=4, H=4 with Red Color (255, 0, 0)
	// Color 255, 0, 0 -> 16-bit 0x001F (R5=31, G5=0, B5=0)
	g.WriteGP0(0x020000FF)            // Opcode 0x02 + RGB(255, 0, 0)
	g.WriteGP0((20 << 16) | 10)       // (Y << 16) | X
	g.WriteGP0((4 << 16) | 4)         // (Height << 16) | Width

	// Check pixel inside filled rect
	pixel := g.ReadVRAM(10, 20)
	if pixel != 0x001F {
		t.Errorf("Expected VRAM pixel 0x001F, got 0x%04X", pixel)
	}

	// Check pixel outside filled rect
	pixelOutside := g.ReadVRAM(9, 20)
	if pixelOutside != 0 {
		t.Errorf("Expected outside VRAM pixel 0x0000, got 0x%04X", pixelOutside)
	}
}

func TestGP0CPUToVRAMTransfer(t *testing.T) {
	g := gpu.New()

	// CPU to VRAM Transfer at X=0, Y=0, W=2, H=1 (2 pixels total -> 1 word)
	g.WriteGP0(0xA0000000)      // Opcode 0xA0
	g.WriteGP0((0 << 16) | 0)   // Dest (0, 0)
	g.WriteGP0((1 << 16) | 2)   // Size W=2, H=1

	// Stream 1 word containing Pixel1=0x1234, Pixel2=0x5678
	g.WriteGP0(0x56781234)

	p1 := g.ReadVRAM(0, 0)
	p2 := g.ReadVRAM(1, 0)

	if p1 != 0x1234 {
		t.Errorf("Expected pixel 0 at (0,0) to be 0x1234, got 0x%04X", p1)
	}
	if p2 != 0x5678 {
		t.Errorf("Expected pixel 1 at (1,0) to be 0x5678, got 0x%04X", p2)
	}
}

func TestGP0EnvironmentSettings(t *testing.T) {
	g := gpu.New()

	// GP0 0xE3: Drawing Area Top-Left (X1=10, Y1=20)
	g.WriteGP0(0xE3000000 | (20 << 10) | 10)
	if g.DrawingAreaX1 != 10 || g.DrawingAreaY1 != 20 {
		t.Errorf("Expected Drawing Area Top-Left (10, 20), got (%d, %d)", g.DrawingAreaX1, g.DrawingAreaY1)
	}

	// GP0 0xE4: Drawing Area Bottom-Right (X2=320, Y2=240)
	g.WriteGP0(0xE4000000 | (240 << 10) | 320)
	if g.DrawingAreaX2 != 320 || g.DrawingAreaY2 != 240 {
		t.Errorf("Expected Drawing Area Bottom-Right (320, 240), got (%d, %d)", g.DrawingAreaX2, g.DrawingAreaY2)
	}

	// GP0 0xE5: Drawing Offset (X=15, Y=25)
	g.WriteGP0(0xE5000000 | (25 << 11) | 15)
	if g.DrawingOffsetX != 15 || g.DrawingOffsetY != 25 {
		t.Errorf("Expected Drawing Offset (15, 25), got (%d, %d)", g.DrawingOffsetX, g.DrawingOffsetY)
	}
}

func TestRGB24To16(t *testing.T) {
	// Full Red (255, 0, 0) -> R5=31 -> 0x001F
	red := gpu.RGB24To16(255, 0, 0)
	if red != 0x001F {
		t.Errorf("Expected Red 0x001F, got 0x%04X", red)
	}

	// Full Green (0, 255, 0) -> G5=31 -> 0x03E0 (31 << 5)
	green := gpu.RGB24To16(0, 255, 0)
	if green != 0x03E0 {
		t.Errorf("Expected Green 0x03E0, got 0x%04X", green)
	}

	// Full Blue (0, 0, 255) -> B5=31 -> 0x7C00 (31 << 10)
	blue := gpu.RGB24To16(0, 0, 255)
	if blue != 0x7C00 {
		t.Errorf("Expected Blue 0x7C00, got 0x%04X", blue)
	}
}

func TestGPUVisualExport(t *testing.T) {
	g := gpu.New()

	// FillRect Red
	g.WriteGP0(0x020000FF)
	g.WriteGP0((0 << 16) | 0)
	g.WriteGP0((50 << 16) | 50)

	// FillRect Green
	g.WriteGP0(0x0200FF00)
	g.WriteGP0((0 << 16) | 60)
	g.WriteGP0((50 << 16) | 50)

	if g.ReadVRAM(0, 0) != 0x001F {
		t.Errorf("Expected Red pixel 0x001F at (0,0), got 0x%04X", g.ReadVRAM(0, 0))
	}
	if g.ReadVRAM(60, 0) != 0x03E0 {
		t.Errorf("Expected Green pixel 0x03E0 at (60,0), got 0x%04X", g.ReadVRAM(60, 0))
	}
}

