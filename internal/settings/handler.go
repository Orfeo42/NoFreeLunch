package settings

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

type settingList struct {
	Items []Setting `json:"items" nullable:"false"`
}

type settingListOutput struct {
	Body settingList
}

type settingUpdate struct {
	Key   Key   `json:"key"`
	Value Value `json:"value"`
}

type updateSettingsBody struct {
	Values []settingUpdate `json:"values" nullable:"false" minItems:"1"`
}

type updateSettingsInput struct {
	Body updateSettingsBody
}

type settingChange struct {
	ID        int64     `json:"id"`
	Key       Key       `json:"key"`
	OldValue  Value     `json:"old_value"`
	NewValue  Value     `json:"new_value"`
	ChangedAt time.Time `json:"changed_at"`
}

type settingChangePage struct {
	Items []settingChange `json:"items" nullable:"false"`
	Total int             `json:"total"`
}

type settingChangesInput struct {
	httpapi.Paging
}

type settingChangesOutput struct {
	Body settingChangePage
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "list-settings", Method: http.MethodGet, Path: "/settings"},
		func(ctx context.Context, _ *struct{}) (*settingListOutput, error) {
			list, err := s.List(ctx)
			if err != nil {
				return nil, err
			}
			return &settingListOutput{Body: settingList{Items: list}}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-settings", Method: http.MethodPatch, Path: "/settings"},
		func(ctx context.Context, input *updateSettingsInput) (*settingListOutput, error) {
			updates := make([]Update, 0, len(input.Body.Values))
			for _, value := range input.Body.Values {
				updates = append(updates, Update(value))
			}
			if err := s.Update(ctx, updates); err != nil {
				return nil, err
			}
			list, err := s.List(ctx)
			if err != nil {
				return nil, err
			}
			return &settingListOutput{Body: settingList{Items: list}}, nil
		})
	httpapi.Register(api, huma.Operation{OperationID: "list-setting-changes", Method: http.MethodGet, Path: "/settings/changes"},
		func(ctx context.Context, input *settingChangesInput) (*settingChangesOutput, error) {
			page, err := s.Changes(ctx, input.Paging)
			if err != nil {
				return nil, err
			}
			items := make([]settingChange, 0, len(page.Items))
			for _, change := range page.Items {
				items = append(items, settingChange(change))
			}
			return &settingChangesOutput{Body: settingChangePage{Items: items, Total: page.Total}}, nil
		})
}
