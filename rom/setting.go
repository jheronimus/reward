package rom

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// Flag constants from Award 4.51 bsetup.inc
const (
	FlagCTRvs       uint16 = 0x0001
	FlagCTRis       uint16 = 0x0002
	FlagShowOnly    uint16 = 0x0004
	FlagItemDisable uint16 = 0x0008
	FlagSpecialPrg  uint16 = 0x0010
	FlagPMItem      uint16 = 0x0020
	FlagNoDefault   uint16 = 0x0040
	FlagNoModbin    uint16 = 0x0080
)

// DeviceType distinguishes hardware device backing for a setting.
type DeviceType string

const (
	DeviceCMOS DeviceType = "CMOS"
	DeviceNB   DeviceType = "NB"
	DeviceSB   DeviceType = "SB"
)

// RawMenuItem represents the raw 25-byte Award 4.5x bsetup.inc record in the system BIOS binary.
type RawMenuItem struct {
	Offset       int    // Byte offset within decompressed system BIOS or _ITEM.BIN
	ItemStat     uint16 // Offset 0x00: visibility and behavior flags
	ItemNamePtr  uint16 // Offset 0x02: relative pointer to prompt string
	CtReg        uint16 // Offset 0x04: PCI config register raw index (0xFFFF if CMOS)
	CtRegMask    uint16 // Offset 0x06: PCI register bitmask
	CmosLoc      byte   // Offset 0x08: CMOS NVRAM byte address
	CmosMask     uint16 // Offset 0x09: CMOS bitmask
	ItemValPtr   uint16 // Offset 0x0B: relative pointer to choices string table
	ItemMin      uint16 // Offset 0x0D: minimum choice value
	ItemMax      uint16 // Offset 0x0F: maximum choice value
	X            byte   // Offset 0x11: screen column
	Y            byte   // Offset 0x12: screen row
	RomDefault   uint16 // Offset 0x13: Fail-Safe default value
	SetupDefault uint16 // Offset 0x15: Optimal default value
	HelpOffset   uint16 // Offset 0x17: Help text pointer
}

// DecodeRawMenuItem parses a 25-byte Award 4.5x setup record from data at offset.
func DecodeRawMenuItem(data []byte, offset int) (*RawMenuItem, error) {
	if offset < 0 || offset+StructSize > len(data) {
		return nil, fmt.Errorf("offset %d out of bounds for %d-byte record", offset, StructSize)
	}
	chunk := data[offset : offset+StructSize]
	return &RawMenuItem{
		Offset:       offset,
		ItemStat:     binary.LittleEndian.Uint16(chunk[0:2]),
		ItemNamePtr:  binary.LittleEndian.Uint16(chunk[2:4]),
		CtReg:        binary.LittleEndian.Uint16(chunk[4:6]),
		CtRegMask:    binary.LittleEndian.Uint16(chunk[6:8]),
		CmosLoc:      chunk[8],
		CmosMask:     binary.LittleEndian.Uint16(chunk[9:11]),
		ItemValPtr:   binary.LittleEndian.Uint16(chunk[11:13]),
		ItemMin:      binary.LittleEndian.Uint16(chunk[13:15]),
		ItemMax:      binary.LittleEndian.Uint16(chunk[15:17]),
		X:            chunk[17],
		Y:            chunk[18],
		RomDefault:   binary.LittleEndian.Uint16(chunk[19:21]),
		SetupDefault: binary.LittleEndian.Uint16(chunk[21:23]),
		HelpOffset:   binary.LittleEndian.Uint16(chunk[23:25]),
	}, nil
}

// Encode writes modified fields back into data buffer at r.Offset.
func (r *RawMenuItem) Encode(data []byte) {
	if r.Offset < 0 || r.Offset+StructSize > len(data) {
		return
	}
	binary.LittleEndian.PutUint16(data[r.Offset:r.Offset+2], r.ItemStat)
	data[r.Offset+17] = r.X
	data[r.Offset+18] = r.Y
	binary.LittleEndian.PutUint16(data[r.Offset+19:r.Offset+21], r.RomDefault)
	binary.LittleEndian.PutUint16(data[r.Offset+21:r.Offset+23], r.SetupDefault)
}

// Setting represents an Award BIOS setup item or configurable setting.
type Setting struct {
	Name         string     // Clean display name
	Device       DeviceType // Hardware target: CMOS, NB, SB
	Reg          byte       // PCI config register offset (0x00..0xFF) for NB/SB
	Mask         uint16     // PCI bitmask or CMOS mask
	StartBit     byte       // Lowest bit index (0..7)
	EndBit       byte       // Highest bit index (0..7)
	Choices      []string   // Symbolic choice strings
	ChoiceValues []uint16   // Hardware/register values corresponding to Choices
	ItemMin      uint16     // Numerical range min
	ItemMax      uint16     // Numerical range max
	RomDefault   uint16     // Fail-Safe default
	SetupDefault uint16     // Optimal default
	ItemStat     uint16     // Award visibility & behavior flags
	X            byte       // Setup screen column
	Y            byte       // Setup screen row
	MenuName     string     // Parent menu title
	NBName       string     // Northbridge chip model
	SBName       string     // Southbridge chip model
	Prompt       string     // Raw prompt string

	// Hardware register locations
	CmosLoc  byte   // CMOS byte index
	CmosMask uint16 // CMOS bitmask

	// Underlying raw binary record for writeback
	Raw *RawMenuItem

	// Compatibility fields for unit tests constructed without Raw
	Offset      int
	ItemNamePtr uint16
	ItemValPtr  uint16
	HelpOffset  uint16
	CtReg       uint16
	CtRegMask   uint16
}

// BitRangeString returns formatted bit notation like "[7:6]" or "[1]".
func (s *Setting) BitRangeString() string {
	if s.Mask == 0 || s.Mask == 0xFFFF {
		return ""
	}
	if s.StartBit == s.EndBit {
		return fmt.Sprintf("[%d]", s.StartBit)
	}
	return fmt.Sprintf("[%d:%d]", s.EndBit, s.StartBit)
}

// ShortAddress returns a compact hardware address like "NB 50h [1]" or "CMOS 0x1A".
func (s *Setting) ShortAddress() string {
	if !s.HasChipsetReg() {
		cmosLoc := s.CmosLoc
		if cmosLoc == 0 && s.Raw != nil {
			cmosLoc = s.Raw.CmosLoc
		}
		if cmosLoc != 0 {
			return fmt.Sprintf("CMOS 0x%02X", cmosLoc)
		}
		return "CMOS"
	}
	bitStr := s.BitRangeString()
	if bitStr != "" {
		return fmt.Sprintf("%s %02Xh %s", s.Device, s.Reg, bitStr)
	}
	return fmt.Sprintf("%s %02Xh", s.Device, s.Reg)
}

// SyncAddress synchronizes high-level Name, Device, and register fields with low-level fields.
func (s *Setting) SyncAddress() {
	if s.Name == "" {
		s.Name = s.CleanPrompt()
	}
	if s.Raw != nil {
		if s.Raw.CtReg != 0xFFFF && s.Raw.CtReg != 0 {
			if s.Raw.CtReg >= 0x0800 {
				s.Device = DeviceSB
			} else {
				s.Device = DeviceNB
			}
			s.Reg = byte(s.Raw.CtReg & 0xFF)
			s.Mask = s.Raw.CtRegMask
			extractBitRange(s.Raw.CtRegMask, &s.StartBit, &s.EndBit)
		} else {
			s.Device = DeviceCMOS
			s.CmosLoc = s.Raw.CmosLoc
			s.CmosMask = s.Raw.CmosMask
			s.Mask = s.Raw.CmosMask
			extractBitRange(s.Raw.CmosMask, &s.StartBit, &s.EndBit)
		}
		return
	}
	if s.HasChipsetReg() {
		if s.CtReg >= 0x0800 {
			s.Device = DeviceSB
		} else {
			s.Device = DeviceNB
		}
		s.Reg = byte(s.CtReg & 0xFF)
		s.Mask = s.CtRegMask
		extractBitRange(s.CtRegMask, &s.StartBit, &s.EndBit)
	} else {
		s.Device = DeviceCMOS
		s.Mask = s.CmosMask
		extractBitRange(s.CmosMask, &s.StartBit, &s.EndBit)
	}
}

// extractBitRange determines the lowest and highest set bit positions within a bitmask.
func extractBitRange(mask uint16, startBit, endBit *byte) {
	if mask == 0 || mask == 0xFFFF {
		*startBit = 0
		*endBit = 0
		return
	}
	first := -1
	last := -1
	for i := 0; i < 16; i++ {
		if (mask & (1 << i)) != 0 {
			if first == -1 {
				first = i
			}
			last = i
		}
	}
	if first != -1 {
		*startBit = byte(first)
		*endBit = byte(last)
	}
}

// IsHidden returns true if vendor disabled or concealed the item from setup.
func (s *Setting) IsHidden() bool {
	return (s.ItemStat&FlagItemDisable) != 0 || (s.ItemStat&FlagNoModbin) != 0
}

// SetHidden modifies the visibility flags.
func (s *Setting) SetHidden(hidden bool) {
	if hidden {
		s.ItemStat |= FlagItemDisable
	} else {
		s.ItemStat &= ^FlagItemDisable
		s.ItemStat &= ^FlagNoModbin
	}
}

// IsReadOnly returns true if the item is displayed but non-selectable.
func (s *Setting) IsReadOnly() bool {
	return (s.ItemStat & FlagShowOnly) != 0
}

// HasChipsetReg returns true if this setting is directly wired to a PCI configuration register.
func (s *Setting) HasChipsetReg() bool {
	if s.Device == DeviceNB || s.Device == DeviceSB {
		return true
	}
	if s.Raw != nil {
		return s.Raw.CtReg != 0xFFFF && s.Raw.CtReg != 0
	}
	return s.CtReg != 0xFFFF && s.CtReg != 0
}

// DeviceName returns the hardware device associated with this item's register.
func (s *Setting) DeviceName() string {
	if !s.HasChipsetReg() {
		return ""
	}
	if s.Device == DeviceSB {
		if s.SBName != "" {
			return s.SBName
		}
		return "Southbridge (Dev 1)"
	}
	if s.NBName != "" {
		return s.NBName
	}
	return "Northbridge (Dev 0)"
}

// RegisterDescription returns human-readable target hardware info.
func (s *Setting) RegisterDescription() string {
	if !s.HasChipsetReg() {
		return "CMOS only"
	}
	devName := s.DeviceName()
	bitStr := s.BitRangeString()
	if bitStr != "" {
		return fmt.Sprintf("%s Reg 0x%02X %s (mask 0x%02X)", devName, s.Reg, bitStr, s.Mask)
	}
	return fmt.Sprintf("%s Reg 0x%02X (mask 0x%02X)", devName, s.Reg, s.Mask)
}

// ValueString returns the choice string corresponding to a numeric value/index.
func (s *Setting) ValueString(val uint16) string {
	if len(s.Choices) == 0 {
		return fmt.Sprintf("%d", val)
	}

	if len(s.ChoiceValues) > 0 {
		unshifted := val
		if s.StartBit > 0 {
			unshifted = val >> s.StartBit
		}
		for i, v := range s.ChoiceValues {
			if v == unshifted {
				return s.Choices[i]
			}
		}
		for i, v := range s.ChoiceValues {
			if v == val {
				return s.Choices[i]
			}
		}
	}

	if len(s.Choices) == 2 {
		if val == 0 {
			return s.Choices[0]
		}
		return s.Choices[1]
	}

	idx := int(val)
	if idx < len(s.Choices) {
		return s.Choices[idx]
	}

	for _, mask := range []uint16{s.CmosMask, s.CtRegMask} {
		if mask > 0 && mask != 0xFFFF {
			shift := 0
			m := mask
			for m > 0 && (m&1) == 0 {
				shift++
				m >>= 1
			}
			shifted := int(val >> shift)
			if shifted < len(s.Choices) {
				return s.Choices[shifted]
			}
		}
	}

	return fmt.Sprintf("0x%X", val)
}

// FailSafeString returns the human-readable Fail-Safe default string.
func (s *Setting) FailSafeString() string {
	return s.ValueString(s.RomDefault)
}

// OptimalString returns the human-readable Optimal default string.
func (s *Setting) OptimalString() string {
	return s.ValueString(s.SetupDefault)
}

// CleanPrompt returns prompt stripped of control characters, trailing colons, and extra whitespace.
func (s *Setting) CleanPrompt() string {
	src := s.Prompt
	if src == "" && s.Name != "" {
		src = s.Name
	}
	var b strings.Builder
	for _, r := range src {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		}
	}
	res := strings.TrimSpace(b.String())
	res = strings.TrimSuffix(res, ":")
	return strings.TrimSpace(res)
}

// CycleChoice cycles SetupDefault forward or backward through available choices or numerical range.
func (s *Setting) CycleChoice(forward bool) bool {
	if len(s.Choices) > 1 {
		numChoices := len(s.Choices)
		curIdx := -1
		if len(s.ChoiceValues) > 0 {
			unshifted := s.SetupDefault
			if s.StartBit > 0 {
				unshifted = s.SetupDefault >> s.StartBit
			}
			for i, v := range s.ChoiceValues {
				if v == unshifted {
					curIdx = i
					break
				}
			}
			if curIdx == -1 {
				for i, v := range s.ChoiceValues {
					if v == s.SetupDefault {
						curIdx = i
						break
					}
				}
			}
		} else {
			curIdx = int(s.SetupDefault)
		}

		if curIdx == -1 || curIdx >= numChoices {
			curIdx = 0
		}

		if forward {
			curIdx = (curIdx + 1) % numChoices
		} else {
			if curIdx == 0 {
				curIdx = numChoices - 1
			} else {
				curIdx--
			}
		}

		if len(s.ChoiceValues) > 0 {
			s.SetupDefault = s.ChoiceValues[curIdx] << s.StartBit
		} else {
			s.SetupDefault = uint16(curIdx)
		}
		return true
	}
	if s.ItemMax > s.ItemMin {
		if forward {
			if s.SetupDefault < s.ItemMax {
				s.SetupDefault++
			} else {
				s.SetupDefault = s.ItemMin
			}
		} else {
			if s.SetupDefault > s.ItemMin {
				s.SetupDefault--
			} else {
				s.SetupDefault = s.ItemMax
			}
		}
		return true
	}
	return false
}

// SetValue parses and updates SetupDefault by matching a choice string or numerical index.
func (s *Setting) SetValue(valStr string) error {
	trimmed := strings.TrimSpace(valStr)
	for idx, c := range s.Choices {
		if strings.EqualFold(strings.TrimSpace(c), trimmed) {
			if len(s.ChoiceValues) > 0 {
				s.SetupDefault = s.ChoiceValues[idx] << s.StartBit
			} else {
				s.SetupDefault = uint16(idx)
			}
			return nil
		}
	}
	if num, err := strconv.Atoi(trimmed); err == nil {
		if len(s.ChoiceValues) > 0 {
			for _, v := range s.ChoiceValues {
				if int(v) == num {
					s.SetupDefault = v << s.StartBit
					return nil
				}
			}
		}
		if (s.ItemMax > s.ItemMin && num >= int(s.ItemMin) && num <= int(s.ItemMax)) ||
			(len(s.Choices) > 0 && num >= 0 && num < len(s.Choices)) {
			s.SetupDefault = uint16(num)
			return nil
		}
	}
	if len(s.Choices) > 0 {
		return fmt.Errorf("invalid choice %q. Available: [%s]", valStr, strings.Join(s.Choices, ", "))
	}
	return fmt.Errorf("invalid choice %q (expected range %d..%d)", valStr, s.ItemMin, s.ItemMax)
}

// FindNearestEmptySlot finds a vacant (X, Y) slot in the range Y=4..20 at X=2 (Left) or X=42 (Right).
func FindNearestEmptySlot(target *Setting, menuItems []*Setting) (byte, byte, bool) {
	occupied := make(map[[2]byte]bool)
	for _, it := range menuItems {
		if it != target && !it.IsHidden() {
			occupied[[2]byte{it.X, it.Y}] = true
		}
	}

	if (target.X == 2 || target.X == 42) && target.Y >= 4 && target.Y <= 20 {
		if !occupied[[2]byte{target.X, target.Y}] {
			return target.X, target.Y, true
		}
	}

	for y := byte(4); y <= 20; y++ {
		if !occupied[[2]byte{2, y}] {
			return 2, y, true
		}
	}

	if len([]rune(target.CleanPrompt())) <= 25 {
		for y := byte(4); y <= 20; y++ {
			if !occupied[[2]byte{42, y}] {
				return 42, y, true
			}
		}
	}

	return 0, 0, false
}

// ParseSlot parses slot coordinates formatted like "2,4", "(2,4)", "42, 5", or "(42, 5)".
func ParseSlot(s string) (byte, byte, bool) {
	clean := strings.TrimSpace(s)
	clean = strings.TrimPrefix(clean, "(")
	clean = strings.TrimSuffix(clean, ")")
	parts := strings.Split(clean, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	x, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	y, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || x < 0 || x > 255 || y < 0 || y > 255 {
		return 0, 0, false
	}
	return byte(x), byte(y), true
}
