package irq_test

import (
	"testing"

	"ps1emu/irq"
)

func TestIRQControllerInitAndReset(t *testing.T) {
	c := irq.New()
	if c.ISTAT != 0 || c.IMASK != 0 {
		t.Errorf("Expected zero initial ISTAT and IMASK, got ISTAT=0x%04X, IMASK=0x%04X", c.ISTAT, c.IMASK)
	}

	c.Raise(irq.VBlank)
	c.Write32(4, 0x7FF)
	if !c.IsActive() {
		t.Errorf("Expected active interrupt when VBlank raised and masked")
	}

	c.Reset()
	if c.ISTAT != 0 || c.IMASK != 0 || c.IsActive() {
		t.Errorf("Expected Reset to clear all registers and active status")
	}
}

func TestIRQRaiseAndAcknowledge(t *testing.T) {
	c := irq.New()

	c.Raise(irq.GPU)
	if (c.ISTAT & (1 << irq.GPU)) == 0 {
		t.Errorf("Expected GPU IRQ bit to be set in ISTAT")
	}

	c.Acknowledge(irq.GPU)
	if (c.ISTAT & (1 << irq.GPU)) != 0 {
		t.Errorf("Expected GPU IRQ bit to be cleared in ISTAT")
	}
}

func TestIRQMMIOReadWrite(t *testing.T) {
	c := irq.New()

	// Write I_MASK (offset 4)
	c.Write32(4, 0x0005) // Enable VBlank (bit 0) and CDROM (bit 2)
	if c.Read32(4) != 0x0005 {
		t.Errorf("Expected I_MASK 0x0005, got 0x%04X", c.Read32(4))
	}

	// Raise VBlank (bit 0) and GPU (bit 1)
	c.Raise(irq.VBlank)
	c.Raise(irq.GPU)

	if c.Read32(0) != 0x0003 {
		t.Errorf("Expected I_STAT 0x0003, got 0x%04X", c.Read32(0))
	}

	// Only VBlank is enabled in IMASK, so IsActive should be true
	if !c.IsActive() {
		t.Errorf("Expected IsActive to be true")
	}

	// Acknowledge VBlank via I_STAT write-0-to-clear (Write 0xFFFE)
	c.Write32(0, 0xFFFE)
	if c.Read32(0) != 0x0002 { // GPU (bit 1) remains set
		t.Errorf("Expected I_STAT 0x0002 after clearing VBlank bit, got 0x%04X", c.Read32(0))
	}

	// Since GPU (bit 1) is not in IMASK (0x0005), IsActive should now be false
	if c.IsActive() {
		t.Errorf("Expected IsActive to be false after acknowledging VBlank")
	}
}
