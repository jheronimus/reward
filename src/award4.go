package reward

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var (
	// ErrNoSetupMenu indicates no valid setup table could be located in the system BIOS.
	ErrNoSetupMenu = errors.New("could not locate any setup menu tables in system BIOS")
)

// StructSize is the byte length of an Award 4.50/4.51 MENUITEM binary record.
const StructSize = 25

// detectBasePtr discovers the string table segment base offset within the system BIOS buffer.
func detectBasePtr(sysBytes []byte) int {
	if len(sysBytes) <= 65536 {
		return 0
	}
	// Try 0x10000 first (128KB original.tmp)
	for pos := 0; pos+StructSize*4 <= len(sysBytes); pos++ {
		valid := 0
		curr := pos
		for curr+StructSize <= len(sysBytes) && isValidMenuItem(sysBytes, curr, 0x10000) {
			valid++
			curr += StructSize
		}
		if valid >= 4 {
			return 0x10000
		}
		if valid > 0 {
			pos = curr - 1
		}
	}
	return 0
}

// isValidFirstRune reports whether a rune is a valid leading character for a setup item prompt.
func isValidFirstRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '*' || r == '-' || r == '[' || r == '('
}

// isValidPromptString verifies that a candidate prompt string contains printable ASCII text.
func isValidPromptString(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 || len(s) > 60 || !isValidFirstRune(rune(s[0])) {
		return false
	}
	hasAlpha := false
	for _, c := range s {
		if c < 32 || c >= 127 {
			return false
		}
		if unicode.IsLetter(c) {
			hasAlpha = true
		}
	}
	return hasAlpha
}

// isValidMenuItem validates whether a 25-byte slice represents a legitimate Award MENUITEM record.
func isValidMenuItem(sysBytes []byte, off int, basePtr int) bool {
	if off < 0 || off+StructSize > len(sysBytes) {
		return false
	}
	namePtr := int(binary.LittleEndian.Uint16(sysBytes[off+2 : off+4]))
	strPtr := basePtr + namePtr
	if strPtr < basePtr || strPtr >= len(sysBytes) {
		return false
	}
	prompt := readCString(sysBytes, strPtr)
	if !isValidPromptString(prompt) {
		return false
	}

	itemMin := binary.LittleEndian.Uint16(sysBytes[off+13 : off+15])
	itemMax := binary.LittleEndian.Uint16(sysBytes[off+15 : off+17])
	if itemMin > itemMax || (itemMax-itemMin) > 32 {
		return false
	}

	x := sysBytes[off+17]
	y := sysBytes[off+18]
	if x > 80 || y > 30 {
		return false
	}

	return true
}

// formatMenuTitle normalizes raw BIOS screen menu strings into title case.
func formatMenuTitle(raw string) string {
	raw = strings.TrimSpace(raw)
	parts := strings.Fields(raw)
	for i, p := range parts {
		upper := strings.ToUpper(p)
		switch upper {
		case "BIOS", "CPU", "PCI", "PNP", "IDE", "CMOS", "ACPI":
			parts[i] = upper
		case "SEEPU":
			parts[i] = "SeePU"
		case "AND", "&":
			parts[i] = "&"
		default:
			if len(p) > 1 {
				parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
			} else {
				parts[i] = strings.ToUpper(p)
			}
		}
	}
	return strings.Join(parts, " ")
}

// isValidMenuTitleCandidate checks whether a string qualifies as an Award setup menu header.
func isValidMenuTitleCandidate(str string) bool {
	if len(str) < 4 {
		return false
	}
	upper := strings.ToUpper(str)
	hasPositive := strings.Contains(upper, "SETUP") ||
		strings.Contains(upper, "CONFIGURATION") ||
		strings.Contains(upper, "PERIPHERAL") ||
		strings.Contains(upper, "FEATURES")
	if !hasPositive {
		return false
	}
	negatives := []string{"SAVE", "QUIT", "NOT AVAILABLE", "DEFAULTS", "PASSWORD", "PRESS ANY KEY"}
	for _, neg := range negatives {
		if strings.Contains(upper, neg) {
			return false
		}
	}
	return true
}

// findMenuTitle extracts the menu header string preceding a menu item cluster.
func findMenuTitle(sysBytes []byte, tableStart int, prompts []string) string {
	for off := tableStart - 1; off >= max(0, tableStart-1024); off-- {
		if sysBytes[off] == 0 {
			sStart := off - 1
			for sStart >= max(0, tableStart-1024) && sysBytes[sStart] >= 32 && sysBytes[sStart] < 127 {
				sStart--
			}
			sStart++
			str := strings.TrimSpace(string(sysBytes[sStart:off]))
			if isValidMenuTitleCandidate(str) {
				return formatMenuTitle(str)
			}
		}
	}

	return inferMenuName(prompts)
}

var menuInferenceRules = []struct {
	name     string
	keywords []string
}{
	{"BIOS Features Setup", []string{"virus", "boot sequence", "shadow", "typematic", "floppy seek", "numlock"}},
	{"Chipset Features Setup", []string{"sdram", "cas latency", "auto config", "pipeline", "aperture", "seepu"}},
	{"Power Management Setup", []string{"acpi", "power management", "suspend", "wake on", "smi"}},
	{"PNP/PCI Configuration", []string{"pci irq", "resources controlled", "slot 1", "slot 2", "pci/vga"}},
	{"Standard CMOS Setup", []string{"drive a", "halt on"}},
	{"Integrated Peripherals", []string{"ide", "uart", "serial port", "parallel port", "sound chip", "onboard sound"}},
	{"CPU Setup & Health", []string{"temp", "voltage", "vcore", "fan", "cpu setup"}},
}

// inferMenuName classifies a menu category based on keyword heuristics in item prompts.
func inferMenuName(prompts []string) string {
	combined := strings.ToLower(strings.Join(prompts, " "))
	for _, rule := range menuInferenceRules {
		for _, kw := range rule.keywords {
			if strings.Contains(combined, kw) {
				return rule.name
			}
		}
	}
	if strings.Contains(combined, "dram") && !strings.Contains(combined, "os select") {
		return "Chipset Features Setup"
	}
	return "Advanced Setup"
}

// parseMenuItem decodes a 25-byte Award MENUITEM record into a Setting domain model.
func parseMenuItem(sysBytes []byte, off int, basePtr int) *Setting {
	if !isValidMenuItem(sysBytes, off, basePtr) {
		return nil
	}
	raw, err := DecodeRawMenuItem(sysBytes, off)
	if err != nil {
		return nil
	}

	strPtr := basePtr + int(raw.ItemNamePtr)
	prompt := readCString(sysBytes, strPtr)

	var choices []string
	var choiceValues []uint16
	if raw.ItemValPtr > 0 {
		valPtr := basePtr + int(raw.ItemValPtr)
		if valPtr >= 0 && valPtr < len(sysBytes) {
			count := int(raw.ItemMax) - int(raw.ItemMin) + 1
			if count <= 0 || count > 32 {
				count = int(raw.ItemMax) + 1
			}
			choices, choiceValues = parseChoices(sysBytes, valPtr, count)
		}
	}

	it := &Setting{
		Raw:          raw,
		Offset:       off,
		ItemStat:     raw.ItemStat,
		ItemNamePtr:  raw.ItemNamePtr,
		Prompt:       prompt,
		Name:         prompt,
		CtReg:        raw.CtReg,
		CtRegMask:    raw.CtRegMask,
		CmosLoc:      raw.CmosLoc,
		CmosMask:     raw.CmosMask,
		ItemValPtr:   raw.ItemValPtr,
		Choices:      choices,
		ChoiceValues: choiceValues,
		ItemMin:      raw.ItemMin,
		ItemMax:      raw.ItemMax,
		X:            raw.X,
		Y:            raw.Y,
		RomDefault:   raw.RomDefault,
		SetupDefault: raw.SetupDefault,
		HelpOffset:   raw.HelpOffset,
	}
	it.Name = it.CleanPrompt()
	it.SyncAddress()
	return it
}

// ParseMenuTable automatically discovers and parses all setup menu clusters across an Award 4.5x System BIOS module.
func ParseMenuTable(sysBytes []byte) (*Table, error) {
	if len(sysBytes) < 65536 {
		return nil, fmt.Errorf("system BIOS buffer too small (%d bytes)", len(sysBytes))
	}

	basePtr := detectBasePtr(sysBytes)
	table := scanPrimaryMenuClusters(sysBytes, basePtr)
	if len(table.Items) == 0 {
		table = scanFallbackMenuClusters(sysBytes, basePtr)
	}
	if len(table.Items) == 0 {
		return nil, ErrNoSetupMenu
	}

	return table, nil
}

// scanPrimaryMenuClusters scans the system BIOS for contiguous 25-byte MENUITEM clusters.
func scanPrimaryMenuClusters(sysBytes []byte, basePtr int) *Table {
	table := &Table{}
	visited := make(map[int]bool)

	for pos := 0; pos+StructSize*4 <= len(sysBytes); pos++ {
		if visited[pos] {
			continue
		}

		validCount := 0
		curr := pos
		for curr+StructSize <= len(sysBytes) && isValidMenuItem(sysBytes, curr, basePtr) {
			validCount++
			curr += StructSize
		}

		if validCount >= 4 {
			clusterItems, prompts, uniquePrompts := parseClusterItems(sysBytes, pos, curr, basePtr)
			for off := pos; off < curr; off += StructSize {
				visited[off] = true
			}
			if len(clusterItems) >= 4 && len(uniquePrompts) < 3 {
				pos = curr - 1
				continue
			}

			menuName := findMenuTitle(sysBytes, pos, prompts)
			addClusterToTable(table, menuName, clusterItems)
			pos = curr - 1
		}
	}
	return table
}

// scanFallbackMenuClusters scans for MENUITEM records using known anchor prompt string references.
func scanFallbackMenuClusters(sysBytes []byte, basePtr int) *Table {
	table := &Table{}
	anchors := [][]byte{[]byte("Virus Warning"), []byte("Auto Configuration"), []byte("Auto Confi")}
	for _, anchor := range anchors {
		idx := bytes.Index(sysBytes, anchor)
		if idx == -1 {
			continue
		}
		strTarget := uint16(idx - basePtr)
		var ptrBytes [2]byte
		binary.LittleEndian.PutUint16(ptrBytes[:], strTarget)

		pos := 0
		for {
			refIdx := bytes.Index(sysBytes[pos:], ptrBytes[:])
			if refIdx == -1 {
				break
			}
			itemStart := pos + refIdx - 2
			if itemStart >= 0 && isValidMenuItem(sysBytes, itemStart, basePtr) {
				start, end := findAnchorClusterBounds(sysBytes, itemStart, basePtr)
				if (end-start)/StructSize >= 3 {
					clusterItems, prompts, _ := parseClusterItems(sysBytes, start, end, basePtr)
					menuName := findMenuTitle(sysBytes, start, prompts)
					addClusterToTable(table, menuName, clusterItems)
					return table
				}
			}
			pos += refIdx + 1
		}
	}
	return table
}

// findAnchorClusterBounds expands contiguous MENUITEM bounds backwards and forwards from an anchor.
func findAnchorClusterBounds(sysBytes []byte, itemStart, basePtr int) (int, int) {
	start := itemStart
	for start-StructSize >= 0 && isValidMenuItem(sysBytes, start-StructSize, basePtr) {
		start -= StructSize
	}
	end := itemStart + StructSize
	for end+StructSize <= len(sysBytes) && isValidMenuItem(sysBytes, end, basePtr) {
		end += StructSize
	}
	return start, end
}

// parseClusterItems decodes all MENUITEM records in a byte range into Setting structs.
func parseClusterItems(sysBytes []byte, start, end, basePtr int) ([]*Setting, []string, map[string]bool) {
	var items []*Setting
	var prompts []string
	unique := make(map[string]bool)
	for off := start; off < end; off += StructSize {
		it := parseMenuItem(sysBytes, off, basePtr)
		if it != nil {
			items = append(items, it)
			clean := it.CleanPrompt()
			prompts = append(prompts, clean)
			unique[clean] = true
		}
	}
	return items, prompts, unique
}

// addClusterToTable appends parsed menu settings into the target Table grouping by menu name.
func addClusterToTable(table *Table, menuName string, clusterItems []*Setting) {
	for _, it := range clusterItems {
		it.MenuName = menuName
	}
	for i := range table.Menus {
		if table.Menus[i].Name == menuName {
			table.Menus[i].Items = append(table.Menus[i].Items, clusterItems...)
			table.Items = append(table.Items, clusterItems...)
			return
		}
	}
	table.Menus = append(table.Menus, Menu{
		Name:  menuName,
		Items: clusterItems,
	})
	table.Items = append(table.Items, clusterItems...)
}
