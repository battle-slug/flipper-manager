package device

import (
	"strings"
	"testing"
)

func TestFirmware151IsTested(t *testing.T) {
	if got := checkFirmware("1.5.1"); got != firmwareTested {
		t.Errorf("checkFirmware(1.5.1) = %d, want tested", got)
	}
}

func TestFirmwareBefore151IsTooOld(t *testing.T) {
	for _, version := range []string{
		"1.5.0", "1.5.0-rc", "1.4.3-rc", "1.4.10", "0.104.0", "0.64.4",
		"1.5", "1", "0", // what is missing counts as 0
		"1.5.0.2026", "1.5-rc", "1.x", "01.04.03",
		"0." + strings.Repeat("9", 100_000) + ".1",
		"1.5." + strings.Repeat("0", 100_000),
	} {
		if got := checkFirmware(version); got != firmwareTooOld {
			t.Errorf("checkFirmware(%.20s) = %d, want too old", version, got)
		}
	}
}

func TestOtherFirmwareIsUntested(t *testing.T) {
	for _, version := range []string{
		"1.5.1-rc", "1.5.1.2026", "1.5.01", "1.5.2", "1.10.0", "1.6", "2.0", "10",
		"", " 1.5.1", "unlshd-080", "dev", "v1.4.0", "-1.0", ".1.4", "\x00", "\xff1.4", "١.٤",
		strings.Repeat("9", 100_000),
		"1.5." + strings.Repeat("9", 100_000),
		"1.5.18446744073709551616", // 0 if it wrapped around
		strings.Repeat("x", 100_000),
	} {
		if got := checkFirmware(version); got != firmwareUntested {
			t.Errorf("checkFirmware(%.20q) = %d, want untested", version, got)
		}
	}
}
