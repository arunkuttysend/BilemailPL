package sequences

import (
	"sort"
	"time"

	"billionmail-core/internal/model/entity"
)

// Action is what the scheduler should do with one due enrollment.
type Action string

const (
	// ActionSend means the step in Plan.Step should go out now.
	ActionSend Action = "send"
	// ActionDefer means the step is due but the sending window is shut;
	// Plan.NextRunAt holds when to look again.
	ActionDefer Action = "defer"
	// ActionFinish means there are no steps left.
	ActionFinish Action = "finish"
)

// Plan is the decision for a single enrollment. Keeping this pure means the
// scheduling rules are testable without a database.
type Plan struct {
	Action Action
	// Step is the step to send; set only when Action is ActionSend.
	Step *entity.SequenceStep
	// NextRunAt is when this enrollment should next be considered. It is set
	// when deferring, and when sending a step that has a successor. On the
	// final step it is left zero and IsLast is true instead.
	NextRunAt time.Time
	// IsLast reports that Step is the final step, so the enrollment finishes
	// once it has been sent.
	IsLast bool
}

// StepsForOrder returns every variant defined at a given position, sorted by ID
// so variant selection is stable across calls.
func StepsForOrder(steps []*entity.SequenceStep, order int) []*entity.SequenceStep {
	var out []*entity.SequenceStep
	for _, s := range steps {
		if s != nil && s.StepOrder == order {
			out = append(out, s)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Id < out[j].Id })

	return out
}

// PickVariant chooses one of several A/B variants. seed is normally the
// enrollment ID, so a contact keeps landing on the same arm and the split stays
// even across the list.
func PickVariant(variants []*entity.SequenceStep, seed int) *entity.SequenceStep {
	if len(variants) == 0 {
		return nil
	}
	if seed < 0 {
		seed = -seed
	}
	return variants[seed%len(variants)]
}

// nextStep returns the chosen variant at the given order, or nil if the
// sequence has nothing at that position.
func nextStep(steps []*entity.SequenceStep, order, seed int) *entity.SequenceStep {
	return PickVariant(StepsForOrder(steps, order), seed)
}

// PlanNext decides what to do with an enrollment that has come due.
//
// currentStep is the step_order last sent, so 0 means nothing has gone out yet.
// seed selects among A/B variants and is normally the enrollment ID. now is
// evaluated against the window in loc.
func PlanNext(currentStep int, steps []*entity.SequenceStep, now time.Time, w SendingWindow, loc *time.Location, seed int) Plan {
	if loc == nil {
		loc = time.UTC
	}

	due := nextStep(steps, currentStep+1, seed)
	if due == nil {
		return Plan{Action: ActionFinish}
	}

	// The window is re-checked at send time, not just when next_run_at was
	// computed: in lead-timezone mode the window differs per contact, and a
	// sequence's window can be edited after enrollments were scheduled.
	nowLocal := now.In(loc)
	if !w.Allows(nowLocal) {
		return Plan{
			Action:    ActionDefer,
			NextRunAt: w.NextOpening(nowLocal),
		}
	}

	following := nextStep(steps, currentStep+2, seed)
	if following == nil {
		return Plan{
			Action: ActionSend,
			Step:   due,
			IsLast: true,
		}
	}

	return Plan{
		Action:    ActionSend,
		Step:      due,
		NextRunAt: NextRunAt(now, following.DelayDays, following.DelayHours, w, loc),
	}
}
