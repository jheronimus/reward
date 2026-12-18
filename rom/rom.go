package rom

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"reward/lha"
)

var (
	// ErrUnsupportedSize indicates the ROM binary does not match Award modular flash dimensions (64KB, 128KB, 256KB, 512KB).
	ErrUnsupportedSize = errors.New("unsupported ROM size (expected 64KB, 128KB, 256KB, or 512KB)")

	// ErrLegacySub64KB indicates a pre-modular legacy BIOS image (<64KB).
	ErrLegacySub64KB = errors.New("pre-modular legacy BIOS image (<64KB)")

	// ErrNoSystemBIOS indicates no system BIOS module or flat segment was found.
	ErrNoSystemBIOS = errors.New("no System BIOS module found in ROM")

	// ErrNonAwardBIOS indicates a ROM lacking Award BIOS copyright or reset signatures.
	ErrNonAwardBIOS = errors.New("missing Award BIOS signature or copyright")

	reAwardVer = regexp.MustCompile(`(?i)(?:Award(?: Modular)? BIOS|Phoenix\s*-\s*Award(?:BIOS)?|Phoenix-Award BIOS|AwardBIOS|Medallion BIOS)\s+v[0-9]\.[0-9A-Za-z/.]*`)
	reAwardID  = regexp.MustCompile(`[0-9]{2}/[0-9]{2}/[0-9]{2,4}-[A-Za-z0-9_().+ /-]+`)
)

// ROM represents an Award Modular BIOS image and orchestrates linear mutations.
type ROM struct {
	RawData         []byte
	Size            int
	AwardVersion    string
	AwardID         string
	Modules         []*Module
	SystemModule    *Module
	BootblockOffset int
	BootblockData   []byte
	IsRaw           bool

	hasContainerChecksum bool

	// Setup domain model
	Table *Table
}

// Open reads and parses an Award BIOS ROM file from path, populating modules and settings.
func Open(path string) (*ROM, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading ROM file: %w", err)
	}
	return Parse(data)
}


// Parse parses raw ROM bytes into an Award ROM model and reads setup settings.
func Parse(data []byte) (*ROM, error) {
	if err := validateROMSize(len(data)); err != nil {
		return nil, err
	}

	rom := &ROM{
		RawData: make([]byte, len(data)),
		Size:    len(data),
	}
	copy(rom.RawData, data)

	modules, sysMod, lastPos := scanLHAModules(rom.RawData)
	rom.Modules = modules
	rom.SystemModule = sysMod

	bootblockStart := detectBootblockOffset(data, lastPos, len(rom.Modules))
	rom.BootblockOffset = bootblockStart
	if rom.BootblockOffset < rom.Size {
		rom.BootblockData = make([]byte, rom.Size-rom.BootblockOffset)
		copy(rom.BootblockData, data[rom.BootblockOffset:])
	}

	if err := resolveSystemModule(rom); err != nil {
		return nil, err
	}

	searchBytes := rom.searchBytes()
	if rom.IsRaw && !hasAwardSignature(searchBytes) {
		return nil, fmt.Errorf("%w in raw ROM image", ErrNonAwardBIOS)
	}

	rom.AwardVersion = detectAwardVersion(searchBytes, rom.RawData)
	rom.AwardID = detectAwardID(searchBytes, rom.RawData)

	if len(data) >= 0x4002 {
		bbTarget := len(data) - 0x4002
		expectedSum := data[bbTarget]
		if expectedSum != 0xFF && Checksum8(data[:bbTarget]) == expectedSum {
			rom.hasContainerChecksum = true
		}
	}

	// Linear pipeline: automatically parse setup settings
	_ = rom.ReadSettings()

	return rom, nil
}

// validateROMSize verifies that the binary length matches standard Award BIOS capacities.
func validateROMSize(size int) error {
	if size < 65536 {
		return fmt.Errorf("%w: %d bytes (minimum 64KB required for Award Modular BIOS)", ErrLegacySub64KB, size)
	}
	if size != 65536 && size != 131072 && size != 262144 && size != 524288 {
		return fmt.Errorf("%w: %d bytes (expected 64KB, 128KB, 256KB, or 512KB)", ErrUnsupportedSize, size)
	}
	return nil
}

// scanLHAModules scans the raw ROM data for valid Award Level-1 LHA headers.
func scanLHAModules(rawData []byte) ([]*Module, *Module, int) {
	var modules []*Module
	var sysMod *Module
	size := len(rawData)
	pos := 0

	for pos+7 < size {
		idx := bytes.Index(rawData[pos:], []byte("-lh5-"))
		if idx == -1 {
			break
		}

		headerStart := pos + idx - 2
		if headerStart < 0 || headerStart+27 > size {
			pos = pos + idx + 1
			continue
		}

		mod, err := ParseModuleHeader(rawData, headerStart)
		if err != nil {
			pos = pos + idx + 1
			continue
		}

		fullHdrLen := mod.HeaderSize + 2
		pos = headerStart + fullHdrLen + mod.CompressedSize

		decomp, _, err := lha.DecompressLH5(mod.CompressedData, mod.OriginalSize)
		if err == nil {
			mod.Decompressed = decomp
		}

		if mod.IsSystemBIOS {
			sysMod = mod
		}
		modules = append(modules, mod)
	}
	return modules, sysMod, pos
}

// detectBootblockOffset finds the starting boundary of the bootblock section.
func detectBootblockOffset(data []byte, lastModuleEnd, numModules int) int {
	size := len(data)
	if numModules == 0 {
		switch size {
		case 262144:
			return 0x38000
		case 524288:
			return 0x70000
		case 131072:
			return 0x1E000
		default:
			return 0xE000
		}
	}

	searchStart := min(size, lastModuleEnd+2)
	for i := searchStart; i < size; i++ {
		if data[i] != 0xFF && data[i] != 0x00 {
			if (i+1)%0x800 == 0 && i+1 < size && data[i+1] != 0xFF && data[i+1] != 0x00 {
				return i + 1
			}
			if isTrailingPadding(data, i) {
				continue
			}
			return i
		}
	}
	return size
}

// isTrailingPadding checks if remaining bytes within an inspected window are padding bytes.
func isTrailingPadding(data []byte, i int) bool {
	if i+8 >= len(data) {
		return false
	}
	for k := 1; k <= 8; k++ {
		if data[i+k] != 0xFF && data[i+k] != 0x00 {
			return false
		}
	}
	return true
}

// resolveSystemModule identifies and assigns the primary System BIOS module.
func resolveSystemModule(rom *ROM) error {
	if rom.SystemModule == nil {
		for _, m := range rom.Modules {
			if m.OriginalSize == 131072 || m.OriginalSize == 65536 {
				m.IsSystemBIOS = true
				rom.SystemModule = m
				break
			}
		}
	}

	if rom.SystemModule == nil {
		switch rom.Size {
		case 65536:
			sysBytes := make([]byte, 65536)
			copy(sysBytes, rom.RawData)
			mod := &Module{
				Name:         "system_bios.bin",
				Offset:       0,
				OriginalSize: 65536,
				Decompressed: sysBytes,
				IsSystemBIOS: true,
			}
			rom.SystemModule = mod
			rom.Modules = append(rom.Modules, mod)
			rom.IsRaw = true
		case 131072:
			sysBytes := make([]byte, 65536)
			copy(sysBytes, rom.RawData[0x10000:])
			mod := &Module{
				Name:         "system_bios.bin",
				Offset:       0x10000,
				OriginalSize: 65536,
				Decompressed: sysBytes,
				IsSystemBIOS: true,
			}
			rom.SystemModule = mod
			rom.Modules = append(rom.Modules, mod)
			rom.IsRaw = true
		}
	}

	if rom.SystemModule == nil {
		return ErrNoSystemBIOS
	}
	return nil
}

// searchBytes returns decompressed system BIOS bytes or raw ROM data for signature scanning.
func (r *ROM) searchBytes() []byte {
	if r.SystemModule != nil && len(r.SystemModule.Decompressed) > 0 {
		return r.SystemModule.Decompressed
	}
	return r.RawData
}

// hasAwardSignature checks for Award or Phoenix brand signatures in a byte slice.
func hasAwardSignature(b []byte) bool {
	return bytes.Contains(b, []byte("Award")) ||
		bytes.Contains(b, []byte("AWARD")) ||
		bytes.Contains(b, []byte("Phoenix")) ||
		bytes.Contains(b, []byte("PHOENIX"))
}

// detectAwardVersion identifies the Award BIOS version string from binary signatures.
func detectAwardVersion(searchBytes, rawData []byte) string {
	if match := reAwardVer.Find(searchBytes); len(match) > 0 {
		return string(match)
	}
	if match := reAwardVer.Find(rawData); len(match) > 0 {
		return string(match)
	}
	if bytes.Contains(searchBytes, []byte("Award Modular BIOS v4.50")) || bytes.Contains(rawData, []byte("Award Modular BIOS v4.50")) {
		return "Award Modular BIOS v4.50G"
	}
	if bytes.Contains(searchBytes, []byte("v6.0")) || bytes.Contains(rawData, []byte("v6.0")) || bytes.Contains(searchBytes, []byte("Phoenix-Award")) {
		return "Award v6.00PG"
	}
	return "Award v4.51PG"
}

// detectAwardID extracts the Award POST ID code from the BIOS F-segment.
func detectAwardID(searchBytes, rawData []byte) string {
	if len(searchBytes) >= 0x10000 {
		fSeg := searchBytes[len(searchBytes)-0x10000:]
		if match := reAwardID.Find(fSeg); match != nil {
			return string(match)
		}
	}
	if match := reAwardID.Find(rawData); match != nil {
		return string(match)
	}
	return ""
}

// ReadSettings parses setup menu items and registers from the ROM.
func (r *ROM) ReadSettings() error {
	table, err := ParseMenuTable(r.SystemBytes())
	if err != nil {
		return err
	}

	nb, sb := r.Chipset()
	table.SetChipsetNames(nb, sb)

	r.Table = table
	return nil
}

// Items returns all parsed setup settings.
func (r *ROM) Items() []*Setting {
	if r.Table == nil {
		return nil
	}
	return r.Table.Items
}

// Menus returns the grouped setup menus.
func (r *ROM) Menus() []Menu {
	if r.Table == nil {
		return nil
	}
	return r.Table.Menus
}

// FindByName searches for an item by prompt name (case-insensitive substring or exact).
func (r *ROM) FindByName(name string) *Setting {
	if r.Table == nil {
		return nil
	}
	return r.Table.FindByName(name)
}

// UnhideAll clears the ITEMDISABLE and NOMODBIN flags from all items.
func (r *ROM) UnhideAll() int {
	if r.Table == nil {
		return 0
	}
	return r.Table.UnhideAll()
}

// MoveItem swaps or places an item at target screen slot (X, Y).
func (r *ROM) MoveItem(it *Setting, targetX, targetY byte) *Setting {
	if r.Table == nil {
		return nil
	}
	return r.Table.MoveItem(it, targetX, targetY)
}

// ApplySettings writes modified settings back into the System BIOS module.
func (r *ROM) ApplySettings() error {
	if r.Table == nil {
		return nil
	}
	r.Table.Apply(r.SystemBytes())
	return r.ReplaceSystemBIOS(r.SystemBytes())
}

// Save writes new settings, rebuilds the LHA container (for modular ROMs),
// updates checksums, and saves the final ROM to outPath.
func (r *ROM) Save(outPath string) error {
	if err := r.ApplySettings(); err != nil {
		return fmt.Errorf("applying settings: %w", err)
	}

	if !r.IsRaw {
		if err := r.rebuildContainer(); err != nil {
			return fmt.Errorf("rebuilding container: %w", err)
		}
	}

	return os.WriteFile(outPath, r.RawData, 0644)
}

// HasModule reports whether a module with the specified name exists in the ROM.
func (r *ROM) HasModule(name string) bool {
	return r.GetModule(name) != nil
}

// GetModule finds a module by name (case-insensitive).
func (r *ROM) GetModule(name string) *Module {
	for _, m := range r.Modules {
		if strings.EqualFold(m.Name, name) {
			return m
		}
	}
	return nil
}

// SystemBytes returns the decompressed byte slice of the System BIOS module.
func (r *ROM) SystemBytes() []byte {
	if r.SystemModule != nil {
		return r.SystemModule.Decompressed
	}
	return nil
}

// ReplaceModule updates a module by name, recompresses it (or writes in-place if raw),
// rebuilds the ROM container, and recalculates checksums.
func (r *ROM) ReplaceModule(name string, newData []byte) error {
	mod := r.GetModule(name)
	if mod == nil {
		return fmt.Errorf("module %q not found in ROM", name)
	}

	if r.IsRaw && mod.IsSystemBIOS {
		if len(newData) < 65536 {
			return fmt.Errorf("raw system BIOS update requires 64KB data, got %d bytes", len(newData))
		}
		switch r.Size {
		case 65536:
			copy(r.RawData[:65536], newData[:65536])
			RecalculateFSegmentChecksum(r.RawData)
		case 131072:
			copy(r.RawData[0x10000:0x20000], newData[:65536])
			RecalculateFSegmentChecksum(r.RawData)
		}
		mod.Decompressed = make([]byte, 65536)
		copy(mod.Decompressed, newData[:65536])
		return nil
	}

	if mod.IsSystemBIOS {
		RecalculateFSegmentChecksum(newData)
	}

	newMod, err := CompressModule(mod.Name, newData, mod.LoadOffset, mod.LoadSegment)
	if err != nil {
		return fmt.Errorf("recompressing module %s: %w", mod.Name, err)
	}
	newMod.Offset = mod.Offset

	for i, m := range r.Modules {
		if strings.EqualFold(m.Name, name) {
			r.Modules[i] = newMod
			break
		}
	}

	if mod.IsSystemBIOS {
		r.SystemModule = newMod
	}

	return r.rebuildContainer()
}

// AddModule compresses newData and inserts it into the ROM container before SystemModule.
func (r *ROM) AddModule(name string, newData []byte, loadOffset, loadSeg uint16) error {
	if r.HasModule(name) {
		return r.ReplaceModule(name, newData)
	}
	newMod, err := CompressModule(name, newData, loadOffset, loadSeg)
	if err != nil {
		return fmt.Errorf("compressing module %s: %w", name, err)
	}

	sysIdx := -1
	for i, m := range r.Modules {
		if m.IsSystemBIOS {
			sysIdx = i
			break
		}
	}
	if sysIdx >= 0 {
		r.Modules = append(r.Modules[:sysIdx], append([]*Module{newMod}, r.Modules[sysIdx:]...)...)
	} else {
		r.Modules = append(r.Modules, newMod)
	}

	return r.rebuildContainer()
}

// RemoveModule removes a module by name and rebuilds the container.
func (r *ROM) RemoveModule(name string) error {
	idx := -1
	for i, m := range r.Modules {
		if strings.EqualFold(m.Name, name) {
			idx = i
			break
		}
	}
	if idx == -1 {
		return fmt.Errorf("module %q not found in ROM", name)
	}
	r.Modules = append(r.Modules[:idx], r.Modules[idx+1:]...)
	return r.rebuildContainer()
}

// rebuildContainer recompresses and reassembles all modules in r.Modules into r.RawData.
func (r *ROM) rebuildContainer() error {
	if r.IsRaw {
		return fmt.Errorf("cannot rebuild container for raw monolithic ROM")
	}

	newROM := make([]byte, r.Size)
	for i := range newROM {
		newROM[i] = 0xFF
	}

	pos := 0
	for _, m := range r.Modules {
		if (m.Offset >= 0x20000 || (m.IsSystemBIOS && r.Size >= 0x40000 && m.Offset >= 0x20000)) && pos < 0x20000 {
			pos = 0x20000
		} else if m.Offset > 0 && pos < m.Offset {
			pos = m.Offset
		}
		m.Offset = pos

		hdrLen := len(m.HeaderBytes)
		compLen := len(m.CompressedData)

		if pos+hdrLen+compLen > r.BootblockOffset {
			return fmt.Errorf("recompressed modules exceed available ROM space (offset 0x%X > bootblock 0x%X)", pos+hdrLen+compLen, r.BootblockOffset)
		}

		modStart := pos
		copy(newROM[pos:pos+hdrLen], m.HeaderBytes)
		pos += hdrLen
		copy(newROM[pos:pos+compLen], m.CompressedData)
		pos += compLen

		// Award LHA Level 1 module terminator
		if pos < r.BootblockOffset {
			newROM[pos] = 0x00
			pos++
			if m.IsSystemBIOS && pos < r.BootblockOffset {
				modBytes := newROM[modStart:pos]
				newROM[pos] = Checksum8(modBytes)
				pos++
			}
		}
	}

	if len(r.BootblockData) > 0 {
		copy(newROM[r.BootblockOffset:], r.BootblockData)
	}

	// Preserve bootblock-enforced container checksum if present in original ROM.
	if len(r.RawData) >= 0x4002 {
		bbTarget := len(r.RawData) - 0x4002
		expectedSum := r.RawData[bbTarget]
		if expectedSum != 0xFF && Checksum8(r.RawData[:bbTarget]) == expectedSum {
			curSum := Checksum8(newROM[:bbTarget])
			diff := (expectedSum - curSum) & 0xFF
			if diff != 0 && r.BootblockOffset > 0 {
				compPos := r.BootblockOffset - 1
				newROM[compPos] = (newROM[compPos] + diff) & 0xFF
			}
		}
	}

	r.RawData = newROM
	return nil
}

// ReplaceSystemBIOS recompresses updated System BIOS bytes, recalculates F-segment checksum,
// rebuilds the ROM container, and recalculates the 8-bit ROM checksum.
func (r *ROM) ReplaceSystemBIOS(newData []byte) error {
	if r.SystemModule == nil {
		return fmt.Errorf("no System BIOS module to replace")
	}
	return r.ReplaceModule(r.SystemModule.Name, newData)
}

var awardChipsetCodes = map[string][2]string{
	// SiS
	"A6IL": {"SiS 5600 Northbridge", "SiS 5595 Southbridge"},
	"A6IN": {"SiS 620 Northbridge", "SiS 5595 Southbridge"},
	"A6IS": {"SiS 630 Chipset", "SiS 960 Southbridge"},
	"A6IV": {"SiS 730 Chipset", "SiS 730 Southbridge"},
	"A5II": {"SiS 5597/5598 Chipset", "SiS 5597/5598 Southbridge"},
	"A5IH": {"SiS 5591/5592 Northbridge", "SiS 5595 Southbridge"},
	"A5IB": {"SiS 5571 Chipset", "SiS 5571 Southbridge"},
	"A5IA": {"SiS 5511/5512 Northbridge", "SiS 5513 Southbridge"},
	// Intel
	"A69K": {"Intel 440BX/ZX Northbridge", "Intel PIIX4E Southbridge"},
	"A69L": {"Intel 440LX/EX Northbridge", "Intel PIIX4 Southbridge"},
	"A69H": {"Intel 440FX Northbridge", "Intel PIIX3 Southbridge"},
	"A69M": {"Intel 440GX Northbridge", "Intel PIIX4E Southbridge"},
	"A67R": {"Intel 810/815 GMCH", "Intel ICH/ICH2 Southbridge"},
	"A69A": {"Intel 430TX Northbridge", "Intel PIIX4 Southbridge"},
	"A597": {"Intel 430VX Northbridge", "Intel PIIX3 Southbridge"},
	"A595": {"Intel 430HX Northbridge", "Intel PIIX3 Southbridge"},
	"A591": {"Intel 430FX Northbridge", "Intel PIIX Southbridge"},
	// VIA
	"A6LG": {"VIA Apollo Pro/Pro+ Northbridge", "VIA VT82C596/686 Southbridge"},
	"A6LJ": {"VIA Apollo Pro 133A Northbridge", "VIA VT82C686A Southbridge"},
	"A6LK": {"VIA Apollo Pro 133 Northbridge", "VIA VT82C686A Southbridge"},
	"A6LM": {"VIA Apollo Pro 133/133A Northbridge", "VIA VT82C596B/686A Southbridge"},
	"A6LR": {"VIA Apollo Pro 266 Northbridge", "VIA VT8233 Southbridge"},
	"A6LU": {"VIA KT133/KT133A Northbridge", "VIA VT82C686A/B Southbridge"},
	"A6LV": {"VIA KT266/KT266A Northbridge", "VIA VT8233 Southbridge"},
	"A5LE": {"VIA MVP3 Northbridge", "VIA VT82C586B/596 Southbridge"},
	"A5LD": {"VIA VP3 Northbridge", "VIA VT82C586B Southbridge"},
	"A5L9": {"VIA VP2/VPX Northbridge", "VIA VT82C586B Southbridge"},
	// ALi
	"A5KF": {"ALi Aladdin V Northbridge", "ALi M1543 Southbridge"},
	"A5KK": {"ALi Aladdin V Northbridge", "ALi M1543 Southbridge"},
	"A5KB": {"ALi Aladdin IV Northbridge", "ALi M1543 Southbridge"},
	"A6KI": {"ALi Aladdin Pro II Northbridge", "ALi M1543C Southbridge"},
}

// Chipset returns the human-readable Northbridge and Southbridge device names
// dynamically extracted from the BIOS POST ID banner string.
func (r *ROM) Chipset() (northbridge, southbridge string) {
	if r.AwardID == "" {
		return "Northbridge (Dev 0)", "Southbridge (Dev 1)"
	}

	tokens := strings.Split(r.AwardID, "-")
	if len(tokens) < 2 {
		return "Northbridge (Dev 0)", "Southbridge (Dev 1)"
	}

	for i := len(tokens) - 1; i >= 1; i-- {
		tok := tokens[i]
		if len(tok) >= 5 {
			if pair, ok := awardChipsetCodes[tok[1:5]]; ok {
				return pair[0], pair[1]
			}
		}
		if len(tok) >= 4 {
			if pair, ok := awardChipsetCodes[tok[:4]]; ok {
				return pair[0], pair[1]
			}
		}
	}

	var nameParts []string
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		if len(tok) >= 7 && (tok[0] == '1' || tok[0] == '2' || tok[0] == '6') {
			break
		}
		if isSuperIOToken(tok) {
			continue
		}
		nameParts = append(nameParts, tok)
	}

	if len(nameParts) > 0 {
		chip := strings.Join(nameParts, " ")
		return chip + " Northbridge", "Companion Southbridge (Dev 1)"
	}

	return "Northbridge (Dev 0)", "Southbridge (Dev 1)"
}

// isSuperIOToken reports whether a token matches common Super I/O chip designations.
func isSuperIOToken(s string) bool {
	allDigits := true
	for _, c := range s {
		if c < '0' || c > '9' {
			allDigits = false
			break
		}
	}
	if allDigits && len(s) >= 3 && len(s) <= 5 {
		return true
	}
	upper := strings.ToUpper(s)
	return strings.HasPrefix(upper, "ITE") || strings.HasPrefix(upper, "W83") || strings.HasPrefix(upper, "UMC") || strings.HasPrefix(upper, "SMC")
}

// ValidateChecksum verifies that the ROM container has valid checksums and structural layout invariants.
func (r *ROM) ValidateChecksum() bool {
	if len(r.RawData) == 0 {
		return false
	}
	if r.IsRaw {
		if len(r.RawData) >= 0x10000 {
			return Checksum8(r.RawData[len(r.RawData)-0x10000:]) == 0
		}
		return Checksum8(r.RawData) == 0
	}
	for _, m := range r.Modules {
		if !ValidateHeaderChecksum(m.HeaderBytes) {
			return false
		}
	}
	if r.SystemModule != nil {
		if len(r.SystemModule.Decompressed) >= 0x10000 {
			fSeg := r.SystemModule.Decompressed[len(r.SystemModule.Decompressed)-0x10000:]
			if Checksum8(fSeg) != 0 {
				return false
			}
		}
	}
	if r.hasContainerChecksum && len(r.RawData) >= 0x4002 {
		bbTarget := len(r.RawData) - 0x4002
		expectedSum := r.RawData[bbTarget]
		if Checksum8(r.RawData[:bbTarget]) != expectedSum {
			return false
		}
	}
	return true
}
