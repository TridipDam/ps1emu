package timers

import (
	"ps1emu/irq"
)

const (
	TimersBaseAddress = 0x1F801100
	TimersBoundEnd    = 0x1F801130
)

// Timers manages all 3 PlayStation 1 hardware root counters.
type Timers struct {
	Timer0 *Timer
	Timer1 *Timer
	Timer2 *Timer
}

// New creates a new Timers subsystem container.
func New() *Timers {
	return &Timers{
		Timer0: NewTimer(0, irq.Timer0),
		Timer1: NewTimer(1, irq.Timer1),
		Timer2: NewTimer(2, irq.Timer2),
	}
}

// Reset resets all 3 timers to initial state.
func (t *Timers) Reset() {
	t.Timer0.Reset()
	t.Timer1.Reset()
	t.Timer2.Reset()
}

// GetTimer returns the Timer pointer for timer index 0, 1, or 2.
func (t *Timers) GetTimer(id int) *Timer {
	switch id {
	case 0:
		return t.Timer0
	case 1:
		return t.Timer1
	case 2:
		return t.Timer2
	default:
		return nil
	}
}

// Read16 processes 16-bit MMIO reads for timer registers relative to 0x1F801100.
func (t *Timers) Read16(offset uint32) uint16 {
	if offset >= 0x30 {
		return 0
	}

	timerIdx := offset / 0x10
	regOffset := offset % 0x10

	if timerIdx < 3 {
		timer := t.GetTimer(int(timerIdx))
		return timer.Read16(regOffset)
	}

	return 0
}

// Read32 processes 32-bit MMIO reads for timer registers relative to 0x1F801100.
func (t *Timers) Read32(offset uint32) uint32 {
	return uint32(t.Read16(offset))
}

// Write16 processes 16-bit MMIO writes for timer registers relative to 0x1F801100.
func (t *Timers) Write16(offset uint32, val uint16) {
	if offset >= 0x30 {
		return
	}

	timerIdx := offset / 0x10
	regOffset := offset % 0x10

	if timerIdx < 3 {
		timer := t.GetTimer(int(timerIdx))
		timer.Write16(regOffset, val)
	}
}

// Write32 processes 32-bit MMIO writes for timer registers relative to 0x1F801100.
func (t *Timers) Write32(offset uint32, val uint32) {
	t.Write16(offset, uint16(val))
}

// Tick steps all 3 timers by the specified CPU cycles.
func (t *Timers) Tick(cycles uint32, irqCtrl *irq.Controller) {
	t.Timer0.Tick(cycles, irqCtrl)
	t.Timer1.Tick(cycles, irqCtrl)
	t.Timer2.Tick(cycles, irqCtrl)
}
