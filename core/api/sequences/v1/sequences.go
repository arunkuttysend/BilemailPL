package v1

import (
	"billionmail-core/utility/types/api_v1"

	"github.com/gogf/gf/v2/frame/g"
)

// SequenceInfo is a sequence as returned to the UI.
type SequenceInfo struct {
	Id            int    `json:"id"             dc:"Sequence ID"`
	Name          string `json:"name"           dc:"Sequence name"`
	Status        string `json:"status"         dc:"draft/active/paused/archived"`
	FromAddress   string `json:"from_address"   dc:"Sending mailbox"`
	FromName      string `json:"from_name"      dc:"Sender display name"`
	SendingWindow string `json:"sending_window" dc:"JSON sending window; blank means always open"`
	TimezoneMode  string `json:"timezone_mode"  dc:"account/lead"`
	Timezone      string `json:"timezone"       dc:"IANA zone used when timezone_mode=account"`
	DailyLimit    int    `json:"daily_limit"    dc:"Max sends per day, 0 for unlimited"`
	StopOnReply   int    `json:"stop_on_reply"  dc:"Halt an enrollment when the contact replies"`
	TrackOpen     int    `json:"track_open"     dc:"Embed the open-tracking pixel"`
	TrackClick    int    `json:"track_click"    dc:"Rewrite links for click tracking"`
	GroupId       int    `json:"group_id"       dc:"Contact group"`
	StepCount     int    `json:"step_count"     dc:"Number of steps"`
	ActiveCount   int    `json:"active_count"   dc:"Enrollments still running"`
	TotalCount    int    `json:"total_count"    dc:"Enrollments ever created"`
	RepliedCount  int    `json:"replied_count"  dc:"Enrollments halted by a reply"`
	CreateTime    int    `json:"create_time"    dc:"Create time"`
	UpdateTime    int    `json:"update_time"    dc:"Update time"`
}

// StepInfo is one step of a sequence.
type StepInfo struct {
	Id            int    `json:"id"             dc:"Step ID, 0 when creating"`
	StepOrder     int    `json:"step_order"     dc:"1-based position"`
	DelayDays     int    `json:"delay_days"     dc:"Days to wait after the previous step"`
	DelayHours    int    `json:"delay_hours"    dc:"Additional hours to wait"`
	Subject       string `json:"subject"        dc:"Subject; blank continues the existing thread"`
	Body          string `json:"body"           dc:"Body, may contain merge tags and spintax"`
	TemplateId    int    `json:"template_id"    dc:"Shared template used instead of body"`
	VariantGroup  string `json:"variant_group"  dc:"A/B variant label"`
	StepCondition string `json:"step_condition" dc:"JSON predicate gating this step"`
	PlainText     int    `json:"plain_text"     dc:"Send as plain text rather than HTML"`
}

// ---------- sequences ----------

type CreateSequenceReq struct {
	g.Meta        `path:"/sequences/create" method:"post" tags:"Sequences" summary:"Create a sequence"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Name          string `json:"name"           v:"required|length:1,255" dc:"Sequence name"`
	FromAddress   string `json:"from_address"   v:"required|email"        dc:"Sending mailbox"`
	FromName      string `json:"from_name"      dc:"Sender display name"`
	SendingWindow string `json:"sending_window" dc:"JSON sending window; blank means always open"`
	TimezoneMode  string `json:"timezone_mode"  v:"in:account,lead" dc:"account/lead"`
	Timezone      string `json:"timezone"       dc:"IANA zone, defaults to UTC"`
	DailyLimit    int    `json:"daily_limit"    v:"min:0" dc:"Max sends per day, 0 for unlimited"`
	StopOnReply   int    `json:"stop_on_reply"  v:"in:0,1" dc:"Halt on reply"`
	TrackOpen     int    `json:"track_open"     v:"in:0,1" dc:"Track opens"`
	TrackClick    int    `json:"track_click"    v:"in:0,1" dc:"Track clicks"`
	GroupId       int    `json:"group_id"       v:"min:0" dc:"Contact group"`
}

type CreateSequenceRes struct {
	api_v1.StandardRes
	Data struct {
		Id int `json:"id" dc:"New sequence ID"`
	} `json:"data"`
}

type UpdateSequenceReq struct {
	g.Meta        `path:"/sequences/update" method:"post" tags:"Sequences" summary:"Update a sequence"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Id            int    `json:"id"             v:"required|min:1" dc:"Sequence ID"`
	Name          string `json:"name"           dc:"Sequence name"`
	FromAddress   string `json:"from_address"   dc:"Sending mailbox"`
	FromName      string `json:"from_name"      dc:"Sender display name"`
	SendingWindow string `json:"sending_window" dc:"JSON sending window"`
	TimezoneMode  string `json:"timezone_mode"  dc:"account/lead"`
	Timezone      string `json:"timezone"       dc:"IANA zone"`
	DailyLimit    int    `json:"daily_limit"    v:"min:0" dc:"Max sends per day"`
	StopOnReply   int    `json:"stop_on_reply"  v:"in:0,1" dc:"Halt on reply"`
	TrackOpen     int    `json:"track_open"     v:"in:0,1" dc:"Track opens"`
	TrackClick    int    `json:"track_click"    v:"in:0,1" dc:"Track clicks"`
	GroupId       int    `json:"group_id"       v:"min:0" dc:"Contact group"`
}

type UpdateSequenceRes struct {
	api_v1.StandardRes
}

type SetSequenceStatusReq struct {
	g.Meta        `path:"/sequences/status" method:"post" tags:"Sequences" summary:"Activate, pause or archive a sequence"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Id            int    `json:"id"     v:"required|min:1" dc:"Sequence ID"`
	Status        string `json:"status" v:"required|in:draft,active,paused,archived" dc:"New status"`
}

type SetSequenceStatusRes struct {
	api_v1.StandardRes
}

type DeleteSequenceReq struct {
	g.Meta        `path:"/sequences/delete" method:"post" tags:"Sequences" summary:"Delete a sequence and its steps and enrollments"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Id            int    `json:"id" v:"required|min:1" dc:"Sequence ID"`
}

type DeleteSequenceRes struct {
	api_v1.StandardRes
}

type GetSequenceListReq struct {
	g.Meta        `path:"/sequences/list" method:"get" tags:"Sequences" summary:"List sequences"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Page          int    `json:"page"      v:"min:1" dc:"Page number" in:"query"`
	PageSize      int    `json:"page_size" v:"min:1" dc:"Page size"   in:"query"`
	Keyword       string `json:"keyword"   dc:"Filter by name"        in:"query"`
	Status        string `json:"status"    dc:"Filter by status"      in:"query"`
}

type GetSequenceListRes struct {
	api_v1.StandardRes
	Data struct {
		Total int             `json:"total" dc:"Total sequences"`
		List  []*SequenceInfo `json:"list"  dc:"Sequences"`
	} `json:"data"`
}

type GetSequenceReq struct {
	g.Meta        `path:"/sequences/get" method:"get" tags:"Sequences" summary:"Get one sequence with its steps"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Id            int    `json:"id" v:"required|min:1" dc:"Sequence ID" in:"query"`
}

type GetSequenceRes struct {
	api_v1.StandardRes
	Data struct {
		Sequence *SequenceInfo `json:"sequence" dc:"The sequence"`
		Steps    []*StepInfo   `json:"steps"    dc:"Its steps in send order"`
	} `json:"data"`
}

// ---------- steps ----------

type SaveStepsReq struct {
	g.Meta        `path:"/sequences/steps/save" method:"post" tags:"Sequences" summary:"Replace a sequence's steps"`
	Authorization string      `json:"authorization" dc:"Authorization" in:"header"`
	SequenceId    int         `json:"sequence_id" v:"required|min:1" dc:"Sequence ID"`
	Steps         []*StepInfo `json:"steps"       v:"required"       dc:"Full ordered step list"`
}

type SaveStepsRes struct {
	api_v1.StandardRes
}

// ---------- enrollments ----------

type EnrollContactsReq struct {
	g.Meta        `path:"/sequences/enroll" method:"post" tags:"Sequences" summary:"Enroll contacts into a sequence"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	SequenceId    int    `json:"sequence_id" v:"required|min:1" dc:"Sequence ID"`
	GroupId       int    `json:"group_id"    v:"min:0" dc:"Enroll every active contact in this group"`
	ContactIds    []int  `json:"contact_ids" dc:"Enroll these specific contacts"`
	StartNow      int    `json:"start_now"   v:"in:0,1" dc:"Make enrollments active immediately"`
}

type EnrollContactsRes struct {
	api_v1.StandardRes
	Data struct {
		Enrolled int `json:"enrolled" dc:"Contacts newly enrolled"`
		Skipped  int `json:"skipped"  dc:"Contacts already enrolled or suppressed"`
	} `json:"data"`
}

// EnrollmentInfo is one contact's progress through a sequence.
type EnrollmentInfo struct {
	Id          int    `json:"id"           dc:"Enrollment ID"`
	ContactId   int    `json:"contact_id"   dc:"Contact ID"`
	Email       string `json:"email"        dc:"Recipient"`
	CurrentStep int    `json:"current_step" dc:"Step last sent, 0 before the first"`
	NextRunAt   int    `json:"next_run_at"  dc:"When the next step is due"`
	Status      string `json:"status"       dc:"Enrollment state"`
	LastError   string `json:"last_error"   dc:"Why it last failed, if it did"`
	CreateTime  int    `json:"create_time"  dc:"Create time"`
	UpdateTime  int    `json:"update_time"  dc:"Update time"`
}

type GetEnrollmentsReq struct {
	g.Meta        `path:"/sequences/enrollments" method:"get" tags:"Sequences" summary:"List a sequence's enrollments"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	SequenceId    int    `json:"sequence_id" v:"required|min:1" dc:"Sequence ID" in:"query"`
	Page          int    `json:"page"        v:"min:1" dc:"Page number"          in:"query"`
	PageSize      int    `json:"page_size"   v:"min:1" dc:"Page size"            in:"query"`
	Status        string `json:"status"      dc:"Filter by enrollment status"    in:"query"`
}

type GetEnrollmentsRes struct {
	api_v1.StandardRes
	Data struct {
		Total int               `json:"total" dc:"Total enrollments"`
		List  []*EnrollmentInfo `json:"list"  dc:"Enrollments"`
	} `json:"data"`
}

type SetEnrollmentStatusReq struct {
	g.Meta        `path:"/sequences/enrollment/status" method:"post" tags:"Sequences" summary:"Pause, resume or stop one enrollment"`
	Authorization string `json:"authorization" dc:"Authorization" in:"header"`
	Id            int    `json:"id"     v:"required|min:1" dc:"Enrollment ID"`
	Status        string `json:"status" v:"required|in:active,paused,unsubscribed,finished" dc:"New status"`
}

type SetEnrollmentStatusRes struct {
	api_v1.StandardRes
}
