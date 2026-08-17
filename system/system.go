package system

import (
	"ps1emu/cpu"
	"ps1emu/memory"
)

type System struct {
	Bus *memory.Bus
	CPU *cpu.CPU
}

func New() *System {
	bus := memory.New()
	return &System{
		Bus: bus,
		CPU: cpu.New(bus),
	}
}

func NewWithBIOS(data []byte) (*System, error) {
	bus, err := memory.NewWithBIOS(data)
	if err != nil {
		return nil, err
	}

	return &System{
		Bus: bus,
		CPU: cpu.New(bus),
	}, nil
}

func (s *System) Step() uint32 {
	s.syncInterrupts()
	cycles := s.CPU.Step()
	s.Bus.Timers.Tick(cycles, s.Bus.IRQ)
	s.Bus.CDROM.Tick(cycles, s.Bus.IRQ)
	return cycles
}

func (s *System) syncInterrupts() {
	if s.Bus.IRQ.IsActive() {
		s.CPU.Cop0[13] |= (1 << 10) // Set Cause IP2 (bit 10)
	} else {
		s.CPU.Cop0[13] &= ^(uint32(1) << 10) // Clear Cause IP2
	}
}
