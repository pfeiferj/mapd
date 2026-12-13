package maps

import (
	"math"
	"testing"
	"time"
)

func TestConditionalWeekRollover(t *testing.T) {
	// Local midnight is still Sunday in UTC.
	midnight := time.Date(2026, 7, 13, 0, 0, 0, 0, time.FixedZone("local", 2*3600))
	rules := ParseConditionalSpeeds("72 @ (Mo); 36 @ (Su 23:30-00:30); 18 @ (Mo 00:10-00:15)")
	for _, tc := range []struct {
		minute int
		want   float64
	}{
		{-31, 0},
		{-30, 10},
		{-1, 10},
		{0, 10},
		{9, 10},
		{10, 5},
		{14, 5},
		{15, 10},
		{29, 10},
		{30, 20},
	} {
		at := midnight.Add(time.Duration(tc.minute) * time.Minute)
		if got := ConditionalSpeedAt(rules, at); !(math.Abs(got-tc.want) < 1e-4) {
			t.Errorf("%v: got %g m/s, want %g", at, got, tc.want)
		}
	}
}

func TestConditionalEndOfDay(t *testing.T) {
	rules := ParseConditionalSpeeds("36 @ (Mo 00:00-24:00)")
	start := mondayAt(0, 0)
	for _, offset := range []time.Duration{-time.Second, 0, 24*time.Hour - time.Second, 24 * time.Hour} {
		at := start.Add(offset)
		active := offset >= 0 && offset < 24*time.Hour
		if got := ConditionalSpeedAt(rules, at); (got > 0) != active {
			t.Errorf("%v: got %g m/s, want active=%t", at, got, active)
		}
	}
}

func TestInvalidConditionCannotOverrideLimit(t *testing.T) {
	for _, tc := range []struct{ name, condition string }{
		{"blank", "(   )"},
		{"missing closing parenthesis", "(Mo 07:00-09:00"},
		{"missing opening parenthesis", "Mo 07:00-09:00)"},
		{"unknown day", "(Mo,Xx 07:00-09:00)"},
		{"bad second interval", "(Mo 07:00-09:00,12:60-13:00)"},
		{"unsupported holiday exception", "(Mo 07:00-09:00; PH off)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rules := ParseConditionalSpeeds("36 @ (Mo); 72 @ " + tc.condition)
			got := ConditionalSpeedAt(rules, mondayAt(8, 0))
			if len(rules) != 1 || !(math.Abs(got-10) < 1e-4) {
				t.Errorf("%q: got %d rules and %g m/s, want only the original 10 m/s rule", tc.condition, len(rules), got)
			}
		})
	}
}
