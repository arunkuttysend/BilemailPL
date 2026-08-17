package sequences

import (
	"testing"

	"billionmail-core/internal/model/entity"

	"github.com/stretchr/testify/assert"
)

func TestIsValidSequenceStatus(t *testing.T) {
	for _, s := range []string{SeqDraft, SeqActive, SeqPaused, SeqArchived} {
		assert.True(t, IsValidSequenceStatus(s), "expected %q to be valid", s)
	}

	for _, s := range []string{"", "running", "ACTIVE", StatusReplied} {
		assert.False(t, IsValidSequenceStatus(s), "expected %q to be invalid", s)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name     string
		window   string
		mode     string
		timezone string
		wantErr  bool
	}{
		{name: "all defaults"},
		{name: "business hours in account mode", window: `{"weekdays":[1,2,3,4,5],"start_hour":9,"end_hour":17}`, mode: TimezoneAccount, timezone: "UTC"},
		{name: "lead mode", mode: TimezoneLead, timezone: "America/New_York"},
		{name: "malformed window", window: `{oops`, wantErr: true},
		{name: "incoherent window", window: `{"start_hour":20,"end_hour":8}`, wantErr: true},
		{name: "unknown timezone mode", mode: "solar", wantErr: true},
		{name: "unknown timezone", timezone: "Mars/Olympus_Mons", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.window, tt.mode, tt.timezone)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateSteps(t *testing.T) {
	valid := func() []*entity.SequenceStep {
		return []*entity.SequenceStep{
			{Subject: "Quick question", Body: "Hi {{ .Subscriber.first_name }}"},
			{Body: "Bumping this", DelayDays: 3},
			{Body: "Closing the loop", DelayDays: 4},
		}
	}

	t.Run("a well-formed sequence passes", func(t *testing.T) {
		assert.NoError(t, ValidateSteps(valid()))
	})

	t.Run("empty list is rejected", func(t *testing.T) {
		assert.Error(t, ValidateSteps(nil))
		assert.Error(t, ValidateSteps([]*entity.SequenceStep{}))
	})

	t.Run("nil step is rejected", func(t *testing.T) {
		assert.Error(t, ValidateSteps([]*entity.SequenceStep{nil}))
	})

	t.Run("first step must have a subject", func(t *testing.T) {
		steps := valid()
		steps[0].Subject = ""
		assert.Error(t, ValidateSteps(steps))
	})

	t.Run("later steps may omit the subject to stay in thread", func(t *testing.T) {
		steps := valid()
		assert.Equal(t, "", steps[1].Subject)
		assert.NoError(t, ValidateSteps(steps))
	})

	t.Run("a step needs a body or a template", func(t *testing.T) {
		steps := valid()
		steps[1].Body = ""
		assert.Error(t, ValidateSteps(steps))

		steps[1].TemplateId = 7
		assert.NoError(t, ValidateSteps(steps))
	})

	t.Run("negative delays are rejected", func(t *testing.T) {
		steps := valid()
		steps[1].DelayDays = -1
		assert.Error(t, ValidateSteps(steps))

		steps = valid()
		steps[2].DelayHours = -5
		assert.Error(t, ValidateSteps(steps))
	})

	t.Run("follow-ups need a delay", func(t *testing.T) {
		steps := valid()
		steps[1].DelayDays = 0
		steps[1].DelayHours = 0
		assert.Error(t, ValidateSteps(steps), "a zero-delay follow-up would fire in the same pass as step 1")
	})

	t.Run("an hours-only delay is enough", func(t *testing.T) {
		steps := valid()
		steps[1].DelayDays = 0
		steps[1].DelayHours = 6
		assert.NoError(t, ValidateSteps(steps))
	})

	t.Run("the first step may start immediately", func(t *testing.T) {
		steps := valid()
		assert.Equal(t, 0, steps[0].DelayDays)
		assert.Equal(t, 0, steps[0].DelayHours)
		assert.NoError(t, ValidateSteps(steps))
	})
}
