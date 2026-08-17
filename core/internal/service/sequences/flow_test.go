package sequences

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsValidStatus(t *testing.T) {
	valid := []string{
		StatusPending, StatusActive, StatusPaused, StatusFinished,
		StatusReplied, StatusBounced, StatusUnsubscribed, StatusFailed,
	}
	for _, s := range valid {
		assert.True(t, IsValidStatus(s), "expected %q to be valid", s)
	}

	for _, s := range []string{"", "running", "ACTIVE", "done"} {
		assert.False(t, IsValidStatus(s), "expected %q to be invalid", s)
	}
}

func TestIsTerminal(t *testing.T) {
	for _, s := range []string{StatusFinished, StatusReplied, StatusBounced, StatusUnsubscribed, StatusFailed} {
		assert.True(t, IsTerminal(s), "expected %q to be terminal", s)
	}
	for _, s := range []string{StatusPending, StatusActive, StatusPaused} {
		assert.False(t, IsTerminal(s), "expected %q not to be terminal", s)
	}
}

func TestCanSend(t *testing.T) {
	assert.True(t, CanSend(StatusActive))

	// Everything else must be ineligible — a paused or replied contact
	// receiving another step is the failure mode this guards.
	for _, s := range []string{
		StatusPending, StatusPaused, StatusFinished, StatusReplied,
		StatusBounced, StatusUnsubscribed, StatusFailed, "nonsense",
	} {
		assert.False(t, CanSend(s), "expected %q not to be sendable", s)
	}
}

func TestTransition(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr bool
	}{
		// activation
		{name: "pending to active", from: StatusPending, to: StatusActive},
		{name: "pending to paused", from: StatusPending, to: StatusPaused},
		{name: "pending straight to finished is illegal", from: StatusPending, to: StatusFinished, wantErr: true},
		{name: "pending straight to replied is illegal", from: StatusPending, to: StatusReplied, wantErr: true},

		// the normal run
		{name: "active to finished", from: StatusActive, to: StatusFinished},
		{name: "active to replied", from: StatusActive, to: StatusReplied},
		{name: "active to bounced", from: StatusActive, to: StatusBounced},
		{name: "active to unsubscribed", from: StatusActive, to: StatusUnsubscribed},
		{name: "active to failed", from: StatusActive, to: StatusFailed},
		{name: "active to paused", from: StatusActive, to: StatusPaused},
		{name: "active back to pending is illegal", from: StatusActive, to: StatusPending, wantErr: true},

		// pause is reversible
		{name: "paused to active", from: StatusPaused, to: StatusActive},
		{name: "paused to replied", from: StatusPaused, to: StatusReplied},
		{name: "paused to bounced", from: StatusPaused, to: StatusBounced},
		{name: "paused to unsubscribed", from: StatusPaused, to: StatusUnsubscribed},
		{name: "paused to finished is illegal", from: StatusPaused, to: StatusFinished, wantErr: true},

		// terminal states are one-way doors
		{name: "replied cannot reactivate", from: StatusReplied, to: StatusActive, wantErr: true},
		{name: "unsubscribed cannot reactivate", from: StatusUnsubscribed, to: StatusActive, wantErr: true},
		{name: "bounced cannot reactivate", from: StatusBounced, to: StatusActive, wantErr: true},
		{name: "finished cannot reactivate", from: StatusFinished, to: StatusActive, wantErr: true},
		{name: "failed cannot reactivate", from: StatusFailed, to: StatusActive, wantErr: true},
		{name: "replied cannot be paused", from: StatusReplied, to: StatusPaused, wantErr: true},

		// unknown states
		{name: "unknown source", from: "bogus", to: StatusActive, wantErr: true},
		{name: "unknown target", from: StatusActive, to: "bogus", wantErr: true},
		{name: "empty source", from: "", to: StatusActive, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Transition(tt.from, tt.to)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Equal(t, "", got)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.to, got)
		})
	}
}

func TestTransitionIsIdempotent(t *testing.T) {
	// A duplicate reply webhook or a re-delivered bounce must not error.
	for _, s := range []string{StatusActive, StatusReplied, StatusFinished, StatusPaused} {
		got, err := Transition(s, s)
		assert.NoError(t, err, "self-transition on %q should be allowed", s)
		assert.Equal(t, s, got)
	}
}

func TestTerminalStatesHaveNoOutgoingTransitions(t *testing.T) {
	// Guards the table itself: if someone adds an escape hatch out of a
	// terminal state, a contact who replied could start receiving mail again.
	for status, allowed := range transitions {
		if !IsTerminal(status) {
			continue
		}
		assert.Empty(t, allowed, "terminal status %q must not allow any transition", status)
	}
}

func TestEveryStatusAppearsInTransitionTable(t *testing.T) {
	all := []string{
		StatusPending, StatusActive, StatusPaused, StatusFinished,
		StatusReplied, StatusBounced, StatusUnsubscribed, StatusFailed,
	}
	assert.Len(t, transitions, len(all))
	for _, s := range all {
		_, ok := transitions[s]
		assert.True(t, ok, "status %q missing from the transition table", s)
	}
}
