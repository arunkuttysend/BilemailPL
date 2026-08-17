package sequences

import (
	"context"

	v1 "billionmail-core/api/sequences/v1"
)

type ISequencesV1 interface {
	CreateSequence(ctx context.Context, req *v1.CreateSequenceReq) (res *v1.CreateSequenceRes, err error)
	UpdateSequence(ctx context.Context, req *v1.UpdateSequenceReq) (res *v1.UpdateSequenceRes, err error)
	SetSequenceStatus(ctx context.Context, req *v1.SetSequenceStatusReq) (res *v1.SetSequenceStatusRes, err error)
	DeleteSequence(ctx context.Context, req *v1.DeleteSequenceReq) (res *v1.DeleteSequenceRes, err error)
	GetSequenceList(ctx context.Context, req *v1.GetSequenceListReq) (res *v1.GetSequenceListRes, err error)
	GetSequence(ctx context.Context, req *v1.GetSequenceReq) (res *v1.GetSequenceRes, err error)
	SaveSteps(ctx context.Context, req *v1.SaveStepsReq) (res *v1.SaveStepsRes, err error)
	EnrollContacts(ctx context.Context, req *v1.EnrollContactsReq) (res *v1.EnrollContactsRes, err error)
	GetEnrollments(ctx context.Context, req *v1.GetEnrollmentsReq) (res *v1.GetEnrollmentsRes, err error)
	SetEnrollmentStatus(ctx context.Context, req *v1.SetEnrollmentStatusReq) (res *v1.SetEnrollmentStatusRes, err error)
}
