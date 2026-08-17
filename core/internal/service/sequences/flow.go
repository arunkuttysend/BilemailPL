// Package sequences implements multi-step cold outreach campaigns on top of the
// existing batch_mail send machinery. This file owns the enrollment flow: every
// status change goes through Transition, so the lifecycle is defined in one
// place rather than scattered across the scheduler, the inbox poller and the
// controllers.
package sequences

import "fmt"

// Enrollment states.
//
//	pending ──► active ──┬──► finished       (last step sent)
//	              ▲      ├──► replied        (contact answered)
//	              │      ├──► bounced        (hard bounce)
//	              │      ├──► unsubscribed   (opted out)
//	              │      └──► failed         (retries exhausted)
//	              │
//	              └──── paused ◄──── (manual, or the whole sequence paused)
const (
	// StatusPending is a fresh enrollment that has not been activated yet.
	StatusPending = "pending"
	// StatusActive means the scheduler may send the next due step.
	StatusActive = "active"
	// StatusPaused is the only reversible non-terminal state.
	StatusPaused = "paused"
	// StatusFinished means every step was sent.
	StatusFinished = "finished"
	// StatusReplied means the contact answered and stop_on_reply was set.
	StatusReplied = "replied"
	// StatusBounced means the address hard-bounced.
	StatusBounced = "bounced"
	// StatusUnsubscribed means the contact opted out.
	StatusUnsubscribed = "unsubscribed"
	// StatusFailed means sending failed past the retry budget.
	StatusFailed = "failed"
)

// transitions is the whole flow. A state missing from this map, or a target
// missing from its set, is an illegal move.
//
// Terminal states map to nothing: once a contact stops receiving mail because
// they replied, bounced or opted out, nothing may quietly put them back into
// rotation. Reactivating one is a deliberate re-enrollment, not a transition.
var transitions = map[string]map[string]bool{
	StatusPending: {
		StatusActive: true,
		StatusPaused: true,
	},
	StatusActive: {
		StatusPaused:       true,
		StatusFinished:     true,
		StatusReplied:      true,
		StatusBounced:      true,
		StatusUnsubscribed: true,
		StatusFailed:       true,
	},
	StatusPaused: {
		StatusActive: true,
		// A contact can reply, bounce or opt out while the sequence is paused,
		// and that must still stick.
		StatusReplied:      true,
		StatusBounced:      true,
		StatusUnsubscribed: true,
	},
	StatusFinished:     {},
	StatusReplied:      {},
	StatusBounced:      {},
	StatusUnsubscribed: {},
	StatusFailed:       {},
}

// terminal states never send again.
var terminal = map[string]bool{
	StatusFinished:     true,
	StatusReplied:      true,
	StatusBounced:      true,
	StatusUnsubscribed: true,
	StatusFailed:       true,
}

// IsValidStatus reports whether s is a known enrollment state.
func IsValidStatus(s string) bool {
	_, ok := transitions[s]
	return ok
}

// IsTerminal reports whether an enrollment in state s is finished for good.
func IsTerminal(s string) bool {
	return terminal[s]
}

// CanSend reports whether the scheduler may send the next step for an
// enrollment in state s. Only active enrollments are eligible.
func CanSend(s string) bool {
	return s == StatusActive
}

// CanTransition reports whether from → to is a legal move.
func CanTransition(from, to string) bool {
	allowed, ok := transitions[from]
	if !ok {
		return false
	}
	return allowed[to]
}

// Transition validates a status change and returns the new status. Callers
// persist the result; an error means the caller tried an illegal move and the
// enrollment must be left alone.
func Transition(from, to string) (string, error) {
	if !IsValidStatus(from) {
		return "", fmt.Errorf("sequences: unknown current status %q", from)
	}
	if !IsValidStatus(to) {
		return "", fmt.Errorf("sequences: unknown target status %q", to)
	}
	if from == to {
		// Idempotent: re-delivering a reply notification should not error.
		return to, nil
	}
	if !CanTransition(from, to) {
		if IsTerminal(from) {
			return "", fmt.Errorf("sequences: enrollment is %s and cannot move to %s", from, to)
		}
		return "", fmt.Errorf("sequences: illegal transition %s -> %s", from, to)
	}
	return to, nil
}
