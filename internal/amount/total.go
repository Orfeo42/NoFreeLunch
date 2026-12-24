package amount

import (
	"errors"
	"math"
	"math/bits"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	lineDivisor = 100_000
	vatDivisor  = 10_000
)

type Line struct {
	RateKey    string
	Percentage Percentage
	Taxable    Money
}

type RateTotal struct {
	RateKey    string
	Percentage Percentage
	Taxable    Money
	VAT        Money
}

type Summary struct {
	Rates []RateTotal
	Net   Money
	VAT   Money
	Gross Money
}

func LineTotal(quantity Quantity, unitPrice UnitPrice) (Money, error) {
	return roundedProduct(int64(quantity), int64(unitPrice), lineDivisor)
}

func ExactQuantity(net Money, unitPrice UnitPrice) (Quantity, bool) {
	high, low := bits.Mul64(magnitude(int64(net)), lineDivisor)
	if unitPrice <= 0 || high >= magnitude(int64(unitPrice)) {
		return 0, false
	}
	quotient, remainder := bits.Div64(high, low, magnitude(int64(unitPrice)))
	if remainder != 0 || quotient > uint64(maxQuantity) {
		return 0, false
	}
	return Quantity(quotient), true
}

func HighestUnitPrice(net Money, quantity Quantity) UnitPrice {
	high, low := bits.Mul64(magnitude(int64(net)), lineDivisor)
	divisor := magnitude(int64(quantity))
	if quantity <= 0 || high >= divisor {
		return maxUnitPrice
	}
	quotient, remainder := bits.Div64(high, low, divisor)
	if remainder != 0 {
		low, carry := bits.Add64(low, lineDivisor/2-1, 0)
		quotient, _ = bits.Div64(high+carry, low, divisor)
	}
	return UnitPrice(min(quotient, uint64(maxUnitPrice)))
}

func VAT(taxable Money, percentage Percentage) (Money, error) {
	return roundedProduct(int64(taxable), int64(percentage), vatDivisor)
}

func Summarise(lines []Line) (Summary, error) {
	summary := Summary{Rates: []RateTotal{}}
	positions := make(map[string]int, len(lines))
	for _, line := range lines {
		position, seen := positions[line.RateKey]
		if !seen {
			position = len(summary.Rates)
			positions[line.RateKey] = position
			summary.Rates = append(summary.Rates, RateTotal{RateKey: line.RateKey, Percentage: line.Percentage})
		}
		rate := &summary.Rates[position]
		if rate.Percentage != line.Percentage {
			return Summary{}, apperr.New(apperr.ErrInternal, "one rate key with two percentages")
		}
		taxable, err := add(rate.Taxable, line.Taxable)
		if err != nil {
			return Summary{}, err
		}
		rate.Taxable = taxable
	}
	for index := range summary.Rates {
		rate := &summary.Rates[index]
		vat, vatErr := VAT(rate.Taxable, rate.Percentage)
		net, netErr := add(summary.Net, rate.Taxable)
		total, totalErr := add(summary.VAT, vat)
		if err := errors.Join(vatErr, netErr, totalErr); err != nil {
			return Summary{}, err
		}
		rate.VAT, summary.Net, summary.VAT = vat, net, total
	}
	gross, err := add(summary.Net, summary.VAT)
	if err != nil {
		return Summary{}, err
	}
	summary.Gross = gross
	return summary, nil
}

func add(left, right Money) (Money, error) {
	sum := left + right
	if (right > 0 && sum < left) || (right < 0 && sum > left) {
		return 0, apperr.New(apperr.ErrInternal, "amount overflow")
	}
	return sum, nil
}

func roundedProduct(left, right, divisor int64) (Money, error) {
	high, low := bits.Mul64(magnitude(left), magnitude(right))
	low, carry := bits.Add64(low, magnitude(divisor)>>1, 0)
	high += carry
	if high >= magnitude(divisor) {
		return 0, apperr.New(apperr.ErrInternal, "amount overflow")
	}
	quotient, _ := bits.Div64(high, low, magnitude(divisor))
	if quotient > math.MaxInt64 {
		return 0, apperr.New(apperr.ErrInternal, "amount overflow")
	}
	if (left < 0) != (right < 0) {
		return Money(-int64(quotient)), nil
	}
	return Money(quotient), nil
}

func magnitude(value int64) uint64 {
	absolute := max(value, -value)
	if absolute < 0 {
		return math.MaxInt64 + 1
	}
	return uint64(absolute)
}
