package schedule

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	loc := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 11, 28, 14, 0, 0, 0, loc) // a Saturday, 14:00
	day := func(m time.Month, d, h, mi int) time.Time { return time.Date(2026, m, d, h, mi, 0, 0, loc) }

	good := map[string]time.Time{
		"in 30m":            now.Add(30 * time.Minute),
		"in 2h":             now.Add(2 * time.Hour),
		"in 1h30m":          now.Add(90 * time.Minute),
		"in 2 hours":        now.Add(2 * time.Hour),
		"in 3 days":         now.AddDate(0, 0, 3),
		"+45 minutes":       now.Add(45 * time.Minute),
		"18:30":             day(11, 28, 18, 30),
		"9:00":              day(11, 29, 9, 0), // already past today: tomorrow
		"9":                 day(11, 29, 9, 0),
		"6pm":               day(11, 28, 18, 0),
		"6 pm":              day(11, 28, 18, 0),
		"12am":              day(11, 29, 0, 0),
		"12pm":              day(11, 29, 12, 0),
		"noon":              day(11, 29, 12, 0),
		"midnight":          day(11, 29, 0, 0),
		"tonight":           day(11, 28, 20, 0),
		"today 23:15":       day(11, 28, 23, 15),
		"tomorrow":          day(11, 29, 9, 0),
		"tomorrow 8am":      day(11, 29, 8, 0),
		"tomorrow at 7:45":  day(11, 29, 7, 45),
		"8am tomorrow":      day(11, 29, 8, 0),
		"tomorrow morning":  day(11, 29, 9, 0),
		"fri 18:30":         day(12, 4, 18, 30),
		"friday":            day(12, 4, 9, 0),
		"sat 20:00":         day(11, 28, 20, 0), // today, still ahead
		"sat 10:00":         day(12, 5, 10, 0),  // today but passed: next week
		"next monday 9am":   day(11, 30, 9, 0),
		"25 dec":            day(12, 25, 9, 0),
		"25 dec 00:00":      day(12, 25, 0, 0),
		"dec 25 at 7pm":     day(12, 25, 19, 0),
		"25th december":     day(12, 25, 9, 0),
		"1 jan":             time.Date(2027, 1, 1, 9, 0, 0, 0, loc),
		"10 nov":            time.Date(2027, 11, 10, 9, 0, 0, 0, loc), // passed this year
		"25/12 9:30":        day(12, 25, 9, 30),
		"25/12/2027":        time.Date(2027, 12, 25, 9, 0, 0, 0, loc),
		"2026-12-31 23:59":  day(12, 31, 23, 59),
		"dec 25 2027 10:00": time.Date(2027, 12, 25, 10, 0, 0, 0, loc),
	}
	for input, want := range good {
		got, err := Parse(input, now)
		if err != nil {
			t.Errorf("%q: unexpected error %v", input, err)
			continue
		}
		if !got.Equal(want) {
			t.Errorf("%q: got %s, want %s", input, got.Format(time.RFC1123), want.Format(time.RFC1123))
		}
	}

	bad := []string{"", "soon", "in 10s", "25:00", "13pm", "31 feb", "2026-11-01", "yesterday", "dec", "9 10", "today 10:00"}
	for _, input := range bad {
		if got, err := Parse(input, now); err == nil {
			t.Errorf("%q: expected an error, got %s", input, got)
		}
	}
}

func TestDescribe(t *testing.T) {
	now := time.Date(2026, 11, 28, 14, 0, 0, 0, time.UTC)
	cases := map[time.Time]string{
		time.Date(2026, 11, 28, 18, 30, 0, 0, time.UTC): "today 18:30",
		time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC):   "tomorrow 09:00",
		time.Date(2026, 12, 4, 18, 30, 0, 0, time.UTC):  "Fri 4 Dec 18:30",
		time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC):     "Fri 1 Jan 2027 00:00",
	}
	for when, want := range cases {
		if got := Describe(when, now); got != want {
			t.Errorf("Describe(%s) = %q, want %q", when, got, want)
		}
	}
}

func TestParseAndDescribeDuration(t *testing.T) {
	for in, want := range map[string]string{"8h": "8 hours", "2 days": "2 days", "1h 30m": "1 hour 30 minutes", "1w": "1 week", "90m": "1 hour 30 minutes"} {
		d, err := ParseDuration(in)
		if err != nil {
			t.Errorf("ParseDuration(%q): %v", in, err)
			continue
		}
		if got := DescribeDuration(d); got != want {
			t.Errorf("DescribeDuration(%q) = %q, want %q", in, got, want)
		}
	}
	if _, err := ParseDuration("soon"); err == nil {
		t.Error(`ParseDuration("soon") succeeded`)
	}
}
