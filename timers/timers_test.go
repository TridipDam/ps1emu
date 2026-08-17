package timers_test

import (
	"testing"

	"ps1emu/irq"
	"ps1emu/memory"
	"ps1emu/timers"
)

func TestTimerReset(t *testing.T) {
	tmr := timers.New()
	tmr.Timer0.Value = 100
	tmr.Timer0.Target = 500
	tmr.Reset()

	if tmr.Timer0.Value != 0 {
		t.Errorf("expected Timer0 value 0 after reset, got %d", tmr.Timer0.Value)
	}
	if tmr.Timer0.Target != 0 {
		t.Errorf("expected Timer0 target 0 after reset, got %d", tmr.Timer0.Target)
	}
	if (tmr.Timer0.Mode & timers.ModeIRQState) == 0 {
		t.Errorf("expected ModeIRQState bit 10 to be set after reset")
	}
}

func TestTimerMMIOReadWrite(t *testing.T) {
	bus := memory.New()

	// Write Timer 0 target (0x1F801108) via 32-bit MMIO
	bus.Write32(0x1F801108, 0x1234)
	if val := bus.Read32(0x1F801108); val != 0x1234 {
		t.Errorf("expected Timer 0 target 0x1234, got 0x%X", val)
	}

	// Write Timer 1 counter value (0x1F801110) via 16-bit MMIO
	bus.Write16(0x1F801110, 0x5678)
	if val := bus.Read16(0x1F801110); val != 0x5678 {
		t.Errorf("expected Timer 1 counter 0x5678, got 0x%X", val)
	}

	// Write Timer 2 mode (0x1F801124) via 16-bit MMIO
	bus.Write16(0x1F801124, 0x0018) // Target reset mode + Target IRQ enable
	mode := bus.Read16(0x1F801124)
	if (mode & 0x0018) != 0x0018 {
		t.Errorf("expected mode bits 0x0018, got 0x%X", mode)
	}
}

func TestTimerTargetMatchAndIRQ(t *testing.T) {
	irqCtrl := irq.New()
	tmr := timers.New()

	// Configure Timer 0: Target = 10, Reset on target, Enable IRQ on Target match, Repeat IRQ
	tmr.Write16(0x08, 10) // Timer 0 Target (offset 0x08 relative to base 0x1F801100)
	// Mode: Reset target (bit 3) + IRQ target enable (bit 4) + IRQ repeat (bit 6)
	tmr.Write16(0x04, timers.ModeResetTarget|timers.ModeIRQTargetEnable|timers.ModeIRQRepeat)

	// Tick 10 cycles
	tmr.Tick(10, irqCtrl)

	// Check IRQ 4 (Timer 0) raised
	if (irqCtrl.ISTAT & (1 << irq.Timer0)) == 0 {
		t.Errorf("expected IRQ 4 (Timer0) to be raised after target match")
	}

	// Check Target reached flag (bit 11) is set
	mode := tmr.Timer0.Mode
	if (mode & timers.ModeTargetReached) == 0 {
		t.Errorf("expected Target Reached flag (bit 11) to be set")
	}

	// Counter should reset to 0 after hitting target
	if tmr.Timer0.Value != 0 {
		t.Errorf("expected counter value to reset to 0 on target match, got %d", tmr.Timer0.Value)
	}

	// Reading mode register should clear target flag
	readMode := tmr.Read16(0x04)
	if (readMode & timers.ModeTargetReached) == 0 {
		t.Errorf("expected mode read to return TargetReached flag")
	}
	if (tmr.Timer0.Mode & timers.ModeTargetReached) != 0 {
		t.Errorf("expected TargetReached flag to be cleared after mode read")
	}
}

func TestTimerOverflowAndIRQ(t *testing.T) {
	irqCtrl := irq.New()
	tmr := timers.New()

	// Configure Timer 1: Set Mode first (which resets counter to 0), then set counter to 0xFFFE
	tmr.Write16(0x14, timers.ModeIRQOverflowEnable|timers.ModeIRQRepeat)
	tmr.Write16(0x10, 0xFFFE) // Timer 1 counter

	// Tick 2 cycles to wrap 0xFFFF -> 0
	tmr.Tick(2, irqCtrl)

	// Check IRQ 5 (Timer 1) raised
	if (irqCtrl.ISTAT & (1 << irq.Timer1)) == 0 {
		t.Errorf("expected IRQ 5 (Timer1) to be raised after overflow")
	}

	// Check Overflow reached flag (bit 12) set
	if (tmr.Timer1.Mode & timers.ModeOverflowReached) == 0 {
		t.Errorf("expected Overflow Reached flag (bit 12) to be set")
	}

	if tmr.Timer1.Value != 0 {
		t.Errorf("expected counter value 0 after overflow wrap, got %d", tmr.Timer1.Value)
	}
}

func TestTimer2PrescalerClock(t *testing.T) {
	irqCtrl := irq.New()
	tmr := timers.New()

	// Configure Timer 2 clock source to System Clock / 8 (bits 8-9 = 2)
	tmr.Write16(0x24, 2<<timers.ModeClockSourceShift)

	// Tick 8 CPU cycles -> should advance counter by 1
	tmr.Tick(8, irqCtrl)

	if tmr.Timer2.Value != 1 {
		t.Errorf("expected Timer 2 value 1 after 8 cycles with /8 clock divider, got %d", tmr.Timer2.Value)
	}
}
