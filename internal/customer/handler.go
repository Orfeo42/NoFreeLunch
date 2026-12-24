package customer

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	listPath    = "/customers"
	itemPath    = "/customers/{id}"
	archivePath = "/customers/{id}/archive"
	restorePath = "/customers/{id}/restore"
)

type customerInput struct {
	Kind             Kind          `json:"kind" enum:"business,person"`
	Name             string        `json:"name" minLength:"1" maxLength:"200"`
	VATNumber        string        `json:"vat_number" maxLength:"20"`
	TaxCode          string        `json:"tax_code" maxLength:"20"`
	Address          check.Address `json:"address"`
	Email            string        `json:"email" maxLength:"254"`
	Phone            string        `json:"phone" maxLength:"50"`
	Notes            string        `json:"notes" maxLength:"2000"`
	PaymentTermsDays *int          `json:"payment_terms_days" minimum:"0" maximum:"365"`
	Version          int64         `json:"version" minimum:"0"`
}

type listInput struct {
	Search string `query:"search" maxLength:"100"`
	httpapi.StatusInput
	Sort Sort `query:"sort" default:"name" enum:"city,name"`
	httpapi.DirectionInput
	httpapi.Paging
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body customerInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body customerInput
}

type customerPage struct {
	Items []Customer `json:"items" nullable:"false"`
	Total int        `json:"total"`
}

type pageOutput struct {
	Body customerPage
}

type customerOutput struct {
	Body Customer
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-customers", Method: http.MethodGet, Path: listPath},
		func(ctx context.Context, input *listInput) (*pageOutput, error) {
			page, err := s.List(ctx, Filter{
				Search:    input.Search,
				Status:    input.Status,
				Sort:      input.Sort,
				Direction: input.Direction,
				Paging:    input.Paging,
			})
			if err != nil {
				return nil, err
			}
			return &pageOutput{Body: customerPage(page)}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-customer", Method: http.MethodPost, Path: listPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*customerOutput, error) {
		customer, err := s.Create(ctx, toDetails(input.Body), input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &customerOutput{Body: customer}, nil
	})
	httpapi.Register(api, huma.Operation{OperationID: "get-customer", Method: http.MethodGet, Path: itemPath},
		func(ctx context.Context, input *idInput) (*customerOutput, error) {
			customer, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &customerOutput{Body: customer}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-customer", Method: http.MethodPut, Path: itemPath},
		func(ctx context.Context, input *updateInput) (*customerOutput, error) {
			customer, err := s.Update(ctx, input.ID, toDetails(input.Body), input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &customerOutput{Body: customer}, nil
		})
	s.registerArchiving(api)
}

func (s *Service) registerArchiving(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "archive-customer", Method: http.MethodPost, Path: archivePath},
		func(ctx context.Context, input *idInput) (*customerOutput, error) {
			customer, err := s.Archive(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &customerOutput{Body: customer}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "restore-customer", Method: http.MethodPost, Path: restorePath},
		func(ctx context.Context, input *idInput) (*customerOutput, error) {
			customer, err := s.Restore(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &customerOutput{Body: customer}, nil
		})
}

func toDetails(input customerInput) Details {
	return Details{
		Kind:             input.Kind,
		Name:             input.Name,
		VATNumber:        input.VATNumber,
		TaxCode:          input.TaxCode,
		Address:          input.Address,
		Email:            input.Email,
		Phone:            input.Phone,
		Notes:            input.Notes,
		PaymentTermsDays: input.PaymentTermsDays,
	}
}
