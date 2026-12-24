package settings

import (
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

type Key string

const KeyPaymentTermsDays Key = "payment_terms_days"

type Section string

const SectionInvoices Section = "invoices"

type Type string

const (
	TypeBoolean Type = "boolean"
	TypeInteger Type = "integer"
)

const (
	defaultPaymentTermsDays = 30
	minPaymentTermsDays     = 0
	maxPaymentTermsDays     = 365

	schemaRefPrefix = "#/components/schemas/"
	keySchemaName   = "SettingKey"
)

type definition struct {
	key      Key
	section  Section
	kind     Type
	fallback Value
	minimum  *int
	maximum  *int
}

func definitions() []definition {
	return []definition{
		{
			key:      KeyPaymentTermsDays,
			section:  SectionInvoices,
			kind:     TypeInteger,
			fallback: Integer(defaultPaymentTermsDays),
			minimum:  new(minPaymentTermsDays),
			maximum:  new(maxPaymentTermsDays),
		},
	}
}

func definitionsByKey() map[Key]definition {
	byKey := make(map[Key]definition)
	for _, defined := range definitions() {
		byKey[defined.key] = defined
	}
	return byKey
}

func (d definition) violation(value Value) apperr.FieldCode {
	switch {
	case value.Type != d.kind:
		return apperr.FieldInvalid
	case d.minimum != nil && value.Number < *d.minimum:
		return apperr.FieldOutOfRange
	case d.maximum != nil && value.Number > *d.maximum:
		return apperr.FieldOutOfRange
	default:
		return ""
	}
}

func (Key) Schema(registry huma.Registry) *huma.Schema {
	schema := &huma.Schema{Type: huma.TypeString}
	for _, defined := range definitions() {
		schema.Enum = append(schema.Enum, string(defined.key))
	}
	schema.PrecomputeMessages()
	registry.Map()[keySchemaName] = schema
	return &huma.Schema{Ref: schemaRefPrefix + keySchemaName}
}

func (Section) Schema(huma.Registry) *huma.Schema {
	var sections []Section
	for _, defined := range definitions() {
		if !slices.Contains(sections, defined.section) {
			sections = append(sections, defined.section)
		}
	}
	schema := &huma.Schema{Type: huma.TypeString}
	for _, section := range sections {
		schema.Enum = append(schema.Enum, string(section))
	}
	schema.PrecomputeMessages()
	return schema
}

func (Type) Schema(huma.Registry) *huma.Schema {
	schema := &huma.Schema{Type: huma.TypeString, Enum: []any{string(TypeBoolean), string(TypeInteger)}}
	schema.PrecomputeMessages()
	return schema
}
