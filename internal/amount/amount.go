package amount

import (
	"strconv"
	"strings"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

type Money int64

type UnitPrice int64

type Quantity int64

type Percentage int64

const (
	priceDecimals      = 4
	priceMinDecimals   = 2
	quantityDecimals   = 3
	percentageDecimals = 2
	moneyDecimals      = 2

	maxUnitPrice  UnitPrice  = 99_999_999_999
	maxQuantity   Quantity   = 9_999_999_999
	maxPercentage Percentage = 10_000

	decimalBase = 10
	digits      = "0123456789"
	minus       = "-"
)

func ParseUnitPrice(text string) (UnitPrice, apperr.FieldCode) {
	value, code := parseScaled(text, priceDecimals, int64(maxUnitPrice))
	return UnitPrice(value), code
}

func ParseQuantity(text string) (Quantity, apperr.FieldCode) {
	unsigned, negative := strings.CutPrefix(text, minus)
	value, code := parseScaled(unsigned, quantityDecimals, int64(maxQuantity))
	if negative {
		value = -value
	}
	return Quantity(value), code
}

func ParsePercentage(text string) (Percentage, apperr.FieldCode) {
	value, code := parseScaled(text, percentageDecimals, int64(maxPercentage))
	return Percentage(value), code
}

func (m Money) String() string {
	return formatScaled(int64(m), moneyDecimals, moneyDecimals)
}

func (p UnitPrice) String() string {
	return formatScaled(int64(p), priceDecimals, priceMinDecimals)
}

func (q Quantity) String() string {
	return formatScaled(int64(q), quantityDecimals, 0)
}

func (p Percentage) String() string {
	return formatScaled(int64(p), percentageDecimals, 0)
}

func (p UnitPrice) MarshalText() ([]byte, error) {
	return []byte(p.String()), nil
}

func (q Quantity) MarshalText() ([]byte, error) {
	return []byte(q.String()), nil
}

func (p Percentage) MarshalText() ([]byte, error) {
	return []byte(p.String()), nil
}

func (p *UnitPrice) UnmarshalText(text []byte) error {
	value, code := ParseUnitPrice(string(text))
	if code != "" {
		return apperr.New(apperr.ErrValidation, "unit price not accepted")
	}
	*p = value
	return nil
}

func (q *Quantity) UnmarshalText(text []byte) error {
	value, code := ParseQuantity(string(text))
	if code != "" {
		return apperr.New(apperr.ErrValidation, "quantity not accepted")
	}
	*q = value
	return nil
}

func (p *Percentage) UnmarshalText(text []byte) error {
	value, code := ParsePercentage(string(text))
	if code != "" {
		return apperr.New(apperr.ErrValidation, "percentage not accepted")
	}
	*p = value
	return nil
}

func parseScaled(text string, decimals int, limit int64) (int64, apperr.FieldCode) {
	whole, fraction, point := strings.Cut(text, ".")
	if !onlyDigits(whole) || (point && !onlyDigits(fraction)) || len(fraction) > decimals {
		return 0, apperr.FieldInvalid
	}
	var value int64
	for _, digit := range whole + fraction + strings.Repeat("0", decimals-len(fraction)) {
		value = value*decimalBase + int64(digit-'0')
		if value > limit {
			return 0, apperr.FieldOutOfRange
		}
	}
	return value, ""
}

func onlyDigits(text string) bool {
	return text != "" && strings.Trim(text, digits) == ""
}

func formatScaled(value int64, decimals, minDecimals int) string {
	text := strconv.FormatInt(value, decimalBase)
	text, negative := strings.CutPrefix(text, minus)
	text = strings.Repeat("0", max(0, decimals+1-len(text))) + text
	point := len(text) - decimals
	whole, fraction := text[:point], strings.TrimRight(text[point:], "0")
	fraction += strings.Repeat("0", max(0, minDecimals-len(fraction)))
	if fraction != "" {
		whole += "." + fraction
	}
	if negative {
		return minus + whole
	}
	return whole
}
