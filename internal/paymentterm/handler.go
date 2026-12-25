package paymentterm

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	termsPath = "/payment-terms"
	termPath  = "/payment-terms/{id}"
)

type paymentTermInput struct {
	Description string `json:"description" minLength:"1" maxLength:"100"`
	Days        int    `json:"days" minimum:"0" maximum:"365"`
	EndOfMonth  bool   `json:"end_of_month"`
	Version     int64  `json:"version" minimum:"0"`
}

type paymentTermList struct {
	Items []PaymentTerm `json:"items" nullable:"false"`
}

type listInput struct {
	httpapi.StatusFilter
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body paymentTermInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body paymentTermInput
}

type paymentTermOutput struct {
	Body PaymentTerm
}

type paymentTermListOutput struct {
	Body paymentTermList
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-payment-terms", Method: http.MethodGet, Path: termsPath},
		func(ctx context.Context, input *listInput) (*paymentTermListOutput, error) {
			terms, err := s.List(ctx, input.Status)
			if err != nil {
				return nil, err
			}
			return &paymentTermListOutput{Body: paymentTermList{Items: terms}}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-payment-term", Method: http.MethodPost, Path: termsPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*paymentTermOutput, error) {
		draft := Draft{
			Description: input.Body.Description, Days: input.Body.Days, EndOfMonth: input.Body.EndOfMonth,
		}
		term, err := s.Create(ctx, draft, input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &paymentTermOutput{Body: term}, nil
	})
	s.registerRecord(api)
}

func (s *Service) registerRecord(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-payment-term", Method: http.MethodGet, Path: termPath},
		func(ctx context.Context, input *idInput) (*paymentTermOutput, error) {
			term, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &paymentTermOutput{Body: term}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-payment-term", Method: http.MethodPut, Path: termPath},
		func(ctx context.Context, input *updateInput) (*paymentTermOutput, error) {
			draft := Draft{
				Description: input.Body.Description, Days: input.Body.Days, EndOfMonth: input.Body.EndOfMonth,
			}
			term, err := s.Update(ctx, input.ID, draft, input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &paymentTermOutput{Body: term}, nil
		})
	s.registerState(api)
}

func (s *Service) registerState(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "archive-payment-term", Method: http.MethodPost, Path: termPath + "/archive"},
		func(ctx context.Context, input *idInput) (*paymentTermOutput, error) {
			term, err := s.Archive(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &paymentTermOutput{Body: term}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "restore-payment-term", Method: http.MethodPost, Path: termPath + "/restore"},
		func(ctx context.Context, input *idInput) (*paymentTermOutput, error) {
			term, err := s.Restore(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &paymentTermOutput{Body: term}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "set-default-payment-term", Method: http.MethodPost, Path: termPath + "/default"},
		func(ctx context.Context, input *idInput) (*paymentTermOutput, error) {
			term, err := s.SetDefault(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &paymentTermOutput{Body: term}, nil
		})
}
