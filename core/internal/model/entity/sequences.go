package entity

// Sequence is a multi-step cold outreach campaign. Unlike an EmailTask, which
// blasts one template once, a sequence walks each enrolled contact through an
// ordered list of steps with delays between them.
type Sequence struct {
	Id            int    `json:"id"             dc:"Sequence ID"`
	Name          string `json:"name"           dc:"Sequence Name"`
	Status        string `json:"status"         dc:"Status(draft/active/paused/archived)"`
	FromAddress   string `json:"from_address"   dc:"Sending mailbox address"`
	FromName      string `json:"from_name"      dc:"Sender display name"`
	SendingWindow string `json:"sending_window" dc:"JSON sending window (weekdays + hour range)"`
	TimezoneMode  string `json:"timezone_mode"  dc:"Which clock the window follows(account/lead)"`
	Timezone      string `json:"timezone"       dc:"IANA account timezone, used when timezone_mode=account"`
	DailyLimit    int    `json:"daily_limit"    dc:"Max sends per day for this sequence(0 = unlimited)"`
	StopOnReply   int    `json:"stop_on_reply"  dc:"Halt an enrollment when the contact replies"`
	TrackOpen     int    `json:"track_open"     dc:"Embed the open-tracking pixel"`
	TrackClick    int    `json:"track_click"    dc:"Rewrite links for click tracking"`
	GroupId       int    `json:"group_id"       dc:"Contact group enrolled into this sequence"`
	CreateTime    int    `json:"create_time"    dc:"Create Time"`
	UpdateTime    int    `json:"update_time"    dc:"Update Time"`
}

// SequenceStep is one message in a sequence. Delays are measured from the
// moment the previous step was sent; the first step's delay is measured from
// enrollment.
type SequenceStep struct {
	Id           int    `json:"id"            dc:"Step ID"`
	SequenceId   int    `json:"sequence_id"   dc:"Owning sequence"`
	StepOrder    int    `json:"step_order"    dc:"1-based position in the sequence"`
	Channel      string `json:"channel"       dc:"Delivery channel; only 'email' is implemented"`
	DelayDays    int    `json:"delay_days"    dc:"Days to wait after the previous step"`
	DelayHours   int    `json:"delay_hours"   dc:"Additional hours to wait after the previous step"`
	Subject      string `json:"subject"       dc:"Subject line; empty means reply in the existing thread"`
	Body         string `json:"body"          dc:"Message body, may contain merge tags and spintax"`
	TemplateId   int    `json:"template_id"   dc:"Optional email_templates ID used instead of body"`
	VariantGroup string `json:"variant_group" dc:"A/B variant label; steps sharing a label are alternatives"`
	Condition    string `json:"step_condition" dc:"JSON predicate gating this step"`
	PlainText    int    `json:"plain_text"    dc:"Send as plain text rather than HTML"`
	CreateTime   int    `json:"create_time"   dc:"Create Time"`
	UpdateTime   int    `json:"update_time"   dc:"Update Time"`
}

// SequenceEnrollment tracks one contact's progress through one sequence. Its
// Status is governed by the state machine in service/sequences/flow.go.
type SequenceEnrollment struct {
	Id              int    `json:"id"                dc:"Enrollment ID"`
	SequenceId      int    `json:"sequence_id"       dc:"Owning sequence"`
	ContactId       int    `json:"contact_id"        dc:"bm_contacts ID"`
	Email           string `json:"email"             dc:"Denormalized recipient address"`
	CurrentStep     int    `json:"current_step"      dc:"Step order last sent; 0 before the first send"`
	NextRunAt       int    `json:"next_run_at"       dc:"Unix time the next step becomes due"`
	Status          string `json:"status"            dc:"Enrollment state"`
	ThreadMessageId string `json:"thread_message_id" dc:"Message-ID of step 1, used to thread follow-ups"`
	LastTaskId      int    `json:"last_task_id"      dc:"email_tasks row materialized for the last step"`
	LastError       string `json:"last_error"        dc:"Why the enrollment last failed, if it did"`
	FailureCount    int    `json:"failure_count"     dc:"Consecutive send failures"`
	CreateTime      int    `json:"create_time"       dc:"Create Time"`
	UpdateTime      int    `json:"update_time"       dc:"Update Time"`
}
