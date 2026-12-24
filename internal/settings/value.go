package settings

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	valueSchemaName = "SettingValue"
	maxExactInteger = 1 << 53
	decimalBase     = 10
)

type Value struct {
	Type   Type
	Number int
	Flag   bool
}

func Integer(number int) Value {
	return Value{Type: TypeInteger, Number: number}
}

func Boolean(flag bool) Value {
	return Value{Type: TypeBoolean, Flag: flag}
}

func (v Value) MarshalJSON() ([]byte, error) {
	switch v.Type {
	case TypeInteger:
		return strconv.AppendInt(nil, int64(v.Number), decimalBase), nil
	case TypeBoolean:
		return strconv.AppendBool(nil, v.Flag), nil
	default:
		return nil, apperr.New(apperr.ErrInternal, "setting value has no type")
	}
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
	var number *float64
	if err := json.Unmarshal(data, &number); err != nil || number == nil ||
		*number != math.Trunc(*number) || math.Abs(*number) > maxExactInteger {
		return apperr.New(apperr.ErrValidation, "setting value is neither an integer nor a boolean")
	}
	*v = Integer(int(*number))
	return nil
}

func (Value) Schema(registry huma.Registry) *huma.Schema {
	schema := &huma.Schema{OneOf: []*huma.Schema{
		{Type: huma.TypeInteger, Format: "int64"},
		{Type: huma.TypeBoolean},
	}}
	schema.PrecomputeMessages()
	registry.Map()[valueSchemaName] = schema
	return &huma.Schema{Ref: schemaRefPrefix + valueSchemaName}
}
