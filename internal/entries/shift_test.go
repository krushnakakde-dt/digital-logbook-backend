package entries

import (
	"testing"
	"time"
)

func TestCurrentShift(t *testing.T) {
	shifts := []shiftRow{
		{ID: 1, Code: "1", Start: "06:00", End: "14:00", Active: true},
		{ID: 2, Code: "2", Start: "14:00", End: "22:00", Active: true},
		{ID: 3, Code: "3", Start: "22:00", End: "06:00", Active: true},
	}
	at := func(s string) time.Time {
		tm, _ := time.Parse("2006-01-02 15:04", s)
		return tm
	}
	cases := []struct {
		now, code, date string
	}{
		{"2026-12-02 06:00", "1", "2026-12-02"},
		{"2026-12-02 13:59", "1", "2026-12-02"},
		{"2026-12-02 14:00", "2", "2026-12-02"},
		{"2026-12-02 22:30", "3", "2026-12-02"},
		{"2026-12-03 02:00", "3", "2026-12-02"}, // night shift belongs to the day it started
		{"2026-12-03 05:59", "3", "2026-12-02"},
	}
	for _, c := range cases {
		s, d := currentShift(shifts, at(c.now))
		if s == nil || s.Code != c.code || d != c.date {
			t.Errorf("%s: want shift %s on %s, got %+v %s", c.now, c.code, c.date, s, d)
		}
	}
}
