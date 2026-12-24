package pricing

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const totalsPath = "/document-totals"

type totalsLineInput struct {
	Quantity     string `json:"quantity" maxLength:"30"`
	NetUnitPrice string `json:"net_unit_price" maxLength:"30"`
	VatRateID    int64  `json:"vat_rate_id" minimum:"1"`
}

type totalsInput struct {
	Lines []totalsLineInput `json:"lines" minItems:"1" maxItems:"200" nullable:"false"`
}

type calculatedTotals struct {
	LineNetCents []amount.Money `json:"line_net_cents" nullable:"false"`
	Totals       DocumentTotals `json:"totals"`
}

type calculateInput struct {
	Body totalsInput
}

type calculateOutput struct {
	Body calculatedTotals
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{
		OperationID: "calculate-document-totals", Method: http.MethodPost, Path: totalsPath,
	}, func(ctx context.Context, input *calculateInput) (*calculateOutput, error) {
		drafts := make([]LineDraft, 0, len(input.Body.Lines))
		for _, line := range input.Body.Lines {
			drafts = append(drafts, LineDraft(line))
		}
		calculation, err := s.Calculate(ctx, drafts)
		if err != nil {
			return nil, err
		}
		return &calculateOutput{Body: calculatedTotals(calculation)}, nil
	})
}
