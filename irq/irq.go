package irq

// IRQType defines individual PlayStation 1 hardware interrupt source bits.
type IRQType uint32

const (
	VBlank     IRQType = 0  // Vertical Blanking Interval
	GPU        IRQType = 1  // GPU Interrupt
	CDROM      IRQType = 2  // CD-ROM Controller Interrupt
	DMA        IRQType = 3  // DMA Controller Interrupt
	Timer0     IRQType = 4  // Timer 0 Counter Interrupt
	Timer1     IRQType = 5  // Timer 1 Counter Interrupt
	Timer2     IRQType = 6  // Timer 2 Counter Interrupt
	PadMemCard IRQType = 7  // Controller & Memory Card (SIO0) Interrupt
	SIO        IRQType = 8  // Serial Port SIO1 Interrupt
	SPU        IRQType = 9  // Sound Processing Unit Interrupt
	PIO        IRQType = 10 // Lightpen / Expansion Port PIO Interrupt
)

const (
	ISTATBase = 0x1F801070
	IMASKBase = 0x1F801074
)

// Controller manages PlayStation 1 hardware interrupt flags (I_STAT) and masks (I_MASK).
type Controller struct {
	ISTAT uint32
	IMASK uint32
}

// New creates a new Interrupt Controller instance with registers cleared.
func New() *Controller {
	return &Controller{
		ISTAT: 0,
		IMASK: 0,
	}
}

// Reset clears all interrupt status and mask bits.
func (c *Controller) Reset() {
	c.ISTAT = 0
	c.IMASK = 0
}

// Raise asserts the specified interrupt flag in I_STAT.
func (c *Controller) Raise(irq IRQType) {
	c.ISTAT |= (1 << irq)
}

// Acknowledge clears the specified interrupt flag in I_STAT.
func (c *Controller) Acknowledge(irq IRQType) {
	c.ISTAT &= ^(1 << irq)
}

// IsActive returns true if any enabled interrupt is currently pending ((I_STAT & I_MASK) != 0).
func (c *Controller) IsActive() bool {
	return (c.ISTAT & c.IMASK) != 0
}

// Read32 processes MMIO reads for 0x1F801070 (I_STAT) and 0x1F801074 (I_MASK).
func (c *Controller) Read32(offset uint32) uint32 {
	switch offset {
	case 0: // I_STAT (0x1F801070)
		return c.ISTAT
	case 4: // I_MASK (0x1F801074)
		return c.IMASK
	default:
		return 0
	}
}

// Write32 processes MMIO writes for 0x1F801070 (I_STAT) and 0x1F801074 (I_MASK).
func (c *Controller) Write32(offset uint32, val uint32) {
	switch offset {
	case 0: // I_STAT - Write-0-to-clear acknowledgement (I_STAT &= val)
		c.ISTAT &= val
	case 4: // I_MASK - Direct write (Masked to 11 IRQ bits)
		c.IMASK = val & 0x7FF
	}
}
