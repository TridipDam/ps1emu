package system

import (
	"testing"

	"ps1emu/cpu"
	"ps1emu/irq"
	"ps1emu/memory"
)

func TestSystemCPUCanExecuteThroughRealBus(t *testing.T) {
	sys := New()
	sys.Bus.Write32(0x00000000, 0x34021234)
	sys.CPU.SetPC(0x00000000)

	result := sys.CPU.StepResult()

	if result.Instruction != 0x34021234 {
		t.Fatalf("instruction = 0x%08X, want 0x34021234", result.Instruction)
	}

	if got := sys.CPU.Reg(2); got != 0x1234 {
		t.Fatalf("R2 = 0x%08X, want 0x00001234", got)
	}
}

func TestSystemBootsFromBIOSResetVector(t *testing.T) {
	bios := make([]byte, memory.BIOSSize)
	bios[0] = 0x34
	bios[1] = 0x12
	bios[2] = 0x02
	bios[3] = 0x34

	sys, err := NewWithBIOS(bios)
	if err != nil {
		t.Fatalf("NewWithBIOS returned error: %v", err)
	}

	result := sys.CPU.StepResult()

	if result.PC != cpu.ResetVector {
		t.Fatalf("result.PC = 0x%08X, want 0x%08X", result.PC, uint32(cpu.ResetVector))
	}

	if got := sys.CPU.Reg(2); got != 0x1234 {
		t.Fatalf("R2 = 0x%08X, want 0x00001234", got)
	}
}

func TestSystemInterruptTriggering(t *testing.T) {
	sys := New()
	sys.CPU.SetPC(0x00001000)

	// Enable VBlank IRQ in I_MASK (0x1F801074)
	sys.Bus.Write32(0x1F801074, 0x0001)

	// Raise VBlank IRQ in I_STAT (0x1F801070) via hardware Raise()
	sys.Bus.IRQ.Raise(irq.VBlank)

	// Enable IEc (bit 0) and IM2 (bit 10) in COP0 Status Register
	sys.CPU.Cop0[12] = 0x00000401

	// Step system
	sys.Step()

	// CPU should jump to exception vector 0x80000080
	if sys.CPU.PC != 0x80000080 {
		t.Fatalf("Expected CPU PC 0x80000080 after interrupt, got 0x%08X", sys.CPU.PC)
	}

	// Check COP0 Cause ExcCode == 0 (excInterrupt)
	excCode := (sys.CPU.Cop0[13] >> 2) & 0x1F
	if excCode != 0 {
		t.Fatalf("Expected Cause ExcCode 0 (INT), got %d", excCode)
	}
}

func TestSystemTimerInterruptIntegration(t *testing.T) {
	sys := New()
	sys.CPU.SetPC(0x00001000)

	// Configure Timer 0: Target = 1, Reset on target, Enable IRQ on match
	sys.Bus.Write16(0x1F801108, 1)      // Target = 1
	sys.Bus.Write16(0x1F801104, 0x0058) // Reset target (bit 3) + IRQ target enable (bit 4) + Repeat (bit 6)

	// Enable Timer 0 IRQ (bit 4) in I_MASK (0x1F801074)
	sys.Bus.Write32(0x1F801074, 1<<irq.Timer0)

	// Enable IEc (bit 0) and IM2 (bit 10) in COP0 Status Register
	sys.CPU.Cop0[12] = 0x00000401

	// Step system -> should step CPU instruction and tick Timer 0
	sys.Step()

	// Verify IRQ 4 pending in I_STAT
	if (sys.Bus.IRQ.ISTAT & (1 << irq.Timer0)) == 0 {
		t.Fatalf("Expected Timer 0 IRQ set in I_STAT")
	}
}

func TestSystemCDROMInterruptIntegration(t *testing.T) {
	sys := New()
	sys.CPU.SetPC(0x00001000)

	// Enable CD-ROM IRQ (bit 2) in I_MASK (0x1F801074)
	sys.Bus.Write32(0x1F801074, 1<<irq.CDROM)

	// Enable IE in CD-ROM controller (Port 2, Index 1)
	sys.Bus.Write8(0x1F801800, 1)    // Index = 1
	sys.Bus.Write8(0x1F801802, 0x1F) // IE = 0x1F

	// Send Nop command (Port 1, Index 0)
	sys.Bus.Write8(0x1F801800, 0)    // Index = 0
	sys.Bus.Write8(0x1F801801, 0x01) // Command = Nop

	// Step system for enough cycles to trigger CD-ROM command execution
	for i := 0; i < 150; i++ {
		sys.Step()
	}

	// Verify IRQ 2 (CDROM) is set in I_STAT
	if (sys.Bus.IRQ.ISTAT & (1 << irq.CDROM)) == 0 {
		t.Fatalf("Expected CD-ROM IRQ 2 set in I_STAT after Nop command execution")
	}
}
