package vatrate

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	ratesPath = "/vat-rates"
	ratePath  = "/vat-rates/{id}"
)

type vatRateInput struct {
	Percentage      string `json:"percentage" maxLength:"10"`
	Description     string `json:"description" minLength:"1" maxLength:"100"`
	ExemptionReason string `json:"exemption_reason" maxLength:"200"`
	Version         int64  `json:"version" minimum:"0"`
}

type vatRateList struct {
	Items []ManagedVatRate `json:"items" nullable:"false"`
}

type listInput struct {
	httpapi.StatusFilter
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body vatRateInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body vatRateInput
}

type vatRateOutput struct {
	Body ManagedVatRate
}

type vatRateListOutput struct {
	Body vatRateList
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-vat-rates", Method: http.MethodGet, Path: ratesPath},
		func(ctx context.Context, input *listInput) (*vatRateListOutput, error) {
			rates, err := s.List(ctx, input.Status)
			if err != nil {
				return nil, err
			}
			return &vatRateListOutput{Body: vatRateList{Items: rates}}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-vat-rate", Method: http.MethodPost, Path: ratesPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*vatRateOutput, error) {
		draft := Draft{
			Percentage:      input.Body.Percentage,
			Description:     input.Body.Description,
			ExemptionReason: input.Body.ExemptionReason,
		}
		rate, err := s.Create(ctx, draft, input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &vatRateOutput{Body: rate}, nil
	})
	s.registerRecord(api)
}

func (s *Service) registerRecord(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-vat-rate", Method: http.MethodGet, Path: ratePath},
		func(ctx context.Context, input *idInput) (*vatRateOutput, error) {
			rate, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &vatRateOutput{Body: rate}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-vat-rate", Method: http.MethodPut, Path: ratePath},
		func(ctx context.Context, input *updateInput) (*vatRateOutput, error) {
			draft := Draft{
				Percentage:      input.Body.Percentage,
				Description:     input.Body.Description,
				ExemptionReason: input.Body.ExemptionReason,
			}
			rate, err := s.Update(ctx, input.ID, draft, input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &vatRateOutput{Body: rate}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "archive-vat-rate", Method: http.MethodPost, Path: ratePath + "/archive"},
		func(ctx context.Context, input *idInput) (*vatRateOutput, error) {
			rate, err := s.Archive(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &vatRateOutput{Body: rate}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "restore-vat-rate", Method: http.MethodPost, Path: ratePath + "/restore"},
		func(ctx context.Context, input *idInput) (*vatRateOutput, error) {
			rate, err := s.Restore(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &vatRateOutput{Body: rate}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "set-default-vat-rate", Method: http.MethodPost, Path: ratePath + "/default"},
		func(ctx context.Context, input *idInput) (*vatRateOutput, error) {
			rate, err := s.SetDefault(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &vatRateOutput{Body: rate}, nil
		})
}
