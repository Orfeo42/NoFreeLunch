package overview

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const path = "/overview"

type overviewOutput struct {
	Body Overview
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-overview", Method: http.MethodGet, Path: path},
		func(ctx context.Context, _ *struct{}) (*overviewOutput, error) {
			found, err := s.Get(ctx)
			if err != nil {
				return nil, err
			}
			return &overviewOutput{Body: found}, nil
		})
}
