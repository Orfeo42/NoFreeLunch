package company

import (
	"bytes"
	"context"
	"mime"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	profilePath  = "/company"
	logoPath     = "/company/logo"
	maxLogoBytes = 1 << 20
)

type companyInput struct {
	Name           string        `json:"name" minLength:"1" maxLength:"200"`
	VATNumber      string        `json:"vat_number" maxLength:"20"`
	TaxCode        string        `json:"tax_code" maxLength:"20"`
	Address        check.Address `json:"address"`
	Email          string        `json:"email" maxLength:"254"`
	CertifiedEmail string        `json:"certified_email" maxLength:"254"`
	Phone          string        `json:"phone" maxLength:"50"`
	Website        string        `json:"website" maxLength:"200"`
	BankName       string        `json:"bank_name" maxLength:"100"`
	IBAN           string        `json:"iban" maxLength:"42"`
	Version        int64         `json:"version" minimum:"0"`
}

type updateCompanyInput struct {
	Body companyInput
}

type companyOutput struct {
	Body Company
}

type getLogoInput struct {
	request *http.Request
}

func (i *getLogoInput) Resolve(ctx huma.Context) []error {
	i.request, _ = humago.Unwrap(ctx)
	return nil
}

type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header {
	return p.header
}

func (p *statusProbe) Write(content []byte) (int, error) {
	return len(content), nil
}

func (p *statusProbe) WriteHeader(status int) {
	p.status = status
}

type updateLogoInput struct {
	ContentType string `header:"Content-Type" hidden:"true"`
	RawBody     []byte `contentType:"image/png"`
}

func (s *Service) Register(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "get-company", Method: http.MethodGet, Path: profilePath},
		func(ctx context.Context, _ *struct{}) (*companyOutput, error) {
			return s.output(ctx)
		})
	httpapi.Register(api, huma.Operation{OperationID: "update-company", Method: http.MethodPut, Path: profilePath},
		func(ctx context.Context, input *updateCompanyInput) (*companyOutput, error) {
			body := input.Body
			profile := Profile{
				Name:           body.Name,
				VATNumber:      body.VATNumber,
				TaxCode:        body.TaxCode,
				Address:        body.Address,
				Email:          body.Email,
				CertifiedEmail: body.CertifiedEmail,
				Phone:          body.Phone,
				Website:        body.Website,
				BankName:       body.BankName,
				IBAN:           body.IBAN,
			}
			if err := s.Update(ctx, profile, body.Version); err != nil {
				return nil, err
			}
			return s.output(ctx)
		})
	s.registerLogo(api)
}

func (s *Service) registerLogo(api huma.API) {
	httpapi.Register(api, huma.Operation{
		OperationID: "get-company-logo", Method: http.MethodGet, Path: logoPath,
		Responses: map[string]*huma.Response{"200": {Description: http.StatusText(http.StatusOK), Content: logoContent()}},
	}, s.getLogo)
	httpapi.Register(api, huma.Operation{
		OperationID: "update-company-logo", Method: http.MethodPut, Path: logoPath, MaxBodyBytes: maxLogoBytes,
		RequestBody: &huma.RequestBody{Required: true, Content: logoContent()},
	}, func(ctx context.Context, input *updateLogoInput) (*companyOutput, error) {
		mediaType, _, err := mime.ParseMediaType(input.ContentType)
		if err != nil {
			return nil, apperr.New(apperr.ErrUnsupportedMediaType, "logo type not readable")
		}
		if err := s.SaveLogo(ctx, mediaType, input.RawBody); err != nil {
			return nil, err
		}
		return s.output(ctx)
	})
	httpapi.Register(api, huma.Operation{OperationID: "delete-company-logo", Method: http.MethodDelete, Path: logoPath},
		func(ctx context.Context, _ *struct{}) (*companyOutput, error) {
			if err := s.DeleteLogo(ctx); err != nil {
				return nil, err
			}
			return s.output(ctx)
		})
}

func (s *Service) getLogo(ctx context.Context, input *getLogoInput) (*huma.StreamResponse, error) {
	entity, err := s.logoEntity(ctx)
	if err != nil {
		return nil, err
	}
	logo := Logo{logoEntity: entity}
	if !unchanged(input.request, entity.etag()) {
		logo, err = s.Logo(ctx)
		if err != nil {
			return nil, err
		}
	}
	return &huma.StreamResponse{Body: func(stream huma.Context) {
		request, writer := humago.Unwrap(stream)
		header := writer.Header()
		header.Set("Content-Type", logo.MediaType)
		header.Set("ETag", logo.etag())
		header.Set("Cache-Control", "private, no-cache")
		header.Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(writer, request, "", time.Time{}, bytes.NewReader(logo.Content))
	}}, nil
}

func unchanged(request *http.Request, etag string) bool {
	probe := &statusProbe{header: http.Header{}}
	probe.header.Set("ETag", etag)
	http.ServeContent(probe, request, "", time.Time{}, bytes.NewReader(nil))
	return probe.status == http.StatusNotModified
}

func (s *Service) output(ctx context.Context) (*companyOutput, error) {
	company, err := s.Get(ctx)
	if err != nil {
		return nil, err
	}
	return &companyOutput{Body: company}, nil
}

func logoContent() map[string]*huma.MediaType {
	binary := &huma.Schema{Type: huma.TypeString, Format: "binary"}
	return map[string]*huma.MediaType{mediaTypeJPEG: {Schema: binary}, mediaTypePNG: {Schema: binary}}
}
