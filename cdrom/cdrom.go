package cdrom

import (
	"ps1emu/irq"
)

const (
	CDBaseAddress = 0x1F801800
	CDBoundEnd    = 0x1F801804
)

// Interrupt codes
const (
	INTNoInt     = 0
	INTDataReady = 1 // Second response for ReadN / Data ready
	INTComplete  = 2 // Second response for commands like Seek/Init/GetID
	INTAck       = 3 // First response / Acknowledge (Stat)
	INTDataEnd   = 4 // End of data
	INTError     = 5 // Error response
)

// CD-ROM Controller structure.
type Controller struct {
	Index        uint8
	Status       uint8
	IE           uint8 // Interrupt Enable Register
	IF           uint8 // Interrupt Flag Register
	DriveStatus  uint8 // Stat byte
	Mode         uint8
	TargetLBA    int
	CurrentLBA   int
	Reading      bool
	ReadCycles   uint32
	CmdPending   bool
	PendingCmd   uint8
	CmdCycles    uint32
	SecondResp   bool
	SecondCmd    uint8
	SecondCycles uint32

	ParamFIFO [16]byte
	ParamLen  int

	RespFIFO [16]byte
	RespHead int
	RespTail int
	RespLen  int

	DataFIFO []byte
	DataPos  int

	Disc *Disc
}

// New creates a new CD-ROM Controller instance.
func New() *Controller {
	return &Controller{
		Index:       0,
		DriveStatus: 0x02, // Motor turned on by default
		Mode:        0,
		DataFIFO:    make([]byte, 0, 2352),
	}
}

// Reset clears registers and FIFOs to initial reset state.
func (c *Controller) Reset() {
	c.Index = 0
	c.IE = 0
	c.IF = 0
	c.DriveStatus = 0x02
	c.Mode = 0
	c.TargetLBA = 0
	c.CurrentLBA = 0
	c.Reading = false
	c.ReadCycles = 0
	c.CmdPending = false
	c.SecondResp = false
	c.ParamLen = 0
	c.RespHead = 0
	c.RespTail = 0
	c.RespLen = 0
	c.DataFIFO = c.DataFIFO[:0]
	c.DataPos = 0
}

// InsertDisc mounts a disc image in the CD-ROM drive.
func (c *Controller) InsertDisc(disc *Disc) {
	c.Disc = disc
	c.DriveStatus &= ^uint8(0x10) // Shell closed
}

// RemoveDisc ejects current disc image from drive.
func (c *Controller) RemoveDisc() {
	c.Disc = nil
	c.DriveStatus |= 0x10 // Shell open
}

// ReadRegister handles 8-bit MMIO reads from ports 0x1F801800 - 0x1F801803.
func (c *Controller) ReadRegister(offset uint32) uint8 {
	switch offset {
	case 0: // Port 0: Status Register
		stat := c.Index & 0x03
		if c.ParamLen == 0 {
			stat |= 0x08 // Param FIFO empty
		}
		if c.ParamLen < 16 {
			stat |= 0x10 // Param FIFO write ready
		}
		if c.RespLen > 0 {
			stat |= 0x20 // Response FIFO read ready
		}
		if c.DataPos < len(c.DataFIFO) {
			stat |= 0x40 // Data FIFO read ready
		}
		if c.CmdPending {
			stat |= 0x80 // Command busy
		}
		return stat

	case 1: // Port 1: Response FIFO Read
		return c.popResponse()

	case 2: // Port 2: Data FIFO Read
		if c.DataPos < len(c.DataFIFO) {
			val := c.DataFIFO[c.DataPos]
			c.DataPos++
			return val
		}
		return 0

	case 3: // Port 3: Interrupt Register Read (Index 0 = IF, Index 1 = IE)
		switch c.Index & 0x01 {
		case 0:
			return c.IF | 0xE0
		case 1:
			return c.IE | 0xE0
		}
		return 0xE0

	default:
		return 0
	}
}

// WriteRegister handles 8-bit MMIO writes to ports 0x1F801800 - 0x1F801803.
func (c *Controller) WriteRegister(offset uint32, val uint8, irqCtrl *irq.Controller) {
	switch offset {
	case 0: // Port 0: Index Register
		c.Index = val & 0x03

	case 1: // Port 1: Command Register
		c.executeCommand(val, irqCtrl)

	case 2: // Port 2: Parameter FIFO Write (Index 0), IE (Index 1)
		switch c.Index {
		case 0:
			if c.ParamLen < 16 {
				c.ParamFIFO[c.ParamLen] = val
				c.ParamLen++
			}
		case 1:
			c.IE = val & 0x1F
			c.checkIRQ(irqCtrl)
		}

	case 3: // Port 3: IF Write / Clear (Index 0), IE Write (Index 1)
		switch c.Index {
		case 0:
			// Write-1-to-clear interrupt flags in low 5 bits
			c.IF &= ^(val & 0x1F)
			if (val & 0x40) != 0 {
				// Reset Param FIFO
				c.ParamLen = 0
			}
			c.checkIRQ(irqCtrl)
		case 1:
			c.IF = val & 0x1F
			c.checkIRQ(irqCtrl)
		}
	}
}

// pushResponse adds a byte to the response FIFO.
func (c *Controller) pushResponse(val uint8) {
	if c.RespLen < 16 {
		c.RespFIFO[c.RespTail] = val
		c.RespTail = (c.RespTail + 1) % 16
		c.RespLen++
	}
}

// popResponse removes and returns a byte from the response FIFO.
func (c *Controller) popResponse() uint8 {
	if c.RespLen == 0 {
		return 0
	}
	val := c.RespFIFO[c.RespHead]
	c.RespHead = (c.RespHead + 1) % 16
	c.RespLen--
	return val
}

// clearResponse clears the response FIFO.
func (c *Controller) clearResponse() {
	c.RespHead = 0
	c.RespTail = 0
	c.RespLen = 0
}

// fireInterrupt sets the IF code and triggers IRQ 2 if enabled.
func (c *Controller) fireInterrupt(code uint8, irqCtrl *irq.Controller) {
	c.IF = (c.IF & 0xF8) | (code & 0x07)
	c.checkIRQ(irqCtrl)
}

// checkIRQ evaluates IF and IE flags and notifies the interrupt controller.
func (c *Controller) checkIRQ(irqCtrl *irq.Controller) {
	if irqCtrl == nil {
		return
	}
	if (c.IF & c.IE & 0x1F) != 0 {
		irqCtrl.Raise(irq.CDROM)
	} else {
		irqCtrl.Acknowledge(irq.CDROM)
	}
}

// executeCommand schedules command execution and processing.
func (c *Controller) executeCommand(cmd uint8, irqCtrl *irq.Controller) {
	c.clearResponse()
	c.CmdPending = true
	c.PendingCmd = cmd
	c.CmdCycles = 100 // Fast command execution cycles
}

// Tick advances the CD-ROM controller state machine by CPU cycles.
func (c *Controller) Tick(cycles uint32, irqCtrl *irq.Controller) {
	if c.CmdPending {
		if cycles >= c.CmdCycles {
			c.CmdPending = false
			c.processCommand(c.PendingCmd, irqCtrl)
		} else {
			c.CmdCycles -= cycles
		}
	}

	if c.SecondResp {
		if cycles >= c.SecondCycles {
			c.SecondResp = false
			c.processSecondResponse(c.SecondCmd, irqCtrl)
		} else {
			c.SecondCycles -= cycles
		}
	}

	if c.Reading {
		c.ReadCycles += cycles
		// ~33,868 CPU cycles per CD sector (75 Hz at 33.8688 MHz system clock)
		if c.ReadCycles >= 33868 {
			c.ReadCycles -= 33868
			c.readNextSector(irqCtrl)
		}
	}
}

// processCommand executes primary first-response logic for CD-ROM commands.
func (c *Controller) processCommand(cmd uint8, irqCtrl *irq.Controller) {
	c.DriveStatus &= ^uint8(0x01) // Clear error flag by default

	switch cmd {
	case 0x01: // Nop
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x02: // Setloc
		if c.ParamLen >= 3 {
			m := BCDToBin(c.ParamFIFO[0])
			s := BCDToBin(c.ParamFIFO[1])
			f := BCDToBin(c.ParamFIFO[2])
			c.TargetLBA = MSFToLBA(m, s, f)
		}
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x03: // Play
		c.DriveStatus |= 0x80 // Playing
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x06: // ReadN
		c.CurrentLBA = c.TargetLBA
		c.Reading = true
		c.DriveStatus |= 0x20 // Reading
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x09: // Pause
		c.Reading = false
		c.DriveStatus &= ^uint8(0x20 | 0x80) // Clear reading and playing flags
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)
		c.scheduleSecondResponse(cmd, 1000)

	case 0x0A: // Init
		c.Reading = false
		c.Mode = 0
		c.DriveStatus = 0x02
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)
		c.scheduleSecondResponse(cmd, 1000)

	case 0x0E: // Setmode
		if c.ParamLen >= 1 {
			c.Mode = c.ParamFIFO[0]
		}
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x15: // SeekL
		c.CurrentLBA = c.TargetLBA
		c.DriveStatus |= 0x40 // Seeking
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)
		c.scheduleSecondResponse(cmd, 2000)

	case 0x19: // Test
		subFunc := uint8(0)
		if c.ParamLen >= 1 {
			subFunc = c.ParamFIFO[0]
		}
		c.ParamLen = 0

		if subFunc == 0x20 {
			// Version information: 94 09 19 C0 (vC0)
			c.pushResponse(0x94)
			c.pushResponse(0x09)
			c.pushResponse(0x19)
			c.pushResponse(0xC0)
		} else {
			c.pushResponse(c.DriveStatus)
		}
		c.fireInterrupt(INTAck, irqCtrl)

	case 0x1A: // GetID
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTAck, irqCtrl)
		c.scheduleSecondResponse(cmd, 1000)

	default: // Unknown command -> INT5 Error
		c.DriveStatus |= 0x01 // Error
		c.ParamLen = 0
		c.pushResponse(c.DriveStatus)
		c.pushResponse(0x10) // Error code: illegal command
		c.fireInterrupt(INTError, irqCtrl)
	}
}

// scheduleSecondResponse registers a deferred second response callback.
func (c *Controller) scheduleSecondResponse(cmd uint8, delayCycles uint32) {
	c.SecondResp = true
	c.SecondCmd = cmd
	c.SecondCycles = delayCycles
}

// processSecondResponse processes delayed second response for dual-response commands.
func (c *Controller) processSecondResponse(cmd uint8, irqCtrl *irq.Controller) {
	c.clearResponse()

	switch cmd {
	case 0x09: // Pause second response
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTComplete, irqCtrl)

	case 0x0A: // Init second response
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTComplete, irqCtrl)

	case 0x15: // SeekL second response
		c.DriveStatus &= ^uint8(0x40) // Clear seeking flag
		c.pushResponse(c.DriveStatus)
		c.fireInterrupt(INTComplete, irqCtrl)

	case 0x1A: // GetID second response
		if c.Disc != nil {
			c.pushResponse(c.DriveStatus)
			c.pushResponse(0x00) // Licensed 2048 bytes Mode 2
			c.pushResponse(0x20)
			c.pushResponse(0x00)
			c.pushResponse('S')
			c.pushResponse('C')
			c.pushResponse('E')
			c.pushResponse('A')
			c.fireInterrupt(INTComplete, irqCtrl)
		} else {
			c.DriveStatus |= 0x08 // ID error / No disc
			c.pushResponse(c.DriveStatus)
			c.pushResponse(0x08) // No disc error flag
			c.pushResponse(0x40)
			c.pushResponse(0x00)
			c.pushResponse(0x00)
			c.pushResponse(0x00)
			c.pushResponse(0x00)
			c.pushResponse(0x00)
			c.fireInterrupt(INTError, irqCtrl)
		}
	}
}

// readNextSector reads sector at CurrentLBA from Disc into DataFIFO and triggers INT1.
func (c *Controller) readNextSector(irqCtrl *irq.Controller) {
	if c.Disc == nil {
		c.Reading = false
		c.DriveStatus |= 0x01
		c.clearResponse()
		c.pushResponse(c.DriveStatus)
		c.pushResponse(0x04) // Read error
		c.fireInterrupt(INTError, irqCtrl)
		return
	}

	var data []byte
	var err error

	// Mode bit 5 (0x20): 1 = Read raw 2352 bytes, 0 = Read user data 2048 bytes
	if (c.Mode & 0x20) != 0 {
		data, err = c.Disc.ReadSectorRAW(c.CurrentLBA)
	} else {
		data, err = c.Disc.ReadSectorData(c.CurrentLBA)
	}

	if err != nil {
		c.Reading = false
		c.DriveStatus |= 0x01
		c.clearResponse()
		c.pushResponse(c.DriveStatus)
		c.pushResponse(0x04)
		c.fireInterrupt(INTError, irqCtrl)
		return
	}

	// Load sector bytes into Data FIFO
	c.DataFIFO = append(c.DataFIFO[:0], data...)
	c.DataPos = 0
	c.CurrentLBA++

	// Push Stat byte and fire INT1 (DataReady)
	c.clearResponse()
	c.pushResponse(c.DriveStatus)
	c.fireInterrupt(INTDataReady, irqCtrl)
}
