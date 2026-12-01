// Package cronexpr parses standard five-field cron expressions and computes
// upcoming run times from a starting instant.
//
// The parser is deliberately strict: it accepts exactly five whitespace-separated
// fields (minute, hour, day-of-month, month, day-of-week). It supports the common
// syntaxes: `*`, `?` (treated as `*`), ranges `a-b`, lists `a,b,c`, steps `*/n`
// and `a-b/n`, and single values. Month and day-of-week names are accepted
// case-insensitively. Day-of-week uses 0-6 with 0 = Sunday; 7 is also accepted
// as Sunday, matching the widespread convention.
//
// The generator walks forward minute by minute. That is O(minutes) rather than
// O(1), but it keeps the matching logic small and obviously correct. A caller
// asking for years of future runs should batch the request rather than call
// Next repeatedly with a huge count.
package cronexpr

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is a parsed cron expression. The zero value is not usable; use Parse.
type Schedule struct {
	minutes  []bool // index 0..59
	hours    []bool // index 0..23
	days     []bool // index 1..31
	months   []bool // index 1..12
	weekdays []bool // index 0..6, 0 = Sunday
}

// Parse parses a standard five-field cron expression and returns a Schedule.
// It returns an error describing the first field that fails to parse.
func Parse(expr string) (*Schedule, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron: expected 5 fields, got %d", len(fields))
	}

	s := &Schedule{
		minutes:  make([]bool, 60),
		hours:    make([]bool, 24),
		days:     make([]bool, 32), // 1..31, index 0 unused
		months:   make([]bool, 13), // 1..12, index 0 unused
		weekdays: make([]bool, 7),
	}

	if err := parseField(fields[0], 0, 59, nil, s.minutes); err != nil {
		return nil, fmt.Errorf("cron: minute field: %w", err)
	}
	if err := parseField(fields[1], 0, 23, nil, s.hours); err != nil {
		return nil, fmt.Errorf("cron: hour field: %w", err)
	}
	if err := parseField(fields[2], 1, 31, nil, s.days); err != nil {
		return nil, fmt.Errorf("cron: day-of-month field: %w", err)
	}
	if err := parseField(fields[3], 1, 12, monthNames, s.months); err != nil {
		return nil, fmt.Errorf("cron: month field: %w", err)
	}
	if err := parseField(fields[4], 0, 6, weekdayNames, s.weekdays); err != nil {
		return nil, fmt.Errorf("cron: day-of-week field: %w", err)
	}

	return s, nil
}

// Next returns the next count run times strictly after start, in ascending order.
// It returns an error if count is negative. A count of zero returns an empty slice.
func (s *Schedule) Next(start time.Time, count int) ([]time.Time, error) {
	if count < 0 {
		return nil, errors.New("cron: count must not be negative")
	}
	if count == 0 {
		return []time.Time{}, nil
	}

	// Start at the next whole minute strictly after start. Truncating to the
	// minute and then adding one minute guarantees we never return start itself,
	// even when start is exactly on a matching minute.
	t := start.Truncate(time.Minute).Add(time.Minute)
	out := make([]time.Time, 0, count)

	// Bound the search so a schedule that matches nothing (for example
	// day-of-month 31 in February) cannot loop forever.
	limit := t.AddDate(8, 0, 0)
	for len(out) < count {
		if t.After(limit) {
			return nil, fmt.Errorf("cron: no match found within 8 years from %s", start.Format(time.RFC3339))
		}
		if s.matches(t) {
			out = append(out, t)
		}
		t = t.Add(time.Minute)
	}
	return out, nil
}

// matches reports whether t satisfies every field of the schedule.
func (s *Schedule) matches(t time.Time) bool {
	if !s.minutes[t.Minute()] {
		return false
	}
	if !s.hours[t.Hour()] {
		return false
	}
	if !s.months[int(t.Month())] {
		return false
	}

	// Standard cron semantics: the day fields are OR-ed when both are restricted,
	// and AND-ed when either is a wildcard. We detect a wildcard as "every value
	// in the field is allowed", which also covers `?` and `*/1`.
	domRestricted := !allTrue(s.days[1:])
	dowRestricted := !allTrue(s.weekdays)

	domMatch := s.days[t.Day()]
	dowMatch := s.weekdays[int(t.Weekday())]

	switch {
	case domRestricted && dowRestricted:
		return domMatch || dowMatch
	case domRestricted:
		return domMatch
	case dowRestricted:
		return dowMatch
	default:
		return true
	}
}

// allTrue reports whether every element of b is true.
func allTrue(b []bool) bool {
	for _, v := range b {
		if !v {
			return false
		}
	}
	return true
}

var monthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var weekdayNames = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

// parseField parses one cron field and marks the allowed values in out.
// out is indexed by the numeric value; for day-of-month and month the index
// space starts at 1, so out[0] is simply never set.
func parseField(field string, min, max int, names map[string]int, out []bool) error {
	if field == "" {
		return errors.New("empty field")
	}

	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return errors.New("empty list element")
		}
		if err := parsePart(part, min, max, names, out); err != nil {
			return err
		}
	}
	return nil
}

// parsePart parses a single list element: `*`, `?`, `a`, `a-b`, `*/n` or `a-b/n`.
func parsePart(part string, min, max int, names map[string]int, out []bool) error {
	// `?` is an alias for `*` used by Quartz-style day fields. Treating it as
	// a wildcard keeps the parser permissive without changing matching rules.
	if part == "*" || part == "?" {
		for i := min; i <= max; i++ {
			out[i] = true
		}
		return nil
	}

	step := 1
	base := part
	if idx := strings.IndexByte(part, '/'); idx >= 0 {
		base = part[:idx]
		stepStr := part[idx+1:]
		n, err := strconv.Atoi(stepStr)
		if err != nil {
			return fmt.Errorf("invalid step %q", stepStr)
		}
		if n <= 0 {
			return fmt.Errorf("step must be positive, got %d", n)
		}
		step = n
	}

	lo, hi := min, max
	if base != "*" && base != "?" {
		if idx := strings.IndexByte(base, '-'); idx >= 0 {
			loStr, hiStr := base[:idx], base[idx+1:]
			var err error
			lo, err = parseValue(loStr, names, min, max)
			if err != nil {
				return err
			}
			hi, err = parseValue(hiStr, names, min, max)
			if err != nil {
				return err
			}
			if lo > hi {
				return fmt.Errorf("range start %d greater than end %d", lo, hi)
			}
		} else {
			v, err := parseValue(base, names, min, max)
			if err != nil {
				return err
			}
			lo, hi = v, v
		}
	}

	for i := lo; i <= hi; i += step {
		out[i] = true
	}
	return nil
}

// parseValue turns a single token into an integer, consulting names when the
// token is a known month or weekday abbreviation. Day-of-week 7 is folded to 0
// so `sun` and `7` are interchangeable.
func parseValue(tok string, names map[string]int, min, max int) (int, error) {
	if tok == "" {
		return 0, errors.New("empty value")
	}
	if names != nil {
		if v, ok := names[strings.ToLower(tok)]; ok {
			return v, nil
		}
	}
	n, err := strconv.Atoi(tok)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", tok)
	}
	if max == 6 && n == 7 {
		n = 0
	}
	if n < min || n > max {
		return 0, fmt.Errorf("value %d out of range [%d,%d]", n, min, max)
	}
	return n, nil
}
