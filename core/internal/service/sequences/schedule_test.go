package sequences

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// businessHours is weekdays 09:00-17:00.
var businessHours = SendingWindow{
	Weekdays:  []int{1, 2, 3, 4, 5},
	StartHour: 9,
	EndHour:   17,
}

func TestSendingWindowValidate(t *testing.T) {
	tests := []struct {
		name    string
		window  SendingWindow
		wantErr bool
	}{
		{name: "zero value is always open", window: SendingWindow{}},
		{name: "business hours", window: businessHours},
		{name: "full day", window: SendingWindow{StartHour: 0, EndHour: 24}},
		{name: "start after end", window: SendingWindow{StartHour: 17, EndHour: 9}, wantErr: true},
		{name: "start equals end", window: SendingWindow{StartHour: 9, EndHour: 9}, wantErr: true},
		{name: "start out of range", window: SendingWindow{StartHour: 24, EndHour: 24}, wantErr: true},
		{name: "end out of range", window: SendingWindow{StartHour: 9, EndHour: 25}, wantErr: true},
		{name: "negative weekday", window: SendingWindow{Weekdays: []int{-1}, StartHour: 9, EndHour: 17}, wantErr: true},
		{name: "weekday above six", window: SendingWindow{Weekdays: []int{7}, StartHour: 9, EndHour: 17}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.window.Validate()
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestParseSendingWindow(t *testing.T) {
	t.Run("blank means always open", func(t *testing.T) {
		w, err := ParseSendingWindow("")
		require.NoError(t, err)
		assert.True(t, w.IsAlwaysOpen())
	})

	t.Run("round trips business hours", func(t *testing.T) {
		w, err := ParseSendingWindow(`{"weekdays":[1,2,3,4,5],"start_hour":9,"end_hour":17}`)
		require.NoError(t, err)
		assert.Equal(t, businessHours, w)
	})

	t.Run("rejects malformed json", func(t *testing.T) {
		_, err := ParseSendingWindow(`{not json`)
		assert.Error(t, err)
	})

	t.Run("rejects an incoherent window", func(t *testing.T) {
		_, err := ParseSendingWindow(`{"start_hour":18,"end_hour":9}`)
		assert.Error(t, err)
	})
}

func TestSendingWindowAllows(t *testing.T) {
	// 2026-08-17 is a Monday.
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{name: "monday 9am is the first allowed instant", at: date(2026, 8, 17, 9, 0), want: true},
		{name: "monday 8:59am is too early", at: date(2026, 8, 17, 8, 59), want: false},
		{name: "monday 4:59pm is still inside", at: date(2026, 8, 17, 16, 59), want: true},
		{name: "monday 5pm is closed, end hour is exclusive", at: date(2026, 8, 17, 17, 0), want: false},
		{name: "friday noon", at: date(2026, 8, 21, 12, 0), want: true},
		{name: "saturday noon", at: date(2026, 8, 22, 12, 0), want: false},
		{name: "sunday noon", at: date(2026, 8, 23, 12, 0), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, businessHours.Allows(tt.at))
		})
	}
}

func TestAlwaysOpenAllowsEverything(t *testing.T) {
	for _, at := range []time.Time{
		date(2026, 8, 22, 3, 0),   // Saturday 3am
		date(2026, 8, 17, 0, 0),   // Monday midnight
		date(2026, 8, 23, 23, 59), // Sunday just before midnight
	} {
		assert.True(t, AlwaysOpen.Allows(at))
		assert.Equal(t, at, AlwaysOpen.NextOpening(at))
	}
}

func TestSendingWindowNextOpening(t *testing.T) {
	tests := []struct {
		name string
		at   time.Time
		want time.Time
	}{
		{
			name: "inside the window is returned untouched",
			at:   date(2026, 8, 17, 10, 30),
			want: date(2026, 8, 17, 10, 30),
		},
		{
			name: "before opening waits for the same morning",
			at:   date(2026, 8, 17, 6, 15),
			want: date(2026, 8, 17, 9, 0),
		},
		{
			name: "after closing rolls to the next morning",
			at:   date(2026, 8, 17, 20, 0),
			want: date(2026, 8, 18, 9, 0),
		},
		{
			name: "friday evening skips the weekend",
			at:   date(2026, 8, 21, 18, 0),
			want: date(2026, 8, 24, 9, 0),
		},
		{
			name: "saturday morning skips to monday",
			at:   date(2026, 8, 22, 7, 0),
			want: date(2026, 8, 24, 9, 0),
		},
		{
			name: "sunday night skips to monday",
			at:   date(2026, 8, 23, 23, 0),
			want: date(2026, 8, 24, 9, 0),
		},
		{
			name: "exactly at closing rolls to the next day",
			at:   date(2026, 8, 17, 17, 0),
			want: date(2026, 8, 18, 9, 0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := businessHours.NextOpening(tt.at)
			assert.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got)
			// Whatever comes back must itself be sendable.
			assert.True(t, businessHours.Allows(got), "NextOpening returned a closed instant: %s", got)
		})
	}
}

func TestNextOpeningIsIdempotent(t *testing.T) {
	// Pushing an already-pushed time must not move it again.
	first := businessHours.NextOpening(date(2026, 8, 21, 22, 0))
	second := businessHours.NextOpening(first)
	assert.True(t, first.Equal(second), "first %s, second %s", first, second)
}

func TestSingleDayWindow(t *testing.T) {
	// Sundays only, 10:00-11:00.
	w := SendingWindow{Weekdays: []int{0}, StartHour: 10, EndHour: 11}
	require.NoError(t, w.Validate())

	// Monday morning has to wait almost a full week.
	got := w.NextOpening(date(2026, 8, 17, 9, 0))
	assert.True(t, date(2026, 8, 23, 10, 0).Equal(got), "got %s", got)
	assert.True(t, w.Allows(got))
}

func TestAddDelay(t *testing.T) {
	from := date(2026, 8, 17, 9, 0)

	assert.True(t, date(2026, 8, 17, 9, 0).Equal(AddDelay(from, 0, 0)))
	assert.True(t, date(2026, 8, 20, 9, 0).Equal(AddDelay(from, 3, 0)))
	assert.True(t, date(2026, 8, 17, 15, 0).Equal(AddDelay(from, 0, 6)))
	assert.True(t, date(2026, 8, 19, 13, 0).Equal(AddDelay(from, 2, 4)))
	// Crossing a month boundary.
	assert.True(t, date(2026, 9, 2, 9, 0).Equal(AddDelay(date(2026, 8, 31, 9, 0), 2, 0)))
}

func TestNextRunAt(t *testing.T) {
	t.Run("delay landing inside the window is kept", func(t *testing.T) {
		// Monday 10am + 1 day = Tuesday 10am, which is open.
		got := NextRunAt(date(2026, 8, 17, 10, 0), 1, 0, businessHours, time.UTC)
		assert.True(t, date(2026, 8, 18, 10, 0).Equal(got), "got %s", got)
	})

	t.Run("delay landing at night is pushed to the morning", func(t *testing.T) {
		// Monday 10am + 12h = Monday 10pm, closed.
		got := NextRunAt(date(2026, 8, 17, 10, 0), 0, 12, businessHours, time.UTC)
		assert.True(t, date(2026, 8, 18, 9, 0).Equal(got), "got %s", got)
	})

	t.Run("delay landing on a weekend is pushed to monday", func(t *testing.T) {
		// Thursday 10am + 2 days = Saturday 10am.
		got := NextRunAt(date(2026, 8, 20, 10, 0), 2, 0, businessHours, time.UTC)
		assert.True(t, date(2026, 8, 24, 9, 0).Equal(got), "got %s", got)
	})

	t.Run("an always-open sequence sends exactly on the delay", func(t *testing.T) {
		got := NextRunAt(date(2026, 8, 21, 23, 0), 0, 3, AlwaysOpen, time.UTC)
		assert.True(t, date(2026, 8, 22, 2, 0).Equal(got), "got %s", got)
	})

	t.Run("nil location falls back to UTC rather than panicking", func(t *testing.T) {
		got := NextRunAt(date(2026, 8, 17, 10, 0), 1, 0, AlwaysOpen, nil)
		assert.True(t, date(2026, 8, 18, 10, 0).Equal(got), "got %s", got)
	})

	t.Run("window is evaluated in the target timezone", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)

		// 14:00 UTC on a Monday is 10:00 in New York — inside business hours
		// there, so it should not be pushed.
		got := NextRunAt(time.Date(2026, 8, 17, 14, 0, 0, 0, time.UTC), 0, 0, businessHours, ny)
		assert.Equal(t, 10, got.In(ny).Hour())
		assert.True(t, businessHours.Allows(got.In(ny)))

		// 02:00 UTC on a Monday is 22:00 Sunday in New York — closed, so it
		// must land at 09:00 Monday New York time.
		got = NextRunAt(time.Date(2026, 8, 17, 2, 0, 0, 0, time.UTC), 0, 0, businessHours, ny)
		inNY := got.In(ny)
		assert.Equal(t, time.Monday, inNY.Weekday())
		assert.Equal(t, 9, inNY.Hour())
	})
}

func TestStartOfDay(t *testing.T) {
	t.Run("truncates to local midnight", func(t *testing.T) {
		got := StartOfDay(date(2026, 8, 17, 14, 30), time.UTC)
		assert.True(t, date(2026, 8, 17, 0, 0).Equal(got), "got %s", got)
	})

	t.Run("already midnight is unchanged", func(t *testing.T) {
		got := StartOfDay(date(2026, 8, 17, 0, 0), time.UTC)
		assert.True(t, date(2026, 8, 17, 0, 0).Equal(got), "got %s", got)
	})

	t.Run("uses the given zone, not UTC", func(t *testing.T) {
		tokyo, err := time.LoadLocation("Asia/Tokyo")
		require.NoError(t, err)

		// 20:00 UTC on the 17th is 05:00 on the 18th in Tokyo, so the Tokyo
		// day started at 18th 00:00 JST — a different instant from UTC's.
		got := StartOfDay(time.Date(2026, 8, 17, 20, 0, 0, 0, time.UTC), tokyo)
		inTokyo := got.In(tokyo)

		assert.Equal(t, 18, inTokyo.Day())
		assert.Equal(t, 0, inTokyo.Hour())
		assert.False(t, got.Equal(StartOfDay(time.Date(2026, 8, 17, 20, 0, 0, 0, time.UTC), time.UTC)))
	})

	t.Run("nil location falls back to UTC", func(t *testing.T) {
		got := StartOfDay(date(2026, 8, 17, 14, 30), nil)
		assert.True(t, date(2026, 8, 17, 0, 0).Equal(got), "got %s", got)
	})
}

func TestResolveLocation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	t.Run("lead mode prefers the contact timezone", func(t *testing.T) {
		assert.Equal(t, ny, ResolveLocation(TimezoneLead, "Europe/Lisbon", "America/New_York"))
	})

	t.Run("lead mode falls back when the contact has no timezone", func(t *testing.T) {
		lisbon, err := time.LoadLocation("Europe/Lisbon")
		require.NoError(t, err)
		assert.Equal(t, lisbon, ResolveLocation(TimezoneLead, "Europe/Lisbon", ""))
	})

	t.Run("a malformed contact timezone does not stall the sequence", func(t *testing.T) {
		lisbon, err := time.LoadLocation("Europe/Lisbon")
		require.NoError(t, err)
		assert.Equal(t, lisbon, ResolveLocation(TimezoneLead, "Europe/Lisbon", "Mars/Olympus_Mons"))
	})

	t.Run("account mode ignores the contact timezone", func(t *testing.T) {
		assert.Equal(t, ny, ResolveLocation(TimezoneAccount, "America/New_York", "Asia/Tokyo"))
	})

	t.Run("everything unusable falls back to UTC", func(t *testing.T) {
		assert.Equal(t, time.UTC, ResolveLocation(TimezoneAccount, "", ""))
		assert.Equal(t, time.UTC, ResolveLocation(TimezoneLead, "nonsense", "nonsense"))
	})
}

// date builds a UTC time; the tests that care about zones convert explicitly.
func date(year int, month time.Month, day, hour, min int) time.Time {
	return time.Date(year, month, day, hour, min, 0, 0, time.UTC)
}
