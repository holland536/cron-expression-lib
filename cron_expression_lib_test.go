package cronexpr

import (
	"testing"
	"time"
)

// fixed returns a time with the given wall-clock fields in UTC. Tests never
// depend on the host clock; every timestamp is constructed explicitly.
func fixed(year int, month time.Month, day, hour, min int) time.Time {
	return time.Date(year, month, day, hour, min, 0, 0, time.UTC)
}

func TestParseRejectsWrongFieldCount(t *testing.T) {
	for _, expr := range []string{"", "* * * *", "* * * * * *"} {
		if _, err := Parse(expr); err == nil {
			t.Fatalf("Parse(%q) succeeded, want error", expr)
		}
	}
}

func TestParseRejectsOutOfRange(t *testing.T) {
	cases := []string{
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * 32 * *",
		"* * * 13 *",
		"* * * * 8",
	}
	for _, expr := range cases {
		if _, err := Parse(expr); err == nil {
			t.Fatalf("Parse(%q) succeeded, want range error", expr)
		}
	}
}

func TestParseRejectsBadStep(t *testing.T) {
	for _, expr := range []string{"*/0 * * * *", "*/x * * * *", "1-5/-1 * * * *"} {
		if _, err := Parse(expr); err == nil {
			t.Fatalf("Parse(%q) succeeded, want step error", expr)
		}
	}
}

func TestNextEveryMinute(t *testing.T) {
	s, err := Parse("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2024, time.January, 1, 0, 1),
		fixed(2024, time.January, 1, 0, 2),
		fixed(2024, time.January, 1, 0, 3),
	}
	if len(got) != len(want) {
		t.Fatalf("got %d times, want %d", len(got), len(want))
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextStrictlyAfterStart(t *testing.T) {
	s, err := Parse("0 12 * * *")
	if err != nil {
		t.Fatal(err)
	}
	// start is exactly on a matching minute; the first result must be the
	// following day, not start itself.
	start := fixed(2024, time.March, 10, 12, 0)
	got, err := s.Next(start, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := fixed(2024, time.March, 11, 12, 0)
	if !got[0].Equal(want) {
		t.Errorf("got %s, want %s", got[0], want)
	}
}

func TestNextStep(t *testing.T) {
	s, err := Parse("*/15 * * * *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2024, time.January, 1, 0, 15),
		fixed(2024, time.January, 1, 0, 30),
		fixed(2024, time.January, 1, 0, 45),
		fixed(2024, time.January, 1, 1, 0),
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextWeekdayName(t *testing.T) {
	s, err := Parse("30 9 * * mon")
	if err != nil {
		t.Fatal(err)
	}
	// 2024-01-01 is a Monday.
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2024, time.January, 1, 9, 30),
		fixed(2024, time.January, 8, 9, 30),
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextMonthNameAndDay(t *testing.T) {
	s, err := Parse("0 0 1 jan *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2025, time.January, 1, 0, 0),
		fixed(2026, time.January, 1, 0, 0),
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextDayOfMonthOrDayOfWeek(t *testing.T) {
	// Both day fields are restricted, so cron ORs them. On 2024-01-01,
	// day-of-month 15 is not yet true but day-of-week Monday is, so the next
	// run is 2024-01-01 itself (after start).
	s, err := Parse("0 0 15 * mon")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2023, time.December, 31, 23, 59)
	got, err := s.Next(start, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2024, time.January, 1, 0, 0),  // Monday
		fixed(2024, time.January, 8, 0, 0),  // Monday
		fixed(2024, time.January, 15, 0, 0), // 15th
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextDayOfMonthAndWildcardWeekday(t *testing.T) {
	s, err := Parse("0 0 31 * *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{
		fixed(2024, time.January, 31, 0, 0),
		fixed(2024, time.March, 31, 0, 0),
		fixed(2024, time.May, 31, 0, 0),
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestNextNoMatchWithinHorizon(t *testing.T) {
	// February never has 31 days, so this schedule can never fire.
	s, err := Parse("0 0 31 2 *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	if _, err := s.Next(start, 1); err == nil {
		t.Fatal("Next succeeded, want no-match error")
	}
}

func TestNextNegativeAndZeroCount(t *testing.T) {
	s, err := Parse("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	if _, err := s.Next(start, -1); err == nil {
		t.Fatal("Next(-1) succeeded, want error")
	}
	got, err := s.Next(start, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Next(0) returned %d times, want 0", len(got))
	}
}

func TestParseQuestionMarkAsWildcard(t *testing.T) {
	s, err := Parse("0 0 ? * ?")
	if err != nil {
		t.Fatal(err)
	}
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := fixed(2024, time.January, 2, 0, 0)
	if !got[0].Equal(want) {
		t.Errorf("got %s, want %s", got[0], want)
	}
}

func TestParseSundayAsSeven(t *testing.T) {
	s, err := Parse("0 0 * * 7")
	if err != nil {
		t.Fatal(err)
	}
	// 2024-01-07 is a Sunday.
	start := fixed(2024, time.January, 1, 0, 0)
	got, err := s.Next(start, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := fixed(2024, time.January, 7, 0, 0)
	if !got[0].Equal(want) {
		t.Errorf("got %s, want %s", got[0], want)
	}
}
