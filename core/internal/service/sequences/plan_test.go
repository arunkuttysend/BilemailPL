package sequences

import (
	"testing"
	"time"

	"billionmail-core/internal/model/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// threeStep is a typical cold sequence: initial mail, bump after 3 days,
// break-up 4 days after that.
func threeStep() []*entity.SequenceStep {
	return []*entity.SequenceStep{
		{Id: 1, StepOrder: 1, Subject: "Intro"},
		{Id: 2, StepOrder: 2, DelayDays: 3, Subject: ""},
		{Id: 3, StepOrder: 3, DelayDays: 4, Subject: ""},
	}
}

func TestStepsForOrder(t *testing.T) {
	steps := []*entity.SequenceStep{
		{Id: 7, StepOrder: 1, VariantGroup: "b"},
		{Id: 3, StepOrder: 1, VariantGroup: "a"},
		{Id: 9, StepOrder: 2},
		nil,
	}

	got := StepsForOrder(steps, 1)
	require.Len(t, got, 2)
	// sorted by ID so variant selection is stable regardless of scan order
	assert.Equal(t, 3, got[0].Id)
	assert.Equal(t, 7, got[1].Id)

	assert.Len(t, StepsForOrder(steps, 2), 1)
	assert.Empty(t, StepsForOrder(steps, 3))
}

func TestPickVariant(t *testing.T) {
	variants := []*entity.SequenceStep{{Id: 1}, {Id: 2}}

	assert.Nil(t, PickVariant(nil, 5))
	assert.Equal(t, 1, PickVariant(variants, 0).Id)
	assert.Equal(t, 2, PickVariant(variants, 1).Id)
	assert.Equal(t, 1, PickVariant(variants, 2).Id)
	// negative seeds must not panic
	assert.Equal(t, 2, PickVariant(variants, -1).Id)

	t.Run("same seed always lands on the same arm", func(t *testing.T) {
		for i := 0; i < 10; i++ {
			assert.Equal(t, PickVariant(variants, 42).Id, PickVariant(variants, 42).Id)
		}
	})

	t.Run("single variant is always chosen", func(t *testing.T) {
		only := []*entity.SequenceStep{{Id: 8}}
		for seed := 0; seed < 5; seed++ {
			assert.Equal(t, 8, PickVariant(only, seed).Id)
		}
	})
}

func TestPlanNextSends(t *testing.T) {
	// Monday 10am, inside business hours.
	now := date(2026, 8, 17, 10, 0)

	t.Run("first step of a fresh enrollment", func(t *testing.T) {
		p := PlanNext(0, threeStep(), now, businessHours, time.UTC, 1)

		assert.Equal(t, ActionSend, p.Action)
		require.NotNil(t, p.Step)
		assert.Equal(t, 1, p.Step.StepOrder)
		assert.False(t, p.IsLast)
		// step 2 waits 3 days: Thursday 10am, which is open
		assert.True(t, date(2026, 8, 20, 10, 0).Equal(p.NextRunAt), "got %s", p.NextRunAt)
	})

	t.Run("middle step schedules the one after it", func(t *testing.T) {
		p := PlanNext(1, threeStep(), now, businessHours, time.UTC, 1)

		assert.Equal(t, ActionSend, p.Action)
		assert.Equal(t, 2, p.Step.StepOrder)
		assert.False(t, p.IsLast)
		// step 3 waits 4 days: Friday 10am
		assert.True(t, date(2026, 8, 21, 10, 0).Equal(p.NextRunAt), "got %s", p.NextRunAt)
	})

	t.Run("final step is flagged and schedules nothing", func(t *testing.T) {
		p := PlanNext(2, threeStep(), now, businessHours, time.UTC, 1)

		assert.Equal(t, ActionSend, p.Action)
		assert.Equal(t, 3, p.Step.StepOrder)
		assert.True(t, p.IsLast)
		assert.True(t, p.NextRunAt.IsZero())
	})
}

func TestPlanNextFinishes(t *testing.T) {
	now := date(2026, 8, 17, 10, 0)

	t.Run("past the last step", func(t *testing.T) {
		p := PlanNext(3, threeStep(), now, businessHours, time.UTC, 1)
		assert.Equal(t, ActionFinish, p.Action)
		assert.Nil(t, p.Step)
	})

	t.Run("sequence with no steps at all", func(t *testing.T) {
		p := PlanNext(0, nil, now, businessHours, time.UTC, 1)
		assert.Equal(t, ActionFinish, p.Action)
	})

	t.Run("a gap in step_order ends the sequence", func(t *testing.T) {
		// Steps 1 and 3 with no 2: after step 1 there is nothing at order 2,
		// so the enrollment finishes rather than silently skipping ahead.
		gapped := []*entity.SequenceStep{
			{Id: 1, StepOrder: 1},
			{Id: 3, StepOrder: 3},
		}
		p := PlanNext(1, gapped, now, businessHours, time.UTC, 1)
		assert.Equal(t, ActionFinish, p.Action)
	})
}

func TestPlanNextDefers(t *testing.T) {
	t.Run("outside the window the step waits", func(t *testing.T) {
		// Saturday morning.
		now := date(2026, 8, 22, 8, 0)

		p := PlanNext(0, threeStep(), now, businessHours, time.UTC, 1)

		assert.Equal(t, ActionDefer, p.Action)
		assert.Nil(t, p.Step, "a deferred enrollment must not send anything")
		// Monday 9am
		assert.True(t, date(2026, 8, 24, 9, 0).Equal(p.NextRunAt), "got %s", p.NextRunAt)
	})

	t.Run("deferring never loses the step", func(t *testing.T) {
		now := date(2026, 8, 22, 8, 0)

		deferred := PlanNext(0, threeStep(), now, businessHours, time.UTC, 1)
		require.Equal(t, ActionDefer, deferred.Action)

		// When the deferred moment arrives, the same step is still next.
		resumed := PlanNext(0, threeStep(), deferred.NextRunAt, businessHours, time.UTC, 1)
		assert.Equal(t, ActionSend, resumed.Action)
		assert.Equal(t, 1, resumed.Step.StepOrder)
	})

	t.Run("an always-open sequence never defers", func(t *testing.T) {
		p := PlanNext(0, threeStep(), date(2026, 8, 22, 3, 0), AlwaysOpen, time.UTC, 1)
		assert.Equal(t, ActionSend, p.Action)
	})
}

func TestPlanNextRespectsLeadTimezone(t *testing.T) {
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	require.NoError(t, err)

	// Monday 01:00 UTC is Monday 10:00 in Tokyo — open there, shut in UTC.
	now := time.Date(2026, 8, 17, 1, 0, 0, 0, time.UTC)

	assert.Equal(t, ActionDefer, PlanNext(0, threeStep(), now, businessHours, time.UTC, 1).Action)
	assert.Equal(t, ActionSend, PlanNext(0, threeStep(), now, businessHours, tokyo, 1).Action)
}

func TestPlanNextPicksVariants(t *testing.T) {
	steps := []*entity.SequenceStep{
		{Id: 1, StepOrder: 1, VariantGroup: "a", Subject: "A"},
		{Id: 2, StepOrder: 1, VariantGroup: "b", Subject: "B"},
		{Id: 3, StepOrder: 2, DelayDays: 2},
	}
	now := date(2026, 8, 17, 10, 0)

	a := PlanNext(0, steps, now, businessHours, time.UTC, 0)
	b := PlanNext(0, steps, now, businessHours, time.UTC, 1)

	assert.Equal(t, "A", a.Step.Subject)
	assert.Equal(t, "B", b.Step.Subject)
	// Both arms still schedule the shared step 2.
	assert.False(t, a.IsLast)
	assert.False(t, b.IsLast)
}

func TestPlanNextNilLocationDoesNotPanic(t *testing.T) {
	p := PlanNext(0, threeStep(), date(2026, 8, 17, 10, 0), businessHours, nil, 1)
	assert.Equal(t, ActionSend, p.Action)
}
