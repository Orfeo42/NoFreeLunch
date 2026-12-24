package product

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	productsPath = "/products"
	productPath  = "/products/{id}"
)

type productInput struct {
	Code         string `json:"code" minLength:"1" maxLength:"50"`
	Name         string `json:"name" minLength:"1" maxLength:"200"`
	Description  string `json:"description" maxLength:"2000"`
	Unit         string `json:"unit" maxLength:"20"`
	NetUnitPrice string `json:"net_unit_price" maxLength:"30"`
	VatRateID    int64  `json:"vat_rate_id" minimum:"1"`
	Kind         Kind   `json:"kind" enum:"goods,service"`
	TrackStock   bool   `json:"track_stock"`
	Version      int64  `json:"version" minimum:"0"`

	MinimumQuantity *string `json:"minimum_quantity" maxLength:"30"`
}

type productPage struct {
	Items []Product `json:"items" nullable:"false"`
	Total int64     `json:"total"`
}

type listInput struct {
	httpapi.StatusFilter
	httpapi.SortDirection
	httpapi.Paging

	Search string `query:"search" maxLength:"100"`
	Sort   Sort   `query:"sort" default:"name" enum:"code,name,net_unit_price"`
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body productInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body productInput
}

type productOutput struct {
	Body Product
}

type productPageOutput struct {
	Body productPage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-products", Method: http.MethodGet, Path: productsPath},
		func(ctx context.Context, input *listInput) (*productPageOutput, error) {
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
			return &productPageOutput{Body: productPage{Items: page.Items, Total: int64(page.Total)}}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-product", Method: http.MethodPost, Path: productsPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*productOutput, error) {
		product, err := s.Create(ctx, toDraft(input.Body), input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &productOutput{Body: product}, nil
	})
	s.registerRecord(api)
}

func (s *Service) registerRecord(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-product", Method: http.MethodGet, Path: productPath},
		func(ctx context.Context, input *idInput) (*productOutput, error) {
			product, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &productOutput{Body: product}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-product", Method: http.MethodPut, Path: productPath},
		func(ctx context.Context, input *updateInput) (*productOutput, error) {
			product, err := s.Update(ctx, input.ID, toDraft(input.Body), input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &productOutput{Body: product}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "archive-product", Method: http.MethodPost, Path: productPath + "/archive"},
		func(ctx context.Context, input *idInput) (*productOutput, error) {
			product, err := s.Archive(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &productOutput{Body: product}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "restore-product", Method: http.MethodPost, Path: productPath + "/restore"},
		func(ctx context.Context, input *idInput) (*productOutput, error) {
			product, err := s.Restore(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &productOutput{Body: product}, nil
		})
}

func toDraft(body productInput) Draft {
	return Draft{
		Code:         body.Code,
		Name:         body.Name,
		Description:  body.Description,
		Unit:         body.Unit,
		NetUnitPrice: body.NetUnitPrice,
		VatRateID:    body.VatRateID,
		Kind:         body.Kind,
		TrackStock:   body.TrackStock,

		MinimumQuantity: body.MinimumQuantity,
	}
}
