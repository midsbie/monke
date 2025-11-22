package tui

import (
	"testing"
	"time"
)

func TestHumanDuration(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		// Basic / sub-second rounding
		{name: "zero", d: 0, want: "0.0s"},
		{name: "subSecond_rounds_down_to_zero", d: 40 * time.Millisecond, want: "0.0s"},
		{name: "subSecond_rounds_up_to_tenth", d: 51 * time.Millisecond, want: "0.1s"},
		{name: "subSecond_near_tenth", d: 95 * time.Millisecond, want: "0.1s"},
		{name: "subSecond_999ms", d: 999 * time.Millisecond, want: "1.0s"},

		// Around 1 minute boundary
		{name: "belowMinute_rounds_down", d: 59*time.Second + 949*time.Millisecond, want: "59.9s"},
		// This is the case described in the comment: 59.96s ⇒ 1m0.0s
		{name: "minute_boundary_rounds_from_59_95", d: 59*time.Second + 950*time.Millisecond, want: "1m0.0s"},
		{name: "minute_boundary_rounds_from_59_96", d: 59*time.Second + 960*time.Millisecond, want: "1m0.0s"},
		{name: "exact_minute", d: 1 * time.Minute, want: "1m0.0s"},
		{name: "one_minute_plus_seconds", d: 1*time.Minute + 2100*time.Millisecond, want: "1m2.1s"},

		// Around 1 hour boundary
		{name: "belowHour_rounds_down", d: 59*time.Minute + 59*time.Second + 949*time.Millisecond, want: "59m59.9s"},
		{name: "hour_boundary_rounds_from_3599_95", d: 59*time.Minute + 59*time.Second + 950*time.Millisecond, want: "1h0m0.0s"},
		{name: "exact_hour", d: 1 * time.Hour, want: "1h0m0.0s"},

		// General hour+ cases
		{name: "hour_minute_second", d: time.Hour + 2*time.Minute + 3400*time.Millisecond, want: "1h2m3.4s"},
		{name: "multi_hour", d: 10*time.Hour + 5*time.Minute + 12340*time.Millisecond, want: "10h5m12.3s"},

		// Negative durations: define and lock in current behavior
		{name: "negative_short", d: -1500 * time.Millisecond, want: "-1.5s"},
		{name: "negative_long", d: -(time.Minute + 2500*time.Millisecond), want: "-62.5s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HumanDuration(tt.d)
			if got != tt.want {
				t.Errorf("HumanDuration(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}
