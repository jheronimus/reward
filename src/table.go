package reward

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// Menu represents a group of menu settings under a specific setup screen.
type Menu struct {
	ID    uint16
	Name  string
	Items []*Setting
}

// Table holds all parsed setup settings from a System BIOS module.
type Table struct {
	Items  []*Setting
	Menus  []Menu
	NBName string
	SBName string
}

// SetChipsetNames sets the human-readable device names for Northbridge and Southbridge.
func (t *Table) SetChipsetNames(nb, sb string) {
	t.NBName = nb
	t.SBName = sb
	for _, it := range t.Items {
		it.NBName = nb
		it.SBName = sb
		it.SyncAddress()
	}
}

// FindByName searches for an item by prompt name (case-insensitive substring or exact).
func (t *Table) FindByName(name string) *Setting {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, it := range t.Items {
		if strings.EqualFold(it.CleanPrompt(), lower) {
			return it
		}
	}
	for _, it := range t.Items {
		if strings.Contains(strings.ToLower(it.CleanPrompt()), lower) {
			return it
		}
	}
	return nil
}

// UnhideAll clears the ITEMDISABLE and NOMODBIN flags from all items.
// Returns the number of previously hidden items unhidden.
func (t *Table) UnhideAll() int {
	count := 0
	for _, it := range t.Items {
		if it.IsHidden() {
			it.SetHidden(false)
			count++
		}
	}
	return count
}

// MoveItem moves an item to target slot (targetX, targetY).
// If another visible item in the same menu already occupies (targetX, targetY), it is swapped.
// Returns the swapped item, if any.
func (t *Table) MoveItem(it *Setting, targetX, targetY byte) *Setting {
	var occupant *Setting
	for _, other := range t.Items {
		if other != it && other.MenuName == it.MenuName && !other.IsHidden() && other.X == targetX && other.Y == targetY {
			occupant = other
			break
		}
	}
	if occupant != nil {
		occupant.X, occupant.Y = it.X, it.Y
	}
	it.X, it.Y = targetX, targetY
	return occupant
}

// Apply writes modified ItemStat, coordinates, and Default values back to the raw system BIOS buffer.
func (t *Table) Apply(sysBytes []byte) {
	for _, it := range t.Items {
		if it.Raw != nil {
			it.Raw.ItemStat = it.ItemStat
			it.Raw.X = it.X
			it.Raw.Y = it.Y
			it.Raw.RomDefault = it.RomDefault
			it.Raw.SetupDefault = it.SetupDefault
			it.Raw.Encode(sysBytes)
		} else if it.Offset >= 0 && it.Offset+StructSize <= len(sysBytes) {
			binary.LittleEndian.PutUint16(sysBytes[it.Offset:it.Offset+2], it.ItemStat)
			sysBytes[it.Offset+17] = it.X
			sysBytes[it.Offset+18] = it.Y
			binary.LittleEndian.PutUint16(sysBytes[it.Offset+19:it.Offset+21], it.RomDefault)
			binary.LittleEndian.PutUint16(sysBytes[it.Offset+21:it.Offset+23], it.SetupDefault)
		}
	}
}

// readCString reads a null-terminated ASCII string from data at offset.
func readCString(data []byte, offset int) string {
	if offset < 0 || offset >= len(data) {
		return ""
	}
	end := bytes.IndexByte(data[offset:], 0)
	if end == -1 {
		end = len(data) - offset
	}
	return string(data[offset : offset+end])
}

// parseChoices reads the list of choice value strings delimited by 0x00 or 0x01.
// It returns non-empty choice strings and their corresponding slot indices.
func parseChoices(data []byte, valOffset int, maxCount int) ([]string, []uint16) {
	var choices []string
	var values []uint16
	if maxCount <= 0 {
		maxCount = 16
	}
	pos := valOffset
	for slot := 0; slot < maxCount && pos < len(data); slot++ {
		start := pos
		for pos < len(data) && data[pos] != 0 && data[pos] != 1 {
			if data[pos] < 32 || data[pos] >= 127 {
				break
			}
			pos++
		}
		s := strings.TrimSpace(string(data[start:pos]))
		if pos < len(data) && (data[pos] == 0 || data[pos] == 1) {
			pos++
		}
		if strings.HasSuffix(s, ":") {
			break
		}
		if len(s) > 0 {
			choices = append(choices, s)
			values = append(values, uint16(slot))
		}
	}
	return choices, values
}
