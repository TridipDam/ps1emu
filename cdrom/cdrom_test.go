package cdrom_test

import (
	"testing"

	"ps1emu/cdrom"
	"ps1emu/irq"
	"ps1emu/memory"
)

func createTestDisc(sectorCount int) *cdrom.Disc {
	data := make([]byte, sectorCount*cdrom.SectorSizeRAW)
	for i := 0; i < sectorCount; i++ {
		offset := i * cdrom.SectorSizeRAW
		// Write dummy sync header
		copy(data[offset:offset+12], []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00})
		// Write sector marker in user data space
		data[offset+24] = byte(i & 0xFF)
		data[offset+25] = byte((i >> 8) & 0xFF)
	}
	return cdrom.NewDiscFromBytes(data)
}

func TestMSFLBAConversion(t *testing.T) {
	// Test 00:02:00 -> LBA 0 (150 frames offset)
	m, s, f := uint8(0), uint8(2), uint8(0)
	lba := cdrom.MSFToLBA(m, s, f)
	if lba != 0 {
		t.Errorf("MSFToLBA(00:02:00) = %d, want 0", lba)
	}

	resM, resS, resF := cdrom.LBAToMSF(lba)
	if resM != m || resS != s || resF != f {
		t.Errorf("LBAToMSF(0) = %02d:%02d:%02d, want %02d:%02d:%02d", resM, resS, resF, m, s, f)
	}
}

func TestDiscSectorReading(t *testing.T) {
	disc := createTestDisc(10)
	if disc.SectorCount() != 10 {
		t.Fatalf("SectorCount() = %d, want 10", disc.SectorCount())
	}

	raw, err := disc.ReadSectorRAW(2)
	if err != nil {
		t.Fatalf("ReadSectorRAW(2) returned error: %v", err)
	}
	if len(raw) != cdrom.SectorSizeRAW {
		t.Fatalf("raw sector length = %d, want %d", len(raw), cdrom.SectorSizeRAW)
	}

	data, err := disc.ReadSectorData(2)
	if err != nil {
		t.Fatalf("ReadSectorData(2) returned error: %v", err)
	}
	if len(data) != cdrom.SectorSizeData {
		t.Fatalf("user data sector length = %d, want %d", len(data), cdrom.SectorSizeData)
	}
	if data[0] != 2 || data[1] != 0 {
		t.Errorf("Sector 2 data marker = 0x%02X%02X, want 0x0002", data[1], data[0])
	}
}

func TestCDROMMMIOAndNop(t *testing.T) {
	irqCtrl := irq.New()
	ctrl := cdrom.New()

	// Enable CDROM IRQ (bit 2) in IE (Port 2, Index 1)
	ctrl.WriteRegister(0, 1, irqCtrl)  // Set Index = 1
	ctrl.WriteRegister(2, 0x1F, irqCtrl) // IE = 0x1F

	// Switch to Index 0 and execute Nop command (0x01)
	ctrl.WriteRegister(0, 0, irqCtrl)
	ctrl.WriteRegister(1, 0x01, irqCtrl) // Send Nop

	// Tick controller
	ctrl.Tick(150, irqCtrl)

	// Status should show response FIFO has bytes
	stat := ctrl.ReadRegister(0)
	if (stat & 0x20) == 0 {
		t.Fatalf("expected status bit 5 (Response FIFO ready), got 0x%02X", stat)
	}

	// Read response byte
	resp := ctrl.ReadRegister(1)
	if resp != 0x02 { // Motor on
		t.Errorf("expected Nop response Stat 0x02, got 0x%02X", resp)
	}

	// Verify IRQ 2 raised
	if (irqCtrl.ISTAT & (1 << irq.CDROM)) == 0 {
		t.Errorf("expected IRQ 2 (CDROM) to be raised after Nop command")
	}
}

func TestCDROMSetlocAndTestVersion(t *testing.T) {
	irqCtrl := irq.New()
	ctrl := cdrom.New()

	// Write MSF parameters: 00:02:15 (BCD)
	ctrl.WriteRegister(0, 0, irqCtrl) // Index 0
	ctrl.WriteRegister(2, 0x00, irqCtrl) // Minute BCD
	ctrl.WriteRegister(2, 0x02, irqCtrl) // Second BCD
	ctrl.WriteRegister(2, 0x15, irqCtrl) // Frame BCD

	// Execute Setloc (0x02)
	ctrl.WriteRegister(1, 0x02, irqCtrl)
	ctrl.Tick(150, irqCtrl)

	// Check TargetLBA calculated correctly
	// 00:02:15 BCD -> 0 M, 2 S, 15 F -> LBA = (0*60 + 2)*75 + 15 - 150 = 165 - 150 = 15
	if ctrl.TargetLBA != 15 {
		t.Errorf("expected TargetLBA = 15, got %d", ctrl.TargetLBA)
	}

	// Execute Test 0x20 (Version query)
	ctrl.WriteRegister(2, 0x20, irqCtrl) // Sub-function 0x20
	ctrl.WriteRegister(1, 0x19, irqCtrl) // Test command
	ctrl.Tick(150, irqCtrl)

	// Read 4-byte version response
	v1 := ctrl.ReadRegister(1)
	v2 := ctrl.ReadRegister(1)
	v3 := ctrl.ReadRegister(1)
	v4 := ctrl.ReadRegister(1)

	if v1 != 0x94 || v2 != 0x09 || v3 != 0x19 || v4 != 0xC0 {
		t.Errorf("expected version 94 09 19 C0, got %02X %02X %02X %02X", v1, v2, v3, v4)
	}
}

func TestCDROMGetIDDualResponse(t *testing.T) {
	irqCtrl := irq.New()
	ctrl := cdrom.New()
	disc := createTestDisc(5)
	ctrl.InsertDisc(disc)

	// Enable IRQ
	ctrl.WriteRegister(0, 1, irqCtrl)
	ctrl.WriteRegister(3, 0x1F, irqCtrl)

	// Execute GetID (0x1A)
	ctrl.WriteRegister(0, 0, irqCtrl)
	ctrl.WriteRegister(1, 0x1A, irqCtrl)

	// First response (ACK / INT3)
	ctrl.Tick(150, irqCtrl)
	if ctrl.ReadRegister(1) != 0x02 { // Stat
		t.Errorf("expected 1st response Stat 0x02")
	}

	// Second response (Complete / INT2 + ID payload)
	ctrl.Tick(1000, irqCtrl)

	// Read ID response bytes
	statByte := ctrl.ReadRegister(1)
	flags := ctrl.ReadRegister(1)
	mode := ctrl.ReadRegister(1)
	file := ctrl.ReadRegister(1)
	s := ctrl.ReadRegister(1)
	c := ctrl.ReadRegister(1)
	e := ctrl.ReadRegister(1)
	a := ctrl.ReadRegister(1)

	if statByte != 0x02 || flags != 0x00 || mode != 0x20 || file != 0x00 || s != 'S' || c != 'C' || e != 'E' || a != 'A' {
		t.Errorf("expected SCEA ID response, got stat=%02X flags=%02X mode=%02X file=%02X %c%c%c%c",
			statByte, flags, mode, file, s, c, e, a)
	}
}

func TestCDROMReadNSectorData(t *testing.T) {
	irqCtrl := irq.New()
	ctrl := cdrom.New()
	disc := createTestDisc(5)
	ctrl.InsertDisc(disc)

	// Set target location MSF 00:02:00 -> LBA 0
	ctrl.WriteRegister(0, 0, irqCtrl)
	ctrl.WriteRegister(2, 0x00, irqCtrl)
	ctrl.WriteRegister(2, 0x02, irqCtrl)
	ctrl.WriteRegister(2, 0x00, irqCtrl)
	ctrl.WriteRegister(1, 0x02, irqCtrl) // Setloc
	ctrl.Tick(150, irqCtrl)

	// Start ReadN (0x06)
	ctrl.WriteRegister(1, 0x06, irqCtrl)
	ctrl.Tick(150, irqCtrl) // 1st response (ACK)

	// Tick ~34,000 cycles to trigger 1st sector read
	ctrl.Tick(34000, irqCtrl)

	// Status bit 6 should indicate Data FIFO read ready
	stat := ctrl.ReadRegister(0)
	if (stat & 0x40) == 0 {
		t.Fatalf("expected Data FIFO ready bit (bit 6), got status 0x%02X", stat)
	}

	// Read first 2 bytes from Data FIFO (Port 2)
	b0 := ctrl.ReadRegister(2)
	b1 := ctrl.ReadRegister(2)

	if b0 != 0 || b1 != 0 {
		t.Errorf("expected sector 0 marker 0x0000, got 0x%02X%02X", b1, b0)
	}
}

func TestMemoryBusCDROMIntegration(t *testing.T) {
	bus := memory.New()

	// Enable IE (Port 2, Index 1)
	bus.Write8(0x1F801800, 1) // Index 1
	bus.Write8(0x1F801802, 0x1F) // IE = 0x1F

	// Execute Nop (Port 1, Index 0)
	bus.Write8(0x1F801800, 0)
	bus.Write8(0x1F801801, 0x01)

	// Tick CD-ROM
	bus.CDROM.Tick(200, bus.IRQ)

	// Read response Stat from Port 1
	resp := bus.Read8(0x1F801801)
	if resp != 0x02 {
		t.Errorf("expected bus Read8 response 0x02, got 0x%02X", resp)
	}

	// IRQ 2 pending in bus IRQ controller
	if (bus.IRQ.ISTAT & (1 << irq.CDROM)) == 0 {
		t.Errorf("expected IRQ 2 in bus IRQ controller")
	}
}
