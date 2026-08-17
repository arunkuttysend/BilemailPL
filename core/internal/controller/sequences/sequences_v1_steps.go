package sequences

import (
	"context"

	v1 "billionmail-core/api/sequences/v1"
	"billionmail-core/internal/model/entity"
	"billionmail-core/internal/service/public"
	seq "billionmail-core/internal/service/sequences"

	"github.com/gogf/gf/v2/errors/gerror"
)

func (c *ControllerV1) SaveSteps(ctx context.Context, req *v1.SaveStepsReq) (res *v1.SaveStepsRes, err error) {
	res = &v1.SaveStepsRes{}

	steps := make([]*entity.SequenceStep, 0, len(req.Steps))

	for _, s := range req.Steps {
		if s == nil {
			continue
		}
		steps = append(steps, &entity.SequenceStep{
			Id:           s.Id,
			SequenceId:   req.SequenceId,
			DelayDays:    s.DelayDays,
			DelayHours:   s.DelayHours,
			Subject:      s.Subject,
			Body:         s.Body,
			TemplateId:   s.TemplateId,
			VariantGroup: s.VariantGroup,
			Condition:    s.StepCondition,
			PlainText:    s.PlainText,
		})
	}

	if err = seq.SaveSteps(ctx, req.SequenceId, steps); err != nil {
		res.SetError(gerror.New(public.LangCtx(ctx, "Failed to save steps: {}", err.Error())))
		return
	}

	res.SetSuccess(public.LangCtx(ctx, "Steps saved"))

	return
}
