package engine

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// isEmpty: nil, "" or only spaces.
func isEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	}
	return false
}

// toNumber reads a number from a JSON value (float64 or numeric string).
func toNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// round6 removes float noise like 0.30000000000000004.
func round6(f float64) float64 { return math.Round(f*1e6) / 1e6 }

var timeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// minutes reads HH:MM.
func minutes(v any) (int, bool) {
	s, ok := v.(string)
	if !ok || !timeRe.MatchString(s) {
		return 0, false
	}
	h, _ := strconv.Atoi(s[:2])
	m, _ := strconv.Atoi(s[3:])
	return h*60 + m, true
}

// durationHours is to − from in hours. Crossing midnight works (22:00 → 06:00 = 8).
func durationHours(from, to any) (float64, bool) {
	a, ok1 := minutes(from)
	b, ok2 := minutes(to)
	if !ok1 || !ok2 {
		return 0, false
	}
	d := b - a
	if d < 0 {
		d += 24 * 60
	}
	return round6(float64(d) / 60), true
}

func validDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

var alnumRe = regexp.MustCompile(`^[A-Za-z0-9 ./\-_#]*$`)
