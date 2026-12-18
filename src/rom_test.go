package reward

import (
	"errors"
	"testing"
)

func TestChipsetDetection(t *testing.T) {
	tests := []struct {
		name       string
		awardID    string
		expectedNB string
		expectedSB string
	}{
		{
			name:       "Chaintech 6SSA2 SiS 5600",
			awardID:    "06/04/1999-SiS-5600-8661-2A6ILC3AC-00",
			expectedNB: "SiS 5600 Northbridge",
			expectedSB: "SiS 5595 Southbridge",
		},
		{
			name:       "Freetech Flexus P6F99 SiS 5600",
			awardID:    "02/04/1999-SiS-5600-2A6ILF2AC-00",
			expectedNB: "SiS 5600 Northbridge",
			expectedSB: "SiS 5595 Southbridge",
		},
		{
			name:       "Intel 440BX",
			awardID:    "10/22/1998-i440BX-W977-2A69KB09C-00",
			expectedNB: "Intel 440BX/ZX Northbridge",
			expectedSB: "Intel PIIX4E Southbridge",
		},
		{
			name:       "ALi Aladdin V",
			awardID:    "10/13/1999-ALADDIN5-2A5KKC39C-00",
			expectedNB: "ALi Aladdin V Northbridge",
			expectedSB: "ALi M1543 Southbridge",
		},
		{
			name:       "VIA MVP3",
			awardID:    "03/12/1999-MVP3-586B-ITE-2A5LEC39C-00",
			expectedNB: "VIA MVP3 Northbridge",
			expectedSB: "VIA VT82C586B/596 Southbridge",
		},
		{
			name:       "VIA Apollo Pro 133A (694X/686A)",
			awardID:    "08/10/2000-694X-686A-2A6LJC3AC-00",
			expectedNB: "VIA Apollo Pro 133A Northbridge",
			expectedSB: "VIA VT82C686A Southbridge",
		},
		{
			name:       "Intel 430VX",
			awardID:    "10/22/1997-i430VX-2A597A1AC-00",
			expectedNB: "Intel 430VX Northbridge",
			expectedSB: "Intel PIIX3 Southbridge",
		},
		{
			name:       "Intel 440LX",
			awardID:    "05/12/1998-i440LX-2A69LA1AC-00",
			expectedNB: "Intel 440LX/EX Northbridge",
			expectedSB: "Intel PIIX4 Southbridge",
		},
		{
			name:       "Unknown chipset code with POST name tokens",
			awardID:    "01/01/2000-CustomChip-999-2A999C3AC-00",
			expectedNB: "CustomChip Northbridge",
			expectedSB: "Companion Southbridge (Dev 1)",
		},
		{
			name:       "Empty Award ID fallback",
			awardID:    "",
			expectedNB: "Northbridge (Dev 0)",
			expectedSB: "Southbridge (Dev 1)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &ROM{AwardID: tt.awardID}
			nb, sb := r.Chipset()
			if nb != tt.expectedNB {
				t.Errorf("NB mismatch: got %q, want %q", nb, tt.expectedNB)
			}
			if sb != tt.expectedSB {
				t.Errorf("SB mismatch: got %q, want %q", sb, tt.expectedSB)
			}
		})
	}
}

func TestROMTypedErrors(t *testing.T) {
	_, err := Parse(make([]byte, 32768))
	if err == nil || !errors.Is(err, ErrLegacySub64KB) {
		t.Errorf("expected ErrLegacySub64KB for 32KB buffer, got %v", err)
	}

	_, err = Parse(make([]byte, 100000))
	if err == nil || !errors.Is(err, ErrUnsupportedSize) {
		t.Errorf("expected ErrUnsupportedSize for 100KB buffer, got %v", err)
	}

	_, err = Parse(make([]byte, 65536))
	if err == nil || !errors.Is(err, ErrNonAwardBIOS) {
		t.Errorf("expected ErrNonAwardBIOS for blank 64KB image, got %v", err)
	}
}
