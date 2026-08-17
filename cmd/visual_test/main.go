package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"ps1emu/gpu"
)

func main() {
	fmt.Println("==================================================")
	fmt.Println("   ps1emu - GPU Visual Rendering Verification")
	fmt.Println("==================================================")

	g := gpu.New()

	// 1. Fill background with dark navy blue (R=20, G=24, B=40)
	g.WriteGP0(0x02181814) // FillRect RGB(20, 24, 40)
	g.WriteGP0((0 << 16) | 0) // (0, 0)
	g.WriteGP0((512 << 16) | 1024) // 1024x512

	// 2. Draw colored rectangular blocks (FillRect commands)
	colors := []struct {
		r, g, b uint8
		x, y    uint32
		w, h    uint32
		label   string
	}{
		{255, 60, 60, 40, 40, 140, 100, "Red Block"},
		{60, 255, 60, 200, 40, 140, 100, "Green Block"},
		{60, 120, 255, 360, 40, 140, 100, "Blue Block"},
		{255, 220, 40, 40, 160, 140, 100, "Yellow Block"},
		{255, 60, 255, 200, 160, 140, 100, "Magenta Block"},
		{40, 255, 255, 360, 160, 140, 100, "Cyan Block"},
	}

	for _, c := range colors {
		cmd := uint32(0x02000000) | (uint32(c.b) << 16) | (uint32(c.g) << 8) | uint32(c.r)
		g.WriteGP0(cmd)
		g.WriteGP0((c.y << 16) | c.x)
		g.WriteGP0((c.h << 16) | c.w)
	}

	// 3. Perform CPU-to-VRAM Transfer (0xA0) to draw a 64x64 colorful checkerboard texture
	texX, texY := uint32(520), uint32(40)
	texW, texH := uint32(64), uint32(64)
	g.WriteGP0(0xA0000000)
	g.WriteGP0((texY << 16) | texX)
	g.WriteGP0((texH << 16) | texW)

	// Stream 64x64 = 4096 pixels (2048 uint32 words)
	for y := uint32(0); y < texH; y++ {
		for x := uint32(0); x < texW; x += 2 {
			// Pixel 1
			var p1 uint16
			if ((x / 8) + (y / 8)) % 2 == 0 {
				p1 = gpu.RGB24To16(255, 255, 255) // White
			} else {
				p1 = gpu.RGB24To16(255, 128, 0)   // Orange
			}

			// Pixel 2
			var p2 uint16
			if (((x + 1) / 8) + (y / 8)) % 2 == 0 {
				p2 = gpu.RGB24To16(255, 255, 255)
			} else {
				p2 = gpu.RGB24To16(255, 128, 0)
			}

			word := uint32(p1) | (uint32(p2) << 16)
			g.WriteGP0(word)
		}
	}

	// 4. Perform CPU-to-VRAM Gradient Bar Transfer (128x32)
	gradX, gradY := uint32(520), uint32(120)
	gradW, gradH := uint32(128), uint32(32)
	g.WriteGP0(0xA0000000)
	g.WriteGP0((gradY << 16) | gradX)
	g.WriteGP0((gradH << 16) | gradW)

	for y := uint32(0); y < gradH; y++ {
		for x := uint32(0); x < gradW; x += 2 {
			r1 := uint8((x * 255) / gradW)
			g1 := uint8((y * 255) / gradH)
			b1 := uint8(200)

			r2 := uint8(((x + 1) * 255) / gradW)
			g2 := uint8((y * 255) / gradH)
			b2 := uint8(200)

			p1 := gpu.RGB24To16(r1, g1, b1)
			p2 := gpu.RGB24To16(r2, g2, b2)

			word := uint32(p1) | (uint32(p2) << 16)
			g.WriteGP0(word)
		}
	}

	// Save VRAM render to PNG image file
	outputPath := "gpu_vram_output.png"
	err := saveVRAMToPNG(g, outputPath, 680, 300)
	if err != nil {
		fmt.Printf("Error saving PNG: %v\n", err)
		os.Exit(1)
	}

	absPath, _ := filepath.Abs(outputPath)
	fmt.Printf("\n[SUCCESS] Rendered GPU VRAM output to image file:\n  -> %s\n\n", absPath)

	// Print ASCII Preview of display area in console
	fmt.Println("Console Visual ASCII Preview (64x20 resolution cut of VRAM):")
	fmt.Println("+" + string(make([]byte, 64, 64)) + "+")
	for y := uint32(0); y < 200; y += 10 {
		fmt.Print("|")
		for x := uint32(0); x < 640; x += 10 {
			pixel := g.ReadVRAM(x, y)
			r5 := (pixel & 0x1F)
			g5 := (pixel >> 5) & 0x1F
			b5 := (pixel >> 10) & 0x1F

			char := " "
			if r5 > 20 && g5 < 10 && b5 < 10 {
				char = "R"
			} else if g5 > 20 && r5 < 10 && b5 < 10 {
				char = "G"
			} else if b5 > 20 && r5 < 10 && g5 < 10 {
				char = "B"
			} else if r5 > 20 && g5 > 20 && b5 < 10 {
				char = "Y"
			} else if r5 > 20 && b5 > 20 && g5 < 10 {
				char = "M"
			} else if g5 > 20 && b5 > 20 && r5 < 10 {
				char = "C"
			} else if r5 > 20 && g5 > 15 {
				char = "#"
			} else if r5 > 10 || g5 > 10 || b5 > 10 {
				char = "."
			}
			fmt.Print(char)
		}
		fmt.Println("|")
	}
	fmt.Println("+" + string(make([]byte, 64, 64)) + "+")
	fmt.Println("\nLegend: [R]=Red [G]=Green [B]=Blue [Y]=Yellow [M]=Magenta [C]=Cyan [#]=Texture/Gradient [.]=Background")
}

func saveVRAMToPNG(g *gpu.GPU, filename string, width, height int) error {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := g.ReadVRAM(uint32(x), uint32(y))
			r5 := (pixel & 0x1F)
			g5 := (pixel >> 5) & 0x1F
			b5 := (pixel >> 10) & 0x1F

			r := uint8((uint32(r5) * 255) / 31)
			gColor := uint8((uint32(g5) * 255) / 31)
			b := uint8((uint32(b5) * 255) / 31)

			img.Set(x, y, color.RGBA{R: r, G: gColor, B: b, A: 255})
		}
	}

	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	return png.Encode(f, img)
}
