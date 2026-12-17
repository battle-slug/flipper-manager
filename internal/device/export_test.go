package device

import "time"

// SetWallClock replaces the clock on the wall, which goes on while the Mac
// sleeps. Call it before Run.
func (s *Service) SetWallClock(now func() time.Time) { s.wallClock = now }
