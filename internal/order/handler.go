package order

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	listPath   = "/orders"
	itemPath   = "/orders/{id}"
	cancelPath = "/orders/{id}/cancel"
	closePath  = "/orders/{id}/close"
	reopenPath = "/orders/{id}/reopen"
)

type orderLineInput struct {
	ID           *int64 `json:"id"`
	ProductID    *int64 `json:"product_id"`
	Description  string `json:"description" minLength:"1" maxLength:"500"`
	Quantity     string `json:"quantity" maxLength:"30"`
	Unit         string `json:"unit" maxLength:"20"`
	NetUnitPrice string `json:"net_unit_price" maxLength:"30"`
	VatRateID    int64  `json:"vat_rate_id" minimum:"1"`
}

type orderInput struct {
	CustomerID           int64            `json:"customer_id" minimum:"1"`
	Date                 string           `json:"date" format:"date"`
	ExpectedDeliveryDate *string          `json:"expected_delivery_date" format:"date"`
	Notes                string           `json:"notes" maxLength:"2000"`
	Lines                []orderLineInput `json:"lines" minItems:"1" maxItems:"200" nullable:"false"`
	Version              int64            `json:"version" minimum:"0"`
}

type orderSummary Summary

type OrderPage struct {
	Items []orderSummary `json:"items" nullable:"false"`
	Total int64          `json:"total"`
}

type listInput struct {
	httpapi.Paging

	Search     string            `query:"search" maxLength:"100"`
	CustomerID int64             `query:"customer_id" minimum:"1"`
	Status     Status            `query:"status" default:"all" enum:"all,cancelled,closed,invoiced,open,partly_invoiced,to_invoice"`
	From       string            `query:"from" format:"date"`
	To         string            `query:"to" format:"date"`
	Sort       Sort              `query:"sort" default:"date" enum:"customer,date,gross,number"`
	Direction  httpapi.Direction `query:"direction" default:"desc" enum:"asc,desc"`
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	Body orderInput
}

type updateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body orderInput
}

type orderOutput struct {
	Body Order
}

type pageOutput struct {
	Body OrderPage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-orders", Method: http.MethodGet, Path: listPath},
		func(ctx context.Context, input *listInput) (*pageOutput, error) {
			page, err := s.List(ctx, Filter{
				Search:     input.Search,
				CustomerID: input.CustomerID,
				Status:     input.Status,
				From:       input.From,
				To:         input.To,
				Sort:       input.Sort,
				Direction:  input.Direction,
				Paging:     input.Paging,
			})
			if err != nil {
				return nil, err
			}
			return &pageOutput{Body: ToOrderPage(page)}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-order", Method: http.MethodPost, Path: listPath, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*orderOutput, error) {
		created, err := s.Create(ctx, toDraft(input.Body), input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &orderOutput{Body: created}, nil
	})
	s.registerRecord(api)
}

func (s *Service) registerRecord(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-order", Method: http.MethodGet, Path: itemPath},
		func(ctx context.Context, input *idInput) (*orderOutput, error) {
			found, err := s.Get(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &orderOutput{Body: found}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-order", Method: http.MethodPut, Path: itemPath},
		func(ctx context.Context, input *updateInput) (*orderOutput, error) {
			saved, err := s.Update(ctx, input.ID, toDraft(input.Body), input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &orderOutput{Body: saved}, nil
		})
	s.registerState(api)
}

func (s *Service) registerState(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "cancel-order", Method: http.MethodPost, Path: cancelPath},
		func(ctx context.Context, input *idInput) (*orderOutput, error) {
			cancelled, err := s.Cancel(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &orderOutput{Body: cancelled}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "close-order", Method: http.MethodPost, Path: closePath},
		func(ctx context.Context, input *idInput) (*orderOutput, error) {
			closed, err := s.Close(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &orderOutput{Body: closed}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "reopen-order", Method: http.MethodPost, Path: reopenPath},
		func(ctx context.Context, input *idInput) (*orderOutput, error) {
			reopened, err := s.Reopen(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &orderOutput{Body: reopened}, nil
		})
}

func ToOrderPage(page Page) OrderPage {
	items := make([]orderSummary, 0, len(page.Items))
	for _, summary := range page.Items {
		items = append(items, orderSummary(summary))
	}
	return OrderPage{Items: items, Total: page.Total}
}

func toDraft(input orderInput) Draft {
	lines := make([]LineDraft, 0, len(input.Lines))
	for _, line := range input.Lines {
		lines = append(lines, LineDraft(line))
	}
	return Draft{
		CustomerID:           input.CustomerID,
		Date:                 input.Date,
		ExpectedDeliveryDate: input.ExpectedDeliveryDate,
		Notes:                input.Notes,
		Lines:                lines,
	}
}
