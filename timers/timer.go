package timers

import (
	"ps1emu/irq"
)

const (
	// Mode bitmasks
	ModeSyncEnable        = 1 << 0
	ModeSyncModeShift     = 1
	ModeSyncModeMask      = 0x3 << ModeSyncModeShift
	ModeResetTarget       = 1 << 3
	ModeIRQTargetEnable   = 1 << 4
	ModeIRQOverflowEnable = 1 << 5
	ModeIRQRepeat         = 1 << 6
	ModeIRQToggle         = 1 << 7
	ModeClockSourceShift  = 8
	ModeClockSourceMask   = 0x3 << ModeClockSourceShift
	ModeIRQState          = 1 << 10 // 1 = Inactive (No IRQ), 0 = Active (IRQ Pending)
	ModeTargetReached     = 1 << 11 // 1 = Reached target (Cleared on Mode read)
	ModeOverflowReached   = 1 << 12 // 1 = Reached 0xFFFF (Cleared on Mode read)
)

// Timer represents one of the 3 PS1 hardware root counters.
type Timer struct {
	ID        int
	Value     uint16
	Mode      uint16
	Target    uint16
	IRQLine   irq.IRQType
	prescaler uint32
}

// NewTimer initializes a hardware timer counter with its corresponding IRQ line.
func NewTimer(id int, irqLine irq.IRQType) *Timer {
	return &Timer{
		ID:        id,
		Value:     0,
		Mode:      ModeIRQState, // Bit 10 set to 1 by default (inactive)
		Target:    0,
		IRQLine:   irqLine,
		prescaler: 0,
	}
}

// Reset restores initial reset state.
func (t *Timer) Reset() {
	t.Value = 0
	t.Mode = ModeIRQState
	t.Target = 0
	t.prescaler = 0
}

// Read16 returns register values for Counter (0x0), Mode (0x4), or Target (0x8).
func (t *Timer) Read16(regOffset uint32) uint16 {
	switch regOffset {
	case 0x0: // Current Counter Value
		return t.Value
	case 0x4: // Mode Register
		modeVal := t.Mode
		// Reading mode register clears Target (bit 11) and Overflow (bit 12) flags
		t.Mode &= ^uint16(ModeTargetReached | ModeOverflowReached)
		return modeVal
	case 0x8: // Target Register
		return t.Target
	default:
		return 0
	}
}

// Write16 sets register values for Counter (0x0), Mode (0x4), or Target (0x8).
func (t *Timer) Write16(regOffset uint32, val uint16) {
	switch regOffset {
	case 0x0: // Counter Value
		t.Value = val
		t.prescaler = 0
	case 0x4: // Mode Register
		// Writing to mode register resets counter value to 0, resets IRQState to 1 (inactive),
		// and clears flags.
		t.Value = 0
		t.prescaler = 0
		t.Mode = (val & 0x03FF) | ModeIRQState
	case 0x8: // Target Value
		t.Target = val
	}
}

// Tick advances the timer state by the specified number of CPU cycles.
func (t *Timer) Tick(cycles uint32, irqCtrl *irq.Controller) {
	ticks := t.calculateTicks(cycles)
	if ticks == 0 {
		return
	}

	for i := uint32(0); i < ticks; i++ {
		t.stepOne(irqCtrl)
	}
}

// calculateTicks determines how many counter steps occur given CPU cycles and clock source.
func (t *Timer) calculateTicks(cycles uint32) uint32 {
	clockSrc := (t.Mode >> ModeClockSourceShift) & 0x3

	switch t.ID {
	case 0:
		// Timer 0: Dot Clock (source 1 or 3) vs System Clock (0 or 2)
		if clockSrc == 1 || clockSrc == 3 {
			// Dot clock approximation (e.g. 11/7 CPU cycles per dot in NTSC)
			t.prescaler += cycles * 7
			ticks := t.prescaler / 11
			t.prescaler %= 11
			return ticks
		}
		return cycles

	case 1:
		// Timer 1: HBlank (source 1 or 3) vs System Clock (0 or 2)
		if clockSrc == 1 || clockSrc == 3 {
			// HBlank clock approximation (e.g. ~3413 CPU cycles per HBlank)
			t.prescaler += cycles
			ticks := t.prescaler / 3413
			t.prescaler %= 3413
			return ticks
		}
		return cycles

	case 2:
		// Timer 2: System Clock / 8 (source 2 or 3) vs System Clock (0 or 1)
		if clockSrc == 2 || clockSrc == 3 {
			t.prescaler += cycles
			ticks := t.prescaler / 8
			t.prescaler %= 8
			return ticks
		}
		return cycles

	default:
		return cycles
	}
}

// stepOne advances the counter by 1 tick and evaluates target/overflow matches and IRQ firing.
func (t *Timer) stepOne(irqCtrl *irq.Controller) {
	t.Value++

	resetOnTarget := (t.Mode & ModeResetTarget) != 0
	targetHit := t.Value == t.Target
	overflowHit := t.Value == 0 // Wrapped around 0xFFFF to 0

	if targetHit {
		t.Mode |= ModeTargetReached
		if resetOnTarget {
			t.Value = 0
		}
		if (t.Mode & ModeIRQTargetEnable) != 0 {
			t.raiseIRQ(irqCtrl)
		}
	}

	if overflowHit {
		t.Mode |= ModeOverflowReached
		if !resetOnTarget {
			// Wrapped to 0
		}
		if (t.Mode & ModeIRQOverflowEnable) != 0 {
			t.raiseIRQ(irqCtrl)
		}
	}
}

// raiseIRQ handles interrupt assertion logic based on repeat and toggle settings.
func (t *Timer) raiseIRQ(irqCtrl *irq.Controller) {
	repeat := (t.Mode & ModeIRQRepeat) != 0
	toggle := (t.Mode & ModeIRQToggle) != 0

	// If one-shot mode (repeat == 0) and IRQ was already asserted (bit 10 == 0), don't fire again
	if !repeat && (t.Mode&ModeIRQState) == 0 {
		return
	}

	if toggle {
		// Toggle bit 10 (IRQ State)
		t.Mode ^= ModeIRQState
	} else {
		// Set bit 10 to 0 (Active IRQ pending)
		t.Mode &= ^uint16(ModeIRQState)
	}

	// Trigger interrupt on IRQ controller
	if irqCtrl != nil {
		irqCtrl.Raise(t.IRQLine)
	}
}
