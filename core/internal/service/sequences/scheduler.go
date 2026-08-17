package sequences

import (
	"context"
	"fmt"
	"time"

	"billionmail-core/internal/model/entity"
	"billionmail-core/internal/service/batch_mail"

	"github.com/gogf/gf/v2/frame/g"
)

const (
	// claimBatchSize caps how many enrollments one sequence advances per tick,
	// so a large list cannot monopolise a scheduler pass.
	claimBatchSize = 200

	// claimLeaseSeconds is how far a claimed enrollment's next_run_at is pushed
	// while it is being processed. It doubles as crash recovery: if the process
	// dies mid-pass, the enrollment simply comes due again after the lease.
	claimLeaseSeconds = 300
)

// ProcessDueEnrollments advances every active sequence by one scheduler pass.
// It is the timer entry point and mirrors batch_mail.ProcessEmailTasks: it
// decides *what* to send and hands the actual delivery to the existing
// TaskExecutor by materializing email_tasks and recipient_info rows.
func ProcessDueEnrollments(ctx context.Context) {
	var seqs []*entity.Sequence

	err := g.DB().Ctx(ctx).Model("bm_sequences").
		Where("status", "active").
		Order("id ASC").
		Scan(&seqs)

	if err != nil {
		g.Log().Errorf(ctx, "sequences: failed to load active sequences: %v", err)
		return
	}

	for _, seq := range seqs {
		if err := processSequence(ctx, seq); err != nil {
			g.Log().Errorf(ctx, "sequences: sequence %d failed: %v", seq.Id, err)
		}
	}
}

// processSequence runs one pass over a single sequence's due enrollments.
func processSequence(ctx context.Context, seq *entity.Sequence) error {
	steps, err := LoadSteps(ctx, seq.Id)
	if err != nil {
		return fmt.Errorf("load steps: %w", err)
	}
	if len(steps) == 0 {
		return nil
	}

	window, err := ParseSendingWindow(seq.SendingWindow)
	if err != nil {
		// A malformed window must not silently unleash round-the-clock sending.
		g.Log().Errorf(ctx, "sequences: sequence %d has an invalid sending window, skipping: %v", seq.Id, err)
		return nil
	}

	limit := claimBatchSize
	if seq.DailyLimit > 0 {
		remaining, err := remainingDailyBudget(ctx, seq)
		if err != nil {
			return fmt.Errorf("daily budget: %w", err)
		}
		if remaining <= 0 {
			return nil
		}
		if remaining < limit {
			limit = remaining
		}
	}

	enrollments, err := claimDue(ctx, seq.Id, limit)
	if err != nil {
		return fmt.Errorf("claim due enrollments: %w", err)
	}
	if len(enrollments) == 0 {
		return nil
	}

	leadZones := map[int]string{}
	if seq.TimezoneMode == TimezoneLead {
		leadZones = loadLeadTimezones(ctx, enrollments)
	}

	now := time.Now()

	// Enrollments due for the same step share one email_tasks row, so a
	// thousand contacts on step 2 cost one task rather than a thousand.
	batched := map[int][]*entity.SequenceEnrollment{}
	stepsById := map[int]*entity.SequenceStep{}
	plans := map[int]Plan{}

	for _, e := range enrollments {
		loc := ResolveLocation(seq.TimezoneMode, seq.Timezone, leadZones[e.ContactId])
		plan := PlanNext(e.CurrentStep, steps, now, window, loc, e.Id)

		switch plan.Action {
		case ActionFinish:
			if err := setStatus(ctx, e, StatusFinished); err != nil {
				g.Log().Errorf(ctx, "sequences: enrollment %d could not finish: %v", e.Id, err)
			}

		case ActionDefer:
			if err := deferEnrollment(ctx, e, plan.NextRunAt); err != nil {
				g.Log().Errorf(ctx, "sequences: enrollment %d could not defer: %v", e.Id, err)
			}

		case ActionSend:
			batched[plan.Step.Id] = append(batched[plan.Step.Id], e)
			stepsById[plan.Step.Id] = plan.Step
			plans[e.Id] = plan
		}
	}

	for stepId, group := range batched {
		if err := materializeStep(ctx, seq, stepsById[stepId], group, plans); err != nil {
			g.Log().Errorf(ctx, "sequences: step %d of sequence %d failed to materialize: %v", stepId, seq.Id, err)
		}
	}

	return nil
}

// LoadSteps returns a sequence's steps in send order.
func LoadSteps(ctx context.Context, sequenceId int) ([]*entity.SequenceStep, error) {
	var steps []*entity.SequenceStep

	err := g.DB().Ctx(ctx).Model("bm_sequence_steps").
		Where("sequence_id", sequenceId).
		Order("step_order ASC, id ASC").
		Scan(&steps)

	return steps, err
}

// claimDue atomically takes ownership of the enrollments that have come due.
//
// The lease is the point: selecting and then updating in two statements lets a
// second scheduler pass grab the same rows and send twice. SKIP LOCKED plus a
// pushed-forward next_run_at means a row is claimed by exactly one pass, and is
// automatically retried if that pass dies.
func claimDue(ctx context.Context, sequenceId, limit int) ([]*entity.SequenceEnrollment, error) {
	if limit <= 0 {
		return nil, nil
	}

	now := time.Now().Unix()

	const sql = `
		UPDATE bm_sequence_enrollments
		SET next_run_at = ?, update_time = ?
		WHERE id IN (
			SELECT id FROM bm_sequence_enrollments
			WHERE sequence_id = ? AND status = ? AND next_run_at <= ?
			ORDER BY next_run_at ASC
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, sequence_id, contact_id, email, current_step, next_run_at,
		          status, thread_message_id, last_task_id, last_error, failure_count,
		          create_time, update_time`

	result, err := g.DB().Ctx(ctx).Query(ctx, sql,
		now+claimLeaseSeconds, now,
		sequenceId, StatusActive, now,
		limit,
	)
	if err != nil {
		return nil, err
	}

	var out []*entity.SequenceEnrollment
	if err := result.Structs(&out); err != nil {
		return nil, err
	}

	return out, nil
}

// remainingDailyBudget reports how many more sends a sequence may make today.
// "Today" is measured in the sequence's own timezone, so a daily cap resets at
// local midnight rather than at UTC midnight.
func remainingDailyBudget(ctx context.Context, seq *entity.Sequence) (int, error) {
	loc := ResolveLocation(TimezoneAccount, seq.Timezone, "")
	startOfDay := StartOfDay(time.Now(), loc).Unix()

	const sql = `
		SELECT COUNT(1) FROM recipient_info r
		JOIN bm_sequence_enrollments e ON r.enrollment_id = e.id
		WHERE e.sequence_id = ? AND r.create_time >= ?`

	value, err := g.DB().Ctx(ctx).GetValue(ctx, sql, seq.Id, startOfDay)
	if err != nil {
		return 0, err
	}

	remaining := seq.DailyLimit - value.Int()
	if remaining < 0 {
		remaining = 0
	}

	return remaining, nil
}

// loadLeadTimezones reads the contacts' timezone attribute in one query. A
// failure here is not fatal: ResolveLocation falls back to the sequence zone.
func loadLeadTimezones(ctx context.Context, enrollments []*entity.SequenceEnrollment) map[int]string {
	ids := make([]int, 0, len(enrollments))
	for _, e := range enrollments {
		ids = append(ids, e.ContactId)
	}

	zones := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return zones
	}

	var contacts []*entity.Contact
	if err := g.DB().Ctx(ctx).Model("bm_contacts").WhereIn("id", ids).Scan(&contacts); err != nil {
		g.Log().Errorf(ctx, "sequences: failed to load lead timezones: %v", err)
		return zones
	}

	for _, c := range contacts {
		if c.Attribs == nil {
			continue
		}
		if tz := c.Attribs[LeadTimezoneAttrib]; tz != "" {
			zones[c.Id] = tz
		}
	}

	return zones
}

// materializeStep turns one step plus its due enrollments into the email_tasks
// and recipient_info rows the existing TaskExecutor already knows how to send.
func materializeStep(ctx context.Context, seq *entity.Sequence, step *entity.SequenceStep, group []*entity.SequenceEnrollment, plans map[int]Plan) error {
	if step == nil || len(group) == 0 {
		return nil
	}

	templateId, err := ensureStepTemplate(ctx, step)
	if err != nil {
		return fmt.Errorf("ensure template: %w", err)
	}

	taskId, err := batch_mail.CreateTask(ctx, batch_mail.CreateTaskArgs{
		Addresser:  seq.FromAddress,
		Subject:    stepSubject(seq, step),
		FullName:   seq.FromName,
		TemplateId: templateId,
		TrackOpen:  seq.TrackOpen,
		TrackClick: seq.TrackClick,
		StartTime:  int(time.Now().Unix()),
		GroupId:    seq.GroupId,
		Remark:     fmt.Sprintf("sequence %d step %d", seq.Id, step.StepOrder),
	})
	if err != nil {
		return fmt.Errorf("create task: %w", err)
	}

	now := int(time.Now().Unix())
	rows := make([]map[string]interface{}, 0, len(group))

	for _, e := range group {
		rows = append(rows, g.Map{
			"task_id":       taskId,
			"recipient":     e.Email,
			"is_sent":       0,
			"sent_time":     0,
			"message_id":    "",
			"enrollment_id": e.Id,
			"step_id":       step.Id,
			"create_time":   now,
		})
	}

	if _, err := g.DB().Ctx(ctx).Model("recipient_info").Data(rows).Insert(); err != nil {
		return fmt.Errorf("insert recipients: %w", err)
	}

	if err := batch_mail.UpdateRecipientCount(ctx, taskId, len(rows)); err != nil {
		g.Log().Warningf(ctx, "sequences: could not set recipient count on task %d: %v", taskId, err)
	}

	// Advance each enrollment past the step now queued for it.
	for _, e := range group {
		plan := plans[e.Id]

		next := 0
		if !plan.NextRunAt.IsZero() {
			next = int(plan.NextRunAt.Unix())
		}

		update := g.Map{
			"current_step": step.StepOrder,
			"next_run_at":  next,
			"last_task_id": taskId,
			"update_time":  now,
		}

		if _, err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").
			Where("id", e.Id).
			Data(update).
			Update(); err != nil {
			g.Log().Errorf(ctx, "sequences: failed to advance enrollment %d: %v", e.Id, err)
		}
	}

	g.Log().Infof(ctx, "sequences: sequence %d step %d queued %d recipients as task %d",
		seq.Id, step.StepOrder, len(rows), taskId)

	return nil
}

// stepSubject resolves the subject line for a step. A blank subject means the
// step continues the existing thread, which mail clients render by reusing the
// opening subject with a Re: prefix.
func stepSubject(seq *entity.Sequence, step *entity.SequenceStep) string {
	if step.Subject != "" {
		return step.Subject
	}
	return fmt.Sprintf("Re: %s", seq.Name)
}

// ensureStepTemplate gives a step a row in email_templates, because the
// TaskExecutor renders from a template ID rather than from inline content. A
// step that carries its own body keeps that template in sync on every send, so
// editing the step copy takes effect on the next step that goes out.
func ensureStepTemplate(ctx context.Context, step *entity.SequenceStep) (int, error) {
	// A step pointing at a shared template with no inline body uses it as-is.
	if step.Body == "" {
		if step.TemplateId > 0 {
			return step.TemplateId, nil
		}
		return 0, fmt.Errorf("step %d has neither a body nor a template", step.Id)
	}

	now := int(time.Now().Unix())

	if step.TemplateId > 0 {
		_, err := g.DB().Ctx(ctx).Model("email_templates").
			Where("id", step.TemplateId).
			Data(g.Map{"content": step.Body, "update_time": now}).
			Update()

		return step.TemplateId, err
	}

	result, err := g.DB().Ctx(ctx).Model("email_templates").Insert(g.Map{
		"temp_name":   fmt.Sprintf("sequence step %d", step.Id),
		"content":     step.Body,
		"add_type":    0,
		"create_time": now,
		"update_time": now,
	})
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	if _, err := g.DB().Ctx(ctx).Model("bm_sequence_steps").
		Where("id", step.Id).
		Data(g.Map{"template_id": id}).
		Update(); err != nil {
		return 0, err
	}

	step.TemplateId = int(id)

	return int(id), nil
}

// setStatus moves an enrollment through the flow, refusing illegal moves.
func setStatus(ctx context.Context, e *entity.SequenceEnrollment, to string) error {
	next, err := Transition(e.Status, to)
	if err != nil {
		return err
	}

	if _, err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").
		Where("id", e.Id).
		Data(g.Map{
			"status":      next,
			"next_run_at": 0,
			"update_time": int(time.Now().Unix()),
		}).
		Update(); err != nil {
		return err
	}

	e.Status = next

	return nil
}

// deferEnrollment pushes a due-but-unsendable enrollment to the next moment its
// sending window opens.
func deferEnrollment(ctx context.Context, e *entity.SequenceEnrollment, at time.Time) error {
	_, err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").
		Where("id", e.Id).
		Data(g.Map{
			"next_run_at": int(at.Unix()),
			"update_time": int(time.Now().Unix()),
		}).
		Update()

	return err
}
