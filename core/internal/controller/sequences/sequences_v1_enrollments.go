package sequences

import (
	"context"

	v1 "billionmail-core/api/sequences/v1"
	"billionmail-core/internal/service/public"
	seq "billionmail-core/internal/service/sequences"

	"github.com/gogf/gf/v2/errors/gerror"
)

func (c *ControllerV1) EnrollContacts(ctx context.Context, req *v1.EnrollContactsReq) (res *v1.EnrollContactsRes, err error) {
	res = &v1.EnrollContactsRes{}

	enrolled, skipped, err := seq.Enroll(ctx, req.SequenceId, req.GroupId, req.ContactIds, req.StartNow == 1)
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to enroll contacts: {}", err.Error())))
		return
	}

	res.Data.Enrolled = enrolled
	res.Data.Skipped = skipped
	res.SetSuccess(public.LangCtx(ctx, "Contacts enrolled"))

	return
}

func (c *ControllerV1) GetEnrollments(ctx context.Context, req *v1.GetEnrollmentsReq) (res *v1.GetEnrollmentsRes, err error) {
	res = &v1.GetEnrollmentsRes{}

	total, list, err := seq.ListEnrollments(ctx, req.SequenceId, req.Page, req.PageSize, req.Status)
	if err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to list enrollments: {}", err.Error())))
		return
	}

	res.Data.Total = total
	res.Data.List = make([]*v1.EnrollmentInfo, 0, len(list))

	for _, e := range list {
		res.Data.List = append(res.Data.List, &v1.EnrollmentInfo{
			Id:          e.Id,
			ContactId:   e.ContactId,
			Email:       e.Email,
			CurrentStep: e.CurrentStep,
			NextRunAt:   e.NextRunAt,
			Status:      e.Status,
			LastError:   e.LastError,
			CreateTime:  e.CreateTime,
			UpdateTime:  e.UpdateTime,
		})
	}

	res.SetSuccess(public.LangCtx(ctx, "Enrollments retrieved"))

	return
}

func (c *ControllerV1) SetEnrollmentStatus(ctx context.Context, req *v1.SetEnrollmentStatusReq) (res *v1.SetEnrollmentStatusRes, err error) {
	res = &v1.SetEnrollmentStatusRes{}

	// The flow rejects illegal moves, so a contact who replied or opted out
	// cannot be put back into rotation from the UI.
	if err = seq.SetEnrollmentStatus(ctx, req.Id, req.Status); err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to change enrollment status: {}", err.Error())))
		return
	}

	res.SetSuccess(public.LangCtx(ctx, "Enrollment status updated"))

	return
}
