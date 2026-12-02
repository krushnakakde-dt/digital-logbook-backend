package entries

import "time"

// currentShift finds the shift running at `now` (already in the plant time zone)
// and its shift date. A shift that crosses midnight belongs to the day it started:
// at 02:00, shift 22:00–06:00 is still the previous day's shift.
func currentShift(shifts []shiftRow, now time.Time) (*shiftRow, string) {
	hm := now.Format("15:04")
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	for i := range shifts {
		s := &shifts[i]
		if !s.Active {
			continue
		}
		if s.Start < s.End {
			if hm >= s.Start && hm < s.End {
				return s, today
			}
			continue
		}
		// crosses midnight
		if hm >= s.Start {
			return s, today
		}
		if hm < s.End {
			return s, yesterday
		}
	}
	return nil, today
}
