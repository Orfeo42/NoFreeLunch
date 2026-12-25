package settings

import (
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const valueSchemaName = "SettingValue"

type Value struct {
	Type Type
	Flag bool
}

func Boolean(flag bool) Value {
	return Value{Type: TypeBoolean, Flag: flag}
}

func (v Value) MarshalJSON() ([]byte, error) {
	if v.Type != TypeBoolean {
		return nil, apperr.New(apperr.ErrInternal, "setting value has no type")
	}
	return strconv.AppendBool(nil, v.Flag), nil
}

func (v *Value) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true":
		*v = Boolean(true)
		return nil
	case "false":
		*v = Boolean(false)
		return nil
	}
	return apperr.New(apperr.ErrValidation, "setting value is not a boolean")
}

func (Value) Schema(registry huma.Registry) *huma.Schema {
	schema := &huma.Schema{Type: huma.TypeBoolean}
	schema.PrecomputeMessages()
	registry.Map()[valueSchemaName] = schema
	return &huma.Schema{Ref: schemaRefPrefix + valueSchemaName}
}
