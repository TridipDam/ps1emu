package cdrom

import (
	"errors"

	"os"
)

const (
	SectorSizeRAW  = 2352
	SectorSizeData = 2048
	HeaderSize     = 16
	SubheaderSize  = 8
)

var (
	ErrInvalidSector = errors.New("sector index out of bounds")
	ErrDiscNotLoaded = errors.New("no disc loaded in CD-ROM drive")
)

// Disc represents a PlayStation 1 CD-ROM disc image (.bin/.cue).
type Disc struct {
	data        []byte
	sectorCount int
}

// NewDiscFromBytes creates a new Disc instance from raw binary disc data.
func NewDiscFromBytes(data []byte) *Disc {
	sectorCount := len(data) / SectorSizeRAW
	return &Disc{
		data:        data,
		sectorCount: sectorCount,
	}
}

// LoadBINFile loads a .bin disc image file from disk.
func LoadBINFile(path string) (*Disc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return NewDiscFromBytes(data), nil
}

// SectorCount returns total number of 2352-byte sectors on disc.
func (d *Disc) SectorCount() int {
	return d.sectorCount
}

// ReadSectorRAW returns full 2352-byte raw sector at given LBA index.
func (d *Disc) ReadSectorRAW(lba int) ([]byte, error) {
	if d == nil || len(d.data) == 0 {
		return nil, ErrDiscNotLoaded
	}
	if lba < 0 || lba >= d.sectorCount {
		return nil, ErrInvalidSector
	}

	offset := lba * SectorSizeRAW
	return d.data[offset : offset+SectorSizeRAW], nil
}

// ReadSectorData returns 2048-byte user data from sector at given LBA index.
func (d *Disc) ReadSectorData(lba int) ([]byte, error) {
	raw, err := d.ReadSectorRAW(lba)
	if err != nil {
		return nil, err
	}

	// For standard PS1 Mode 2 Form 1 / Mode 1 sectors, user data starts at offset 24 (16 header + 8 subheader)
	if len(raw) >= HeaderSize+SubheaderSize+SectorSizeData {
		return raw[HeaderSize+SubheaderSize : HeaderSize+SubheaderSize+SectorSizeData], nil
	}

	return raw, nil
}

// MSFToLBA converts Minute, Second, Frame (MSF BCD/Binary) to Logical Block Address.
func MSFToLBA(m, s, f uint8) int {
	return (int(m)*60 + int(s))*75 + int(f) - 150
}

// LBAToMSF converts Logical Block Address to Minute, Second, Frame (MSF).
func LBAToMSF(lba int) (m, s, f uint8) {
	lbaAbs := lba + 150
	if lbaAbs < 0 {
		lbaAbs = 0
	}

	m = uint8(lbaAbs / (60 * 75))
	lbaAbs %= 60 * 75
	s = uint8(lbaAbs / 75)
	f = uint8(lbaAbs % 75)
	return m, s, f
}

// BCDToBin converts BCD byte to standard binary uint8.
func BCDToBin(val uint8) uint8 {
	return ((val >> 4) * 10) + (val & 0x0F)
}

// BinToBCD converts binary uint8 to BCD byte.
func BinToBCD(val uint8) uint8 {
	return ((val / 10) << 4) | (val % 10)
}
