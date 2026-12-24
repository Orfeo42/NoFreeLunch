package spreadsheet

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

const (
	maxCents       = 99_999_999_999
	maxNumber      = 999_999_999
	maxDateSerial  = 2_958_465
	centsPerUnit   = 100
	noiseScale     = 1_000_000
	noisePerCent   = noiseScale / centsPerUnit
	roundedBeyond  = 0.0001
	longestDueDays = 400
)

type cellState int

const (
	cellEmpty cellState = iota
	cellText
	cellTooLarge
	cellNumber
)

type money struct {
	state   cellState
	cents   amount.Money
	rounded bool
}

func (m money) isNothing() bool {
	return m.state == cellEmpty || (m.state == cellNumber && m.cents == 0)
}

func toMoney(text string, asText bool) money {
	if text == "" {
		return money{state: cellEmpty}
	}
	value, ok := toDecimal(text)
	if asText || !ok {
		return money{state: cellText}
	}
	if math.Abs(value) > maxCents/centsPerUnit {
		return money{state: cellTooLarge}
	}
	cents := math.Round(math.Round(value*noiseScale) / noisePerCent)
	return money{
		state:   cellNumber,
		cents:   amount.Money(cents),
		rounded: math.Abs(value-cents/centsPerUnit) > roundedBeyond,
	}
}

func toDecimal(text string) (float64, bool) {
	if !regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`).MatchString(text) {
		return 0, false
	}
	value, err := strconv.ParseFloat(text, 64)
	return value, err == nil
}

func toDate(text string, asText, date1904 bool) (string, bool) {
	serial, ok := toDecimal(text)
	if asText || !ok || serial < 1 || serial > maxDateSerial {
		return "", false
	}
	found, err := excelize.ExcelDateToTime(serial, date1904)
	if err != nil {
		return "", false
	}
	return found.Format(time.DateOnly), true
}

func toDueDate(text, date string, asText, date1904 bool) (string, bool) {
	due, ok := toDate(text, asText, date1904)
	from, err := time.Parse(time.DateOnly, date)
	if !ok || err != nil || due < date || due > from.AddDate(0, 0, longestDueDays).Format(time.DateOnly) {
		return "", false
	}
	return due, true
}

func toNumber(text string) (int64, bool) {
	value, ok := toDecimal(text)
	if !ok || value < 1 || value > maxNumber || value != math.Trunc(value) {
		return 0, false
	}
	return int64(value), true
}

func toNumberE(text string) (int64, bool) {
	compact := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, text)
	found := regexp.MustCompile(`^(?:(\d+)(?:/?E)?|E\.?(\d+))$`).FindStringSubmatch(compact)
	if found == nil {
		return toNumber(compact)
	}
	return toNumber(found[1] + found[2])
}

func toMethod(text string) (invoice.PaymentMethod, bool) {
	switch strings.ToLower(strings.Join(strings.Fields(text), "")) {
	case "bonifico":
		return invoice.MethodBankTransfer, true
	case "ricevutabancaria", "ri.ba.", "riba":
		return invoice.MethodBankReceipt, true
	case "assegno":
		return invoice.MethodCheck, true
	case "bancomat", "carta", "pos":
		return invoice.MethodCard, true
	case "contanti":
		return invoice.MethodCash, true
	default:
		return invoice.MethodOther, false
	}
}
