// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"testing"
	"time"
)

// allWithin generates every occurrence of r, and fails the test instead of
// hanging forever when the iterator never terminates.
func allWithin(t *testing.T, r *RRule) []time.Time {
	t.Helper()

	done := make(chan []time.Time, 1)
	go func() {
		done <- r.All()
	}()

	select {
	case value := <-done:
		return value
	case <-time.After(5 * time.Second):
		t.Fatalf("iterator for %q did not terminate", r.OrigOptions.String())
		return nil
	}
}

func parseRule(t *testing.T, rule string) *RRule {
	t.Helper()

	opt, err := StrToROption(rule)
	if err != nil {
		t.Fatalf("StrToROption(%q) returned %v", rule, err)
	}
	r, err := NewRRule(*opt)
	if err != nil {
		t.Fatalf("NewRRule(%q) returned %v", rule, err)
	}
	return r
}

// A rule whose BYHOUR/BYMINUTE/BYSECOND can never be satisfied used to leave
// the sub-daily stepping loops spinning forever, because nothing except a
// filter hit could end them. Such a rule has no occurrences at all: the
// iterator must simply report the end of the recurrence set.
func TestUnsatisfiableSubDailyRulesTerminateEmpty(t *testing.T) {
	cases := []struct {
		name    string
		rule    string
		dtstart time.Time
	}{
		{
			// A 32-minute step from :15 only lands on minutes ≡ 3 (mod 4), so neither
			// BYMINUTE=0 nor BYMINUTE=32 can ever match.
			name:    "minutely interval misses every byminute",
			rule:    "FREQ=MINUTELY;INTERVAL=32;BYHOUR=9,10,11,12,13,14,15;BYMINUTE=0,32;BYSECOND=0",
			dtstart: time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC),
		},
		{
			name:    "hourly interval never reaches byhour",
			rule:    "FREQ=HOURLY;INTERVAL=24;BYHOUR=9",
			dtstart: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
		},
		{
			name:    "secondly interval never reaches bysecond",
			rule:    "FREQ=SECONDLY;INTERVAL=120;BYSECOND=5",
			dtstart: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
		},
		{
			// Both fields do occur on their own: the 90-minute lattice visits hour 9
			// (at 09:45) and minute 15 (at 08:15, 11:15, …). They never hold at the
			// same instant, though — hour 9 only ever arrives at :45 — so a bound that
			// only looked at one field would answer this rule wrongly.
			name:    "combination of individually reachable fields is unreachable",
			rule:    "FREQ=MINUTELY;INTERVAL=90;BYHOUR=9;BYMINUTE=15",
			dtstart: time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC),
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			r := parseRule(t, c.rule)
			r.DTStart(c.dtstart)

			if value := allWithin(t, r); len(value) != 0 {
				t.Errorf("get %v, want no occurrences", value)
			}
		})
	}
}

// The same rules anchored where the step does hit the filters must keep
// producing occurrences: the bound only cuts off rules that can never match.
func TestReachableSubDailyRulesStillProduce(t *testing.T) {
	cases := []struct {
		name    string
		rule    string
		dtstart time.Time
		until   time.Time
		want    []time.Time
	}{
		{
			name:    "minutely reaching byminute",
			rule:    "FREQ=MINUTELY;INTERVAL=32;BYHOUR=9,10,11,12,13,14,15;BYMINUTE=0,32;BYSECOND=0",
			dtstart: time.Date(2026, 11, 30, 9, 16, 0, 0, time.UTC),
			until:   time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 30, 13, 0, 0, 0, time.UTC),
				time.Date(2026, 11, 30, 13, 32, 0, 0, time.UTC),
			},
		},
		{
			name:    "hourly reaching byhour",
			rule:    "FREQ=HOURLY;INTERVAL=24;BYHOUR=10",
			dtstart: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
			until:   time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
				time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			},
		},
		{
			name:    "secondly reaching bysecond",
			rule:    "FREQ=SECONDLY;INTERVAL=120;BYSECOND=0",
			dtstart: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
			until:   time.Date(2026, 11, 30, 10, 4, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
				time.Date(2026, 11, 30, 10, 2, 0, 0, time.UTC),
				time.Date(2026, 11, 30, 10, 4, 0, 0, time.UTC),
			},
		},
		{
			name:    "minutely anchored onto the byhour",
			rule:    "FREQ=MINUTELY;INTERVAL=90;BYHOUR=10",
			dtstart: time.Date(2026, 11, 30, 8, 30, 0, 0, time.UTC),
			until:   time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
			want: []time.Time{
				time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC),
			},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			opt, err := StrToROption(c.rule)
			if err != nil {
				t.Fatalf("StrToROption(%q) returned %v", c.rule, err)
			}
			opt.Dtstart = c.dtstart
			opt.Until = c.until
			r, err := NewRRule(*opt)
			if err != nil {
				t.Fatalf("NewRRule(%q) returned %v", c.rule, err)
			}

			if got := allWithin(t, r); !timesEqual(got, c.want) {
				t.Errorf("get %v, want %v", got, c.want)
			}
		})
	}
}

// The bound must admit the last step that can still match, not one less: a rule
// whose first occurrence sits exactly N steps (24 / 1440 / 86400) after the loop
// starts is pinned here. It starts on a Monday excluded by BYDAY, so the run also
// covers the "jump to one iteration before next day" pre-step, and the loop then
// has to walk the whole of Tuesday before its last state matches.
func TestSubDailyBoundsAdmitTheLastReachableStep(t *testing.T) {
	cases := []struct {
		name string
		rule string
		want time.Time
	}{
		{
			// 24 hourly states: Tuesday ends at hour 23.
			name: "hourly",
			rule: "FREQ=HOURLY;BYHOUR=23;BYDAY=TU;COUNT=1",
			want: time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC),
		},
		{
			// 1440 minutely states: the last one of Tuesday is 23:59.
			name: "minutely",
			rule: "FREQ=MINUTELY;BYHOUR=23;BYMINUTE=59;BYDAY=TU;COUNT=1",
			want: time.Date(2026, 12, 1, 23, 59, 0, 0, time.UTC),
		},
		{
			// 86400 secondly states: the last one of Tuesday is 23:59:59.
			name: "secondly",
			rule: "FREQ=SECONDLY;BYHOUR=23;BYMINUTE=59;BYSECOND=59;BYDAY=TU;COUNT=1",
			want: time.Date(2026, 12, 1, 23, 59, 59, 0, time.UTC),
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			opt, err := StrToROption(c.rule)
			if err != nil {
				t.Fatalf("StrToROption(%q) returned %v", c.rule, err)
			}
			// 2026-11-30 is a Monday.
			opt.Dtstart = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
			r, err := NewRRule(*opt)
			if err != nil {
				t.Fatalf("NewRRule(%q) returned %v", c.rule, err)
			}

			if got := allWithin(t, r); !timesEqual(got, []time.Time{c.want}) {
				t.Errorf("get %v, want exactly %v", got, c.want)
			}
		})
	}
}
