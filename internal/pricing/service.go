package pricing

import (
	"context"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

type LineDraft struct {
	Quantity     string
	NetUnitPrice string
	VatRateID    int64
}

type Service struct {
	rates *vatrate.Service
}

func NewService(rates *vatrate.Service) *Service {
	return &Service{rates: rates}
}

func (s *Service) Calculate(ctx context.Context, drafts []LineDraft) (Calculation, error) {
	listed, err := s.rates.List(ctx, httpapi.StatusAll)
	if err != nil {
		return Calculation{}, err
	}
	rates := make(map[int64]vatrate.VatRate, len(listed))
	for _, rate := range listed {
		rates[rate.ID] = rate.VatRate
	}

	lines := make([]Line, 0, len(drafts))
	var fields []apperr.FieldError
	for index, draft := range drafts {
		location := LineLocation(index)
		line, invalid := ParseLine(location, draft.Quantity, draft.NetUnitPrice)
		fields = append(fields, invalid...)
		rate, found := rates[draft.VatRateID]
		if !found {
			fields = append(fields, apperr.FieldError{Location: location + ".vat_rate_id", Code: apperr.FieldInvalid})
		}
		line.VatRate = rate
		lines = append(lines, line)
	}
	if len(fields) > 0 {
		return Calculation{}, apperr.NewValidation("invalid document lines", fields)
	}
	return Calculate(lines)
}
