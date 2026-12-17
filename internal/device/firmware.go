package device

import (
	"regexp"
	"slices"
	"strconv"
)

// firmwareCheck says whether the manager works with a firmware version.
type firmwareCheck int

const (
	firmwareUntested firmwareCheck = iota // newer or not official, so it may work
	firmwareTested
	firmwareTooOld // has no way to close apps, or was never tried
)

// versionNumber finds the number that a version starts with.
var versionNumber = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// checkFirmware compares a version with 1.5.1. It may be any text.
func checkFirmware(version string) firmwareCheck {
	if version == "1.5.1" {
		return firmwareTested
	}
	parts := versionNumber.FindStringSubmatch(version)
	if parts == nil {
		return firmwareUntested
	}
	var number [3]uint64
	for i := range number {
		// The error changes nothing: a missing part gives 0, and one that is too
		// long gives the highest number.
		number[i], _ = strconv.ParseUint(parts[i+1], 10, 64)
	}
	if slices.Compare(number[:], []uint64{1, 5, 1}) < 0 {
		return firmwareTooOld
	}
	return firmwareUntested
}
