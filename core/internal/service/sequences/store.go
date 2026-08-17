package sequences

import (
	"context"
	"fmt"
	"time"

	"billionmail-core/internal/model/entity"

	"github.com/gogf/gf/v2/database/gdb"

	"github.com/gogf/gf/v2/frame/g"
)

// Sequence lifecycle, distinct from the per-enrollment flow in flow.go.
const (
	SeqDraft    = "draft"
	SeqActive   = "active"
	SeqPaused   = "paused"
	SeqArchived = "archived"
)

// IsValidSequenceStatus reports whether s is a known sequence status.
func IsValidSequenceStatus(s string) bool {
	switch s {
	case SeqDraft, SeqActive, SeqPaused, SeqArchived:
		return true
	}
	return false
}

// Validate checks the parts of a sequence that must hold before it can send.
// It is called on both create and update so a bad window cannot be smuggled in
// by an edit.
func Validate(sendingWindow, timezoneMode, timezone string) error {
	if _, err := ParseSendingWindow(sendingWindow); err != nil {
		return err
	}

	if timezoneMode != "" && timezoneMode != TimezoneAccount && timezoneMode != TimezoneLead {
		return fmt.Errorf("sequences: timezone_mode must be %q or %q", TimezoneAccount, TimezoneLead)
	}

	if timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return fmt.Errorf("sequences: unknown timezone %q", timezone)
		}
	}

	return nil
}

// Create stores a new sequence and returns its ID.
func Create(ctx context.Context, seq *entity.Sequence) (int, error) {
	if err := Validate(seq.SendingWindow, seq.TimezoneMode, seq.Timezone); err != nil {
		return 0, err
	}

	now := int(time.Now().Unix())

	if seq.TimezoneMode == "" {
		seq.TimezoneMode = TimezoneAccount
	}
	if seq.Timezone == "" {
		seq.Timezone = "UTC"
	}

	result, err := g.DB().Ctx(ctx).Model("bm_sequences").Insert(g.Map{
		"name":           seq.Name,
		"status":         SeqDraft,
		"from_address":   seq.FromAddress,
		"from_name":      seq.FromName,
		"sending_window": seq.SendingWindow,
		"timezone_mode":  seq.TimezoneMode,
		"timezone":       seq.Timezone,
		"daily_limit":    seq.DailyLimit,
		"stop_on_reply":  seq.StopOnReply,
		"track_open":     seq.TrackOpen,
		"track_click":    seq.TrackClick,
		"group_id":       seq.GroupId,
		"create_time":    now,
		"update_time":    now,
	})
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()

	return int(id), err
}

// Update applies the supplied fields to a sequence. Only non-zero fields are
// written, so a partial update from the UI cannot blank the rest.
func Update(ctx context.Context, id int, fields g.Map) error {
	if len(fields) == 0 {
		return nil
	}

	// Re-validate against the merged result, since a window is only meaningful
	// alongside the mode and zone it will be evaluated with.
	current, err := Get(ctx, id)
	if err != nil {
		return err
	}
	if current == nil {
		return fmt.Errorf("sequences: sequence %d not found", id)
	}

	merged := func(key, fallback string) string {
		if v, ok := fields[key]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
		return fallback
	}

	if err := Validate(
		merged("sending_window", current.SendingWindow),
		merged("timezone_mode", current.TimezoneMode),
		merged("timezone", current.Timezone),
	); err != nil {
		return err
	}

	fields["update_time"] = int(time.Now().Unix())

	_, err = g.DB().Ctx(ctx).Model("bm_sequences").Where("id", id).Data(fields).Update()

	return err
}

// SetStatus moves a sequence between draft, active, paused and archived.
func SetStatus(ctx context.Context, id int, status string) error {
	if !IsValidSequenceStatus(status) {
		return fmt.Errorf("sequences: unknown sequence status %q", status)
	}

	// Activating a sequence with no steps would spin the scheduler forever
	// without ever sending anything.
	if status == SeqActive {
		steps, err := LoadSteps(ctx, id)
		if err != nil {
			return err
		}
		if len(steps) == 0 {
			return fmt.Errorf("sequences: cannot activate a sequence with no steps")
		}
	}

	_, err := g.DB().Ctx(ctx).Model("bm_sequences").
		Where("id", id).
		Data(g.Map{"status": status, "update_time": int(time.Now().Unix())}).
		Update()

	return err
}

// Delete removes a sequence. Steps and enrollments cascade at the schema level.
func Delete(ctx context.Context, id int) error {
	_, err := g.DB().Ctx(ctx).Model("bm_sequences").Where("id", id).Delete()
	return err
}

// Get loads one sequence, returning nil when it does not exist.
func Get(ctx context.Context, id int) (*entity.Sequence, error) {
	var seq *entity.Sequence

	if err := g.DB().Ctx(ctx).Model("bm_sequences").Where("id", id).Scan(&seq); err != nil {
		return nil, err
	}

	return seq, nil
}

// List returns a page of sequences plus the total matching count.
func List(ctx context.Context, page, pageSize int, keyword, status string) (int, []*entity.Sequence, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	model := g.DB().Ctx(ctx).Model("bm_sequences")

	if keyword != "" {
		model = model.WhereLike("name", "%"+keyword+"%")
	}
	if status != "" {
		model = model.Where("status", status)
	}

	total, err := model.Clone().Count()
	if err != nil {
		return 0, nil, err
	}

	var list []*entity.Sequence
	err = model.Order("id DESC").Page(page, pageSize).Scan(&list)

	return total, list, err
}

// EnrollmentCounts is the per-status enrollment tally for a sequence.
type EnrollmentCounts struct {
	Total   int
	Active  int
	Replied int
}

// CountEnrollments tallies a sequence's enrollments by status in one query.
func CountEnrollments(ctx context.Context, sequenceId int) (EnrollmentCounts, error) {
	var counts EnrollmentCounts

	const sql = `
		SELECT
			COUNT(1) AS total,
			COUNT(1) FILTER (WHERE status = ?) AS active,
			COUNT(1) FILTER (WHERE status = ?) AS replied
		FROM bm_sequence_enrollments
		WHERE sequence_id = ?`

	record, err := g.DB().Ctx(ctx).GetOne(ctx, sql, StatusActive, StatusReplied, sequenceId)
	if err != nil {
		return counts, err
	}

	counts.Total = record["total"].Int()
	counts.Active = record["active"].Int()
	counts.Replied = record["replied"].Int()

	return counts, nil
}

// ValidateSteps checks a proposed step list before it is written. Rejecting bad
// copy here is what keeps the scheduler from discovering the problem later,
// halfway through a live send.
func ValidateSteps(steps []*entity.SequenceStep) error {
	if len(steps) == 0 {
		return fmt.Errorf("sequences: a sequence needs at least one step")
	}

	for i, s := range steps {
		if s == nil {
			return fmt.Errorf("sequences: step %d is empty", i+1)
		}
		if s.Body == "" && s.TemplateId == 0 {
			return fmt.Errorf("sequences: step %d needs either a body or a template", i+1)
		}
		if s.DelayDays < 0 || s.DelayHours < 0 {
			return fmt.Errorf("sequences: step %d has a negative delay", i+1)
		}
		// The opening step must carry a subject; later steps may leave it blank
		// to continue the thread.
		if i == 0 && s.Subject == "" {
			return fmt.Errorf("sequences: the first step needs a subject")
		}
		// A zero delay on a follow-up would fire it in the same scheduler pass
		// as the step before it, which reads as a glitch to the recipient.
		if i > 0 && s.DelayDays == 0 && s.DelayHours == 0 {
			return fmt.Errorf("sequences: step %d needs a delay after the previous step", i+1)
		}
	}

	return nil
}

// SaveSteps replaces a sequence's step list wholesale. The UI edits the flow as
// a unit, so replacing is both simpler and safer than diffing: it cannot leave
// orphaned orders behind.
//
// Steps that keep their ID keep their backing template, so editing step 3 does
// not invalidate the copy already queued for step 2.
func SaveSteps(ctx context.Context, sequenceId int, steps []*entity.SequenceStep) error {
	if err := ValidateSteps(steps); err != nil {
		return err
	}

	now := int(time.Now().Unix())

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		keep := make([]int, 0, len(steps))

		for i, s := range steps {
			order := i + 1

			data := g.Map{
				"sequence_id":    sequenceId,
				"step_order":     order,
				"channel":        "email",
				"delay_days":     s.DelayDays,
				"delay_hours":    s.DelayHours,
				"subject":        s.Subject,
				"body":           s.Body,
				"template_id":    s.TemplateId,
				"variant_group":  s.VariantGroup,
				"step_condition": s.Condition,
				"plain_text":     s.PlainText,
				"update_time":    now,
			}

			if s.Id > 0 {
				if _, err := tx.Model("bm_sequence_steps").
					Where("id", s.Id).
					Where("sequence_id", sequenceId).
					Data(data).
					Update(); err != nil {
					return err
				}
				keep = append(keep, s.Id)
				continue
			}

			data["create_time"] = now

			result, err := tx.Model("bm_sequence_steps").Insert(data)
			if err != nil {
				return err
			}

			id, err := result.LastInsertId()
			if err != nil {
				return err
			}

			keep = append(keep, int(id))
		}

		// Anything the caller dropped from the list is removed.
		del := tx.Model("bm_sequence_steps").Where("sequence_id", sequenceId)
		if len(keep) > 0 {
			del = del.WhereNotIn("id", keep)
		}

		_, err := del.Delete()

		return err
	})
}

// Enroll adds contacts to a sequence. Contacts already enrolled are skipped
// rather than restarted, so re-running an enrollment is safe.
//
// Either groupId or contactIds may be supplied; groupId enrolls every active,
// confirmed contact in that group.
func Enroll(ctx context.Context, sequenceId, groupId int, contactIds []int, startNow bool) (enrolled int, skipped int, err error) {
	seq, err := Get(ctx, sequenceId)
	if err != nil {
		return 0, 0, err
	}
	if seq == nil {
		return 0, 0, fmt.Errorf("sequences: sequence %d not found", sequenceId)
	}

	steps, err := LoadSteps(ctx, sequenceId)
	if err != nil {
		return 0, 0, err
	}
	if len(steps) == 0 {
		return 0, 0, fmt.Errorf("sequences: sequence %d has no steps to enroll into", sequenceId)
	}

	contacts, err := loadEnrollableContacts(ctx, groupId, contactIds)
	if err != nil {
		return 0, 0, err
	}
	if len(contacts) == 0 {
		return 0, 0, nil
	}

	window, err := ParseSendingWindow(seq.SendingWindow)
	if err != nil {
		return 0, 0, err
	}

	first := StepsForOrder(steps, 1)
	if len(first) == 0 {
		return 0, 0, fmt.Errorf("sequences: sequence %d has no step 1", sequenceId)
	}

	status := StatusPending
	if startNow {
		status = StatusActive
	}

	// Contacts already in this sequence are left exactly as they are — a
	// re-enroll must never restart someone mid-flight, or reopen a contact who
	// replied or opted out.
	existing, err := enrolledContactIds(ctx, sequenceId)
	if err != nil {
		return 0, 0, err
	}

	now := time.Now()
	nowUnix := int(now.Unix())

	rows := make([]map[string]interface{}, 0, len(contacts))

	for _, c := range contacts {
		if existing[c.Id] {
			continue
		}

		leadTZ := ""
		if c.Attribs != nil {
			leadTZ = c.Attribs[LeadTimezoneAttrib]
		}

		loc := ResolveLocation(seq.TimezoneMode, seq.Timezone, leadTZ)
		due := NextRunAt(now, first[0].DelayDays, first[0].DelayHours, window, loc)

		rows = append(rows, g.Map{
			"sequence_id":  sequenceId,
			"contact_id":   c.Id,
			"email":        c.Email,
			"current_step": 0,
			"next_run_at":  int(due.Unix()),
			"status":       status,
			"create_time":  nowUnix,
			"update_time":  nowUnix,
		})
	}

	skipped = len(contacts) - len(rows)

	if len(rows) == 0 {
		return 0, skipped, nil
	}

	// InsertIgnore becomes ON CONFLICT DO NOTHING on pgsql, which closes the
	// race between the check above and this write.
	if _, err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").Data(rows).InsertIgnore(); err != nil {
		return 0, 0, err
	}

	return len(rows), skipped, nil
}

// enrolledContactIds returns the contacts already enrolled in a sequence.
func enrolledContactIds(ctx context.Context, sequenceId int) (map[int]bool, error) {
	values, err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").
		Where("sequence_id", sequenceId).
		Array("contact_id")
	if err != nil {
		return nil, err
	}

	out := make(map[int]bool, len(values))
	for _, v := range values {
		out[v.Int()] = true
	}

	return out, nil
}

// loadEnrollableContacts resolves the contacts to enroll: an explicit ID list
// when given, otherwise every active contact in a group.
func loadEnrollableContacts(ctx context.Context, groupId int, contactIds []int) ([]*entity.Contact, error) {
	model := g.DB().Ctx(ctx).Model("bm_contacts").Where("active", 1)

	switch {
	case len(contactIds) > 0:
		model = model.WhereIn("id", contactIds)
	case groupId > 0:
		model = model.Where("group_id", groupId)
	default:
		return nil, fmt.Errorf("sequences: enrollment needs either a group or a contact list")
	}

	var contacts []*entity.Contact
	err := model.Scan(&contacts)

	return contacts, err
}

// ListEnrollments returns a page of a sequence's enrollments.
func ListEnrollments(ctx context.Context, sequenceId, page, pageSize int, status string) (int, []*entity.SequenceEnrollment, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	model := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").Where("sequence_id", sequenceId)

	if status != "" {
		model = model.Where("status", status)
	}

	total, err := model.Clone().Count()
	if err != nil {
		return 0, nil, err
	}

	var list []*entity.SequenceEnrollment
	err = model.Order("id DESC").Page(page, pageSize).Scan(&list)

	return total, list, err
}

// SetEnrollmentStatus moves one enrollment through the flow, refusing moves the
// state machine does not allow.
func SetEnrollmentStatus(ctx context.Context, id int, to string) error {
	var e *entity.SequenceEnrollment

	if err := g.DB().Ctx(ctx).Model("bm_sequence_enrollments").Where("id", id).Scan(&e); err != nil {
		return err
	}
	if e == nil {
		return fmt.Errorf("sequences: enrollment %d not found", id)
	}

	return setStatus(ctx, e, to)
}
