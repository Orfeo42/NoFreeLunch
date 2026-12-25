package invoice

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	numberingsPath = "/numberings"
	numberingPath  = "/numberings/{id}"
)

type numberingInput struct {
	Mark        string `json:"mark" maxLength:"20"`
	Description string `json:"description" maxLength:"100"`
	Version     int64  `json:"version" minimum:"0"`
}

type listNumberingsInput struct {
	httpapi.StatusFilter

	Year int `query:"year" minimum:"2000" maximum:"2100"`
}

type createNumberingInput struct {
	Body numberingInput
}

type updateNumberingInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body numberingInput
}

type numberingOutput struct {
	Body Numbering
}

type numberingListOutput struct {
	Body NumberingList
}

func (s *Service) registerNumberings(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-numberings", Method: http.MethodGet, Path: numberingsPath},
		func(ctx context.Context, input *listNumberingsInput) (*numberingListOutput, error) {
			list, err := s.ListNumberings(ctx, input.Status, input.Year)
			if err != nil {
				return nil, err
			}
			return &numberingListOutput{Body: list}, nil
		})
	httpapi.Register(api, huma.Operation{
		OperationID: "create-numbering", Method: http.MethodPost, Path: numberingsPath,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *createNumberingInput) (*numberingOutput, error) {
		draft := NumberingDraft{Mark: input.Body.Mark, Description: input.Body.Description}
		created, err := s.CreateNumbering(ctx, draft, input.Body.Version)
		if err != nil {
			return nil, err
		}
		return &numberingOutput{Body: created}, nil
	})
	s.registerNumbering(api)
}

func (s *Service) registerNumbering(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-numbering", Method: http.MethodGet, Path: numberingPath},
		func(ctx context.Context, input *idInput) (*numberingOutput, error) {
			found, err := s.GetNumbering(ctx, input.ID)
			if err != nil {
				return nil, err
			}
			return &numberingOutput{Body: found}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-numbering", Method: http.MethodPut, Path: numberingPath},
		func(ctx context.Context, input *updateNumberingInput) (*numberingOutput, error) {
			draft := NumberingDraft{Mark: input.Body.Mark, Description: input.Body.Description}
			saved, err := s.UpdateNumbering(ctx, input.ID, draft, input.Body.Version)
			if err != nil {
				return nil, err
			}
			return &numberingOutput{Body: saved}, nil
		})
	s.registerNumberingState(api)
}

func (s *Service) registerNumberingState(api huma.API) {
	httpapi.Register(api, huma.Operation{
		OperationID: "archive-numbering", Method: http.MethodPost, Path: numberingPath + "/archive",
	}, func(ctx context.Context, input *idInput) (*numberingOutput, error) {
		archived, err := s.ArchiveNumbering(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &numberingOutput{Body: archived}, nil
	})
	httpapi.Register(api, huma.Operation{
		OperationID: "restore-numbering", Method: http.MethodPost, Path: numberingPath + "/restore",
	}, func(ctx context.Context, input *idInput) (*numberingOutput, error) {
		restored, err := s.RestoreNumbering(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &numberingOutput{Body: restored}, nil
	})
	httpapi.Register(api, huma.Operation{
		OperationID: "set-default-numbering", Method: http.MethodPost, Path: numberingPath + "/default",
	}, func(ctx context.Context, input *idInput) (*numberingOutput, error) {
		chosen, err := s.SetDefaultNumbering(ctx, input.ID)
		if err != nil {
			return nil, err
		}
		return &numberingOutput{Body: chosen}, nil
	})
}
