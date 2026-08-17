package sequences

import (
	"context"

	v1 "billionmail-core/api/sequences/v1"
	"billionmail-core/internal/model/entity"
	"billionmail-core/internal/service/public"
	seq "billionmail-core/internal/service/sequences"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

func (c *ControllerV1) CreateSequence(ctx context.Context, req *v1.CreateSequenceReq) (res *v1.CreateSequenceRes, err error) {
	res = &v1.CreateSequenceRes{}

	id, err := seq.Create(ctx, &entity.Sequence{
		Name:          req.Name,
		FromAddress:   req.FromAddress,
		FromName:      req.FromName,
		SendingWindow: req.SendingWindow,
		TimezoneMode:  req.TimezoneMode,
		Timezone:      req.Timezone,
		DailyLimit:    req.DailyLimit,
		StopOnReply:   req.StopOnReply,
		TrackOpen:     req.TrackOpen,
		TrackClick:    req.TrackClick,
		GroupId:       req.GroupId,
	})
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to create sequence: {}", err.Error())))
		return
	}

	res.Data.Id = id
	res.SetSuccess(public.LangCtx(ctx, "Sequence created"))

	return
}

func (c *ControllerV1) UpdateSequence(ctx context.Context, req *v1.UpdateSequenceReq) (res *v1.UpdateSequenceRes, err error) {
	res = &v1.UpdateSequenceRes{}

	// Only fields the caller actually supplied are written, so a partial edit
	// from the UI cannot blank the rest of the sequence.
	fields := g.Map{}

	if req.Name != "" {
		fields["name"] = req.Name
	}
	if req.FromAddress != "" {
		fields["from_address"] = req.FromAddress
	}
	if req.FromName != "" {
		fields["from_name"] = req.FromName
	}
	if req.SendingWindow != "" {
		fields["sending_window"] = req.SendingWindow
	}
	if req.TimezoneMode != "" {
		fields["timezone_mode"] = req.TimezoneMode
	}
	if req.Timezone != "" {
		fields["timezone"] = req.Timezone
	}
	if req.GroupId > 0 {
		fields["group_id"] = req.GroupId
	}

	// These are meaningful at zero, so they are always written.
	fields["daily_limit"] = req.DailyLimit
	fields["stop_on_reply"] = req.StopOnReply
	fields["track_open"] = req.TrackOpen
	fields["track_click"] = req.TrackClick

	if err = seq.Update(ctx, req.Id, fields); err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to update sequence: {}", err.Error())))
		return
	}

	res.SetSuccess(public.LangCtx(ctx, "Sequence updated"))

	return
}

func (c *ControllerV1) SetSequenceStatus(ctx context.Context, req *v1.SetSequenceStatusReq) (res *v1.SetSequenceStatusRes, err error) {
	res = &v1.SetSequenceStatusRes{}

	if err = seq.SetStatus(ctx, req.Id, req.Status); err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to change sequence status: {}", err.Error())))
		return
	}

	res.SetSuccess(public.LangCtx(ctx, "Sequence status updated"))

	return
}

func (c *ControllerV1) DeleteSequence(ctx context.Context, req *v1.DeleteSequenceReq) (res *v1.DeleteSequenceRes, err error) {
	res = &v1.DeleteSequenceRes{}

	if err = seq.Delete(ctx, req.Id); err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to delete sequence: {}", err.Error())))
		return
	}

	res.SetSuccess(public.LangCtx(ctx, "Sequence deleted"))

	return
}

func (c *ControllerV1) GetSequenceList(ctx context.Context, req *v1.GetSequenceListReq) (res *v1.GetSequenceListRes, err error) {
	res = &v1.GetSequenceListRes{}

	total, list, err := seq.List(ctx, req.Page, req.PageSize, req.Keyword, req.Status)
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to list sequences: {}", err.Error())))
		return
	}

	res.Data.Total = total
	res.Data.List = make([]*v1.SequenceInfo, 0, len(list))

	for _, s := range list {
		info := toSequenceInfo(s)

		if steps, err := seq.LoadSteps(ctx, s.Id); err == nil {
			info.StepCount = len(steps)
		}
		if counts, err := seq.CountEnrollments(ctx, s.Id); err == nil {
			info.TotalCount = counts.Total
			info.ActiveCount = counts.Active
			info.RepliedCount = counts.Replied
		}

		res.Data.List = append(res.Data.List, info)
	}

	res.SetSuccess(public.LangCtx(ctx, "Sequences retrieved"))

	return
}

func (c *ControllerV1) GetSequence(ctx context.Context, req *v1.GetSequenceReq) (res *v1.GetSequenceRes, err error) {
	res = &v1.GetSequenceRes{}

	s, err := seq.Get(ctx, req.Id)
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to load sequence: {}", err.Error())))
		return
	}
	if s == nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "The sequence does not exist.")))
		return
	}

	steps, err := seq.LoadSteps(ctx, req.Id)
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to load steps: {}", err.Error())))
		return
	}

	info := toSequenceInfo(s)
	info.StepCount = len(steps)

	if counts, err := seq.CountEnrollments(ctx, s.Id); err == nil {
		info.TotalCount = counts.Total
		info.ActiveCount = counts.Active
		info.RepliedCount = counts.Replied
	}

	res.Data.Sequence = info
	res.Data.Steps = make([]*v1.StepInfo, 0, len(steps))

	for _, st := range steps {
		res.Data.Steps = append(res.Data.Steps, &v1.StepInfo{
			Id:            st.Id,
			StepOrder:     st.StepOrder,
			DelayDays:     st.DelayDays,
			DelayHours:    st.DelayHours,
			Subject:       st.Subject,
			Body:          st.Body,
			TemplateId:    st.TemplateId,
			VariantGroup:  st.VariantGroup,
			StepCondition: st.Condition,
			PlainText:     st.PlainText,
		})
	}

	res.SetSuccess(public.LangCtx(ctx, "Sequence retrieved"))

	return
}

func toSequenceInfo(s *entity.Sequence) *v1.SequenceInfo {
	return &v1.SequenceInfo{
		Id:            s.Id,
		Name:          s.Name,
		Status:        s.Status,
		FromAddress:   s.FromAddress,
		FromName:      s.FromName,
		SendingWindow: s.SendingWindow,
		TimezoneMode:  s.TimezoneMode,
		Timezone:      s.Timezone,
		DailyLimit:    s.DailyLimit,
		StopOnReply:   s.StopOnReply,
		TrackOpen:     s.TrackOpen,
		TrackClick:    s.TrackClick,
		GroupId:       s.GroupId,
		CreateTime:    s.CreateTime,
		UpdateTime:    s.UpdateTime,
	}
}
