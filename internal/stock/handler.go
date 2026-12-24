package stock

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	stockPath     = "/stock"
	levelPath     = "/products/{id}/stock"
	movementsPath = "/products/{id}/stock-movements"
)

type stockLevel Level

type stockMovement Movement

type stockMovementInput struct {
	Kind     Kind   `json:"kind" enum:"correction,load,unload"`
	Date     string `json:"date" format:"date"`
	Quantity string `json:"quantity" maxLength:"30"`
	Reason   string `json:"reason" maxLength:"200"`
}

type StockLevelPage struct {
	Items []stockLevel `json:"items" nullable:"false"`
	Total int64        `json:"total"`
}

type stockMovementPage struct {
	Items []stockMovement `json:"items" nullable:"false"`
	Total int64           `json:"total"`
}

type listInput struct {
	httpapi.StatusFilter
	httpapi.SortDirection
	httpapi.Paging

	Search       string `query:"search" maxLength:"100"`
	BelowMinimum bool   `query:"below_minimum" default:"false"`
	Sort         Sort   `query:"sort" default:"name" enum:"code,name,on_hand"`
}

type idInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type movementsInput struct {
	httpapi.Paging

	ID int64 `path:"id" minimum:"1"`
}

type createInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body stockMovementInput
}

type levelOutput struct {
	Body stockLevel
}

type levelPageOutput struct {
	Body StockLevelPage
}

type movementPageOutput struct {
	Body stockMovementPage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-stock", Method: http.MethodGet, Path: stockPath},
		func(ctx context.Context, input *listInput) (*levelPageOutput, error) {
			page, err := s.List(ctx, Filter{
				Search:       input.Search,
				Status:       input.Status,
				BelowMinimum: input.BelowMinimum,
				Sort:         input.Sort,
				Direction:    input.Direction,
				Paging:       input.Paging,
			})
			if err != nil {
				return nil, err
			}
			return &levelPageOutput{Body: ToStockLevelPage(page)}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "get-product-stock", Method: http.MethodGet, Path: levelPath},
		func(ctx context.Context, input *idInput) (*levelOutput, error) {
			level, err := s.Level(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &levelOutput{Body: stockLevel(level)}, nil
		})
	s.registerMovements(api)
}

func ToStockLevelPage(page LevelPage) StockLevelPage {
	items := make([]stockLevel, 0, len(page.Items))
	for _, level := range page.Items {
		items = append(items, stockLevel(level))
	}
	return StockLevelPage{Items: items, Total: int64(page.Total)}
}

func (s *Service) registerMovements(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-stock-movements", Method: http.MethodGet, Path: movementsPath},
		func(ctx context.Context, input *movementsInput) (*movementPageOutput, error) {
			page, err := s.Movements(ctx, input.ID, input.Paging)
			if err != nil {
				return nil, err
			}
			items := make([]stockMovement, 0, len(page.Items))
			for _, movement := range page.Items {
				items = append(items, stockMovement(movement))
			}
			return &movementPageOutput{Body: stockMovementPage{Items: items, Total: int64(page.Total)}}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-stock-movement", Method: http.MethodPost, Path: movementsPath,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createInput) (*levelOutput, error) {
		level, err := s.Create(ctx, input.ID, Draft(input.Body))
		if err != nil {
			return nil, err
		}
		return &levelOutput{Body: stockLevel(level)}, nil
	})
}
