package sequences

import (
	"encoding/json"
	"fmt"
	"time"
)

// TimezoneMode values for Sequence.TimezoneMode.
const (
	// TimezoneAccount evaluates the sending window in the sequence's own
	// timezone, so every contact is mailed at the same wall-clock instant.
	TimezoneAccount = "account"
	// TimezoneLead evaluates the window in each contact's timezone, so
	// everyone receives mail during their own working hours.
	TimezoneLead = "lead"
)

// LeadTimezoneAttrib is the bm_contacts.attribs key holding a contact's IANA
// timezone, used when a sequence runs in TimezoneLead mode.
const LeadTimezoneAttrib = "timezone"

// SendingWindow restricts when a sequence may send. Cold outreach that lands at
// 3am reads as automated, so steps that come due outside the window are pushed
// to the next opening rather than sent late or dropped.
//
// An empty Weekdays list means every day. StartHour is inclusive and EndHour is
// exclusive, both on a 24-hour clock, so 9-17 means 09:00:00 through 16:59:59.
type SendingWindow struct {
	Weekdays  []int `json:"weekdays"`   // 0 = Sunday ... 6 = Saturday
	StartHour int   `json:"start_hour"` // inclusive, 0-23
	EndHour   int   `json:"end_hour"`   // exclusive, 1-24
}

// AlwaysOpen is the zero window: no restriction at all.
var AlwaysOpen = SendingWindow{}

// IsAlwaysOpen reports whether the window imposes no restriction.
func (w SendingWindow) IsAlwaysOpen() bool {
	return len(w.Weekdays) == 0 && w.StartHour == 0 && w.EndHour == 0
}

// Validate checks the window is coherent. The zero value is valid and means
// "always open".
func (w SendingWindow) Validate() error {
	if w.IsAlwaysOpen() {
		return nil
	}

	if w.StartHour < 0 || w.StartHour > 23 {
		return fmt.Errorf("sequences: start_hour %d out of range 0-23", w.StartHour)
	}
	if w.EndHour < 1 || w.EndHour > 24 {
		return fmt.Errorf("sequences: end_hour %d out of range 1-24", w.EndHour)
	}
	if w.StartHour >= w.EndHour {
		return fmt.Errorf("sequences: start_hour %d must be before end_hour %d", w.StartHour, w.EndHour)
	}

	for _, d := range w.Weekdays {
		if d < 0 || d > 6 {
			return fmt.Errorf("sequences: weekday %d out of range 0-6", d)
		}
	}

	return nil
}

// ParseSendingWindow reads the JSON stored on a sequence. Blank means no
// restriction.
func ParseSendingWindow(raw string) (SendingWindow, error) {
	if raw == "" {
		return AlwaysOpen, nil
	}

	var w SendingWindow
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		return AlwaysOpen, fmt.Errorf("sequences: invalid sending window: %w", err)
	}
	if err := w.Validate(); err != nil {
		return AlwaysOpen, err
	}

	return w, nil
}

// allowsWeekday reports whether the window covers t's day. An empty Weekdays
// list covers every day.
func (w SendingWindow) allowsWeekday(t time.Time) bool {
	if len(w.Weekdays) == 0 {
		return true
	}
	day := int(t.Weekday())
	for _, d := range w.Weekdays {
		if d == day {
			return true
		}
	}
	return false
}

// Allows reports whether t falls inside the window. t is evaluated in its own
// location, so callers convert it to the target timezone first.
func (w SendingWindow) Allows(t time.Time) bool {
	if w.IsAlwaysOpen() {
		return true
	}
	if !w.allowsWeekday(t) {
		return false
	}
	return t.Hour() >= w.StartHour && t.Hour() < w.EndHour
}

// NextOpening returns the earliest instant at or after t that falls inside the
// window. When t is already inside, t is returned unchanged.
//
// It scans at most 8 days, which is enough to reach any enabled weekday. A
// window with no reachable day cannot occur because Validate rejects weekdays
// outside 0-6 and an empty list means every day.
func (w SendingWindow) NextOpening(t time.Time) time.Time {
	if w.IsAlwaysOpen() || w.Allows(t) {
		return t
	}

	for offset := 0; offset < 8; offset++ {
		day := t.AddDate(0, 0, offset)

		if !w.allowsWeekday(day) {
			continue
		}

		// On the starting day the window may already have closed, in which
		// case the next opening is on a later day.
		if offset == 0 && t.Hour() >= w.StartHour {
			continue
		}

		return time.Date(day.Year(), day.Month(), day.Day(), w.StartHour, 0, 0, 0, t.Location())
	}

	// Unreachable for a validated window; returning t keeps the caller sending
	// rather than stalling an enrollment forever.
	return t
}

// ResolveLocation picks the clock a sequence's window is evaluated against.
// Unknown or blank zones fall back rather than erroring, so one contact with a
// malformed timezone attribute cannot stall a sequence.
func ResolveLocation(mode, sequenceTZ, leadTZ string) *time.Location {
	if mode == TimezoneLead {
		if loc, err := time.LoadLocation(leadTZ); err == nil && leadTZ != "" {
			return loc
		}
	}

	if loc, err := time.LoadLocation(sequenceTZ); err == nil && sequenceTZ != "" {
		return loc
	}

	return time.UTC
}

// StartOfDay returns local midnight for t in loc. Daily caps reset on the
// sequence's own clock, not on UTC's.
func StartOfDay(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}

	local := t.In(loc)

	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// AddDelay offsets from by a step's configured wait.
func AddDelay(from time.Time, delayDays, delayHours int) time.Time {
	return from.AddDate(0, 0, delayDays).Add(time.Duration(delayHours) * time.Hour)
}

// NextRunAt computes when a step becomes due: the previous send plus the step's
// delay, pushed forward to the next sending-window opening in loc.
//
// from is the moment the previous step was sent, or the enrollment time for the
// first step.
func NextRunAt(from time.Time, delayDays, delayHours int, w SendingWindow, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}

	due := AddDelay(from, delayDays, delayHours).In(loc)

	return w.NextOpening(due)
}
