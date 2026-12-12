// Package schedule understands when a scheduled message should be sent.
package schedule

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Examples is shown wherever the user types a time.
const Examples = "9:00, 6pm, tomorrow 8am, in 2h, fri 18:30, 25 dec 9:00"

// defaultHour is used when only a day is given ("tomorrow").
const defaultHour = 9

var (
	relativeRe = regexp.MustCompile(`^\+?(?:in\s+)?((?:\d+\s*[a-z]+\s*)+)$`)
	partRe     = regexp.MustCompile(`(\d+)\s*([a-z]+)`)
	clockRe    = regexp.MustCompile(`^(\d{1,2})(?:[:.](\d{2}))?\s*(am|pm)?$`)
	isoDateRe  = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	slashRe    = regexp.MustCompile(`^(\d{1,2})[/.](\d{1,2})(?:[/.](\d{2,4}))?$`)
	numberRe   = regexp.MustCompile(`^\d{1,4}$`)
)

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "weds": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thur": time.Thursday, "thurs": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

var months = map[string]time.Month{
	"jan": time.January, "january": time.January,
	"feb": time.February, "february": time.February,
	"mar": time.March, "march": time.March,
	"apr": time.April, "april": time.April,
	"may": time.May,
	"jun": time.June, "june": time.June,
	"jul": time.July, "july": time.July,
	"aug": time.August, "august": time.August,
	"sep": time.September, "sept": time.September, "september": time.September,
	"oct": time.October, "october": time.October,
	"nov": time.November, "november": time.November,
	"dec": time.December, "december": time.December,
}

// Parse turns what the user typed into the moment to send, which must be in
// the future. It understands relative times ("in 2h", "in 1h30m", "in 3
// days"), clock times ("9", "9:30", "6pm", "21:00", "noon"), days ("today",
// "tomorrow", "fri"), and dates ("25 dec", "dec 25 2027", "25/12",
// "2026-12-25"), in any order, with an optional "at". A clock time alone
// means its next occurrence; a day alone means 9:00 that day. Dates written
// with slashes are day/month.
func Parse(input string, now time.Time) (time.Time, error) {
	text := strings.ToLower(strings.TrimSpace(input))
	text = strings.NewReplacer(",", " ").Replace(text)
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return time.Time{}, fmt.Errorf("say when, e.g. %s", Examples)
	}

	if m := relativeRe.FindStringSubmatch(text); m != nil {
		if d, ok := parseDuration(m[1]); ok {
			if d < time.Minute {
				return time.Time{}, fmt.Errorf("pick a time at least a minute from now")
			}
			return now.Add(d).Truncate(time.Second), nil
		}
	}

	tokens := strings.Fields(text)
	var (
		hour, minute     = -1, 0
		day              time.Time // a specific date
		weekday          = -1
		dayOffset        = -1 // today = 0, tomorrow = 1
		explicitYear     bool
		month            time.Month
		dayOfMonth, year int
	)
	setClock := func(h, m int) error {
		if hour >= 0 {
			return fmt.Errorf("two times given")
		}
		hour, minute = h, m
		return nil
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		// "9 pm" written with a space.
		if i+1 < len(tokens) && (tokens[i+1] == "am" || tokens[i+1] == "pm") && clockRe.MatchString(tok) {
			tok += tokens[i+1]
			i++
		}
		switch {
		case tok == "at" || tok == "on" || tok == "the" || tok == "next" || tok == "this":
		case tok == "today" || tok == "tonight":
			dayOffset = 0
			if tok == "tonight" && hour < 0 {
				_ = setClock(20, 0)
			}
		case tok == "tomorrow" || tok == "tmrw" || tok == "tmr" || tok == "tom":
			dayOffset = 1
		case tok == "noon" || tok == "midday":
			if err := setClock(12, 0); err != nil {
				return time.Time{}, err
			}
		case tok == "midnight":
			if err := setClock(0, 0); err != nil {
				return time.Time{}, err
			}
			if dayOffset < 0 && weekday < 0 && day.IsZero() && month == 0 {
				dayOffset = 1
			}
		case tok == "morning" || tok == "evening" || tok == "afternoon":
			if hour < 0 {
				_ = setClock(map[string]int{"morning": 9, "afternoon": 14, "evening": 18}[tok], 0)
			}
		case weekdayOf(tok) >= 0:
			weekday = weekdayOf(tok)
		case monthOf(tok) != 0:
			month = monthOf(tok)
			// "dec 25" or "dec 25 2027"
			if i+1 < len(tokens) && numberRe.MatchString(strings.TrimRight(tokens[i+1], "stndrh")) && dayOfMonth == 0 {
				n, _ := strconv.Atoi(strings.TrimRight(tokens[i+1], "stndrh"))
				if n >= 1 && n <= 31 {
					dayOfMonth = n
					i++
				}
			}
			if i+1 < len(tokens) && len(tokens[i+1]) == 4 && numberRe.MatchString(tokens[i+1]) {
				year, _ = strconv.Atoi(tokens[i+1])
				explicitYear = true
				i++
			}
		case isoDateRe.MatchString(tok):
			m := isoDateRe.FindStringSubmatch(tok)
			y, _ := strconv.Atoi(m[1])
			mo, _ := strconv.Atoi(m[2])
			d, _ := strconv.Atoi(m[3])
			var err error
			if day, err = makeDate(y, mo, d, now.Location()); err != nil {
				return time.Time{}, err
			}
		case slashRe.MatchString(tok):
			m := slashRe.FindStringSubmatch(tok)
			d, _ := strconv.Atoi(m[1])
			mo, _ := strconv.Atoi(m[2])
			y := 0
			if m[3] != "" {
				y, _ = strconv.Atoi(m[3])
				if y < 100 {
					y += 2000
				}
			}
			if y == 0 {
				month, dayOfMonth = time.Month(mo), d
				if mo < 1 || mo > 12 {
					return time.Time{}, fmt.Errorf("%q isn't a date (use day/month)", tok)
				}
			} else {
				var err error
				if day, err = makeDate(y, mo, d, now.Location()); err != nil {
					return time.Time{}, err
				}
			}
		case clockRe.MatchString(tok) && (strings.ContainsAny(tok, ":.") || strings.HasSuffix(tok, "m") || !nextIsMonth(tokens, i)):
			// A plain number before a month ("25 dec") is a day, not a time.
			m := clockRe.FindStringSubmatch(tok)
			h, _ := strconv.Atoi(m[1])
			mi := 0
			if m[2] != "" {
				mi, _ = strconv.Atoi(m[2])
			}
			switch m[3] {
			case "am":
				if h < 1 || h > 12 {
					return time.Time{}, fmt.Errorf("%q isn't a time", tok)
				}
				if h == 12 {
					h = 0
				}
			case "pm":
				if h < 1 || h > 12 {
					return time.Time{}, fmt.Errorf("%q isn't a time", tok)
				}
				if h != 12 {
					h += 12
				}
			}
			if h > 23 || mi > 59 {
				return time.Time{}, fmt.Errorf("%q isn't a time", tok)
			}
			if err := setClock(h, mi); err != nil {
				return time.Time{}, err
			}
		case numberRe.MatchString(strings.TrimRight(tok, "stndrh")) && nextIsMonth(tokens, i):
			n, _ := strconv.Atoi(strings.TrimRight(tok, "stndrh"))
			dayOfMonth = n
		case len(tok) == 4 && numberRe.MatchString(tok) && month != 0:
			year, _ = strconv.Atoi(tok)
			explicitYear = true
		default:
			return time.Time{}, fmt.Errorf("didn't understand %q; try e.g. %s", tok, Examples)
		}
	}

	loc := now.Location()
	if month != 0 {
		if dayOfMonth == 0 {
			return time.Time{}, fmt.Errorf("which day of %s?", month)
		}
		y := now.Year()
		if explicitYear {
			y = year
		}
		var err error
		if day, err = makeDate(y, int(month), dayOfMonth, loc); err != nil {
			return time.Time{}, err
		}
		if !explicitYear && endOfDay(day).Before(now) {
			day = day.AddDate(1, 0, 0)
		}
	}

	h, mi := hour, minute
	if h < 0 {
		h, mi = defaultHour, 0
	}
	switch {
	case !day.IsZero():
		// a date
	case dayOffset >= 0:
		day = midnight(now).AddDate(0, 0, dayOffset)
	case weekday >= 0:
		day = midnight(now)
		for int(day.Weekday()) != weekday {
			day = day.AddDate(0, 0, 1)
		}
		// This weekday, but the time already passed: next week.
		if at(day, h, mi).Before(now) {
			day = day.AddDate(0, 0, 7)
		}
	case hour >= 0:
		// Only a time: its next occurrence.
		day = midnight(now)
		if !at(day, h, mi).After(now) {
			day = day.AddDate(0, 0, 1)
		}
	default:
		return time.Time{}, fmt.Errorf("say when, e.g. %s", Examples)
	}

	when := at(day, h, mi)
	if !when.After(now) {
		return time.Time{}, fmt.Errorf("%s is in the past", Describe(when, now))
	}
	return when, nil
}

// Describe shows a send time briefly, relative to now: "today 18:30",
// "tomorrow 09:00", "Fri 5 Dec 18:30", or with the year when it differs.
func Describe(t, now time.Time) string {
	clock := t.Format("15:04")
	today := midnight(now)
	switch midnight(t).Sub(today).Hours() / 24 {
	case 0:
		return "today " + clock
	case 1:
		return "tomorrow " + clock
	case -1:
		return "yesterday " + clock
	}
	if t.Year() != now.Year() {
		return t.Format("Mon 2 Jan 2006 15:04")
	}
	return t.Format("Mon 2 Jan 15:04")
}

func parseDuration(text string) (time.Duration, bool) {
	var total time.Duration
	parts := partRe.FindAllStringSubmatch(text, -1)
	if len(parts) == 0 {
		return 0, false
	}
	for _, p := range parts {
		n, err := strconv.Atoi(p[1])
		if err != nil {
			return 0, false
		}
		var unit time.Duration
		switch p[2] {
		case "s", "sec", "secs", "second", "seconds":
			unit = time.Second
		case "m", "min", "mins", "minute", "minutes":
			unit = time.Minute
		case "h", "hr", "hrs", "hour", "hours":
			unit = time.Hour
		case "d", "day", "days":
			unit = 24 * time.Hour
		case "w", "wk", "wks", "week", "weeks":
			unit = 7 * 24 * time.Hour
		default:
			return 0, false
		}
		total += time.Duration(n) * unit
	}
	return total, true
}

func weekdayOf(tok string) int {
	if d, ok := weekdays[tok]; ok {
		return int(d)
	}
	return -1
}

func monthOf(tok string) time.Month {
	return months[tok]
}

func nextIsMonth(tokens []string, i int) bool {
	return i+1 < len(tokens) && monthOf(tokens[i+1]) != 0
}

func makeDate(y, m, d int, loc *time.Location) (time.Time, error) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc)
	if m < 1 || m > 12 || t.Day() != d {
		return time.Time{}, fmt.Errorf("%d-%02d-%02d isn't a date", y, m, d)
	}
	return t, nil
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func endOfDay(t time.Time) time.Time {
	return midnight(t).AddDate(0, 0, 1).Add(-time.Nanosecond)
}

func at(day time.Time, h, m int) time.Time {
	y, mo, d := day.Date()
	return time.Date(y, mo, d, h, m, 0, 0, day.Location())
}

// ParseDuration reads a length of time such as "30m", "8h", "2 days" or
// "1h 30m".
func ParseDuration(text string) (time.Duration, error) {
	d, ok := parseDuration(strings.ToLower(strings.TrimSpace(text)))
	if !ok || d <= 0 {
		return 0, fmt.Errorf("%q is not a length of time", text)
	}
	return d, nil
}

// DescribeDuration says a length of time in words: "8 hours", "1 week",
// "1 day 6 hours", "45 minutes".
func DescribeDuration(d time.Duration) string {
	units := []struct {
		name string
		size time.Duration
	}{{"week", 7 * 24 * time.Hour}, {"day", 24 * time.Hour}, {"hour", time.Hour}, {"minute", time.Minute}}
	var parts []string
	for _, u := range units {
		if n := int(d / u.size); n > 0 && len(parts) < 2 {
			word := u.name
			if n != 1 {
				word += "s"
			}
			parts = append(parts, fmt.Sprintf("%d %s", n, word))
			d -= time.Duration(n) * u.size
		}
	}
	if len(parts) == 0 {
		return "less than a minute"
	}
	return strings.Join(parts, " ")
}
