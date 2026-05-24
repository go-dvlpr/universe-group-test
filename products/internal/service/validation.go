package service

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

const (
	minProductNameLength        = 2
	maxProductNameLength        = 120
	minProductDescriptionLength = 10
	maxProductDescriptionLength = 2000
	maxPriceScale               = int32(4)
	maxProductPriceCoefficient  = int64(9999999999999)
)

func normalizeProductName(name string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
}

func normalizeProductDescription(description string) string {
	description = strings.TrimSpace(description)
	description = strings.ReplaceAll(description, "\r\n", "\n")

	return strings.ReplaceAll(description, "\r", "\n")
}

func isValidProductName(name string) bool {
	return hasRuneLengthBetween(name, minProductNameLength, maxProductNameLength) &&
		hasOnlyAllowedTextRunes(name, false)
}

func isValidProductDescription(description string) bool {
	return hasRuneLengthBetween(
		description,
		minProductDescriptionLength,
		maxProductDescriptionLength,
	) && hasOnlyAllowedTextRunes(description, true)
}

func hasRuneLengthBetween(value string, minLength int, maxLength int) bool {
	if !utf8.ValidString(value) {
		return false
	}

	length := utf8.RuneCountInString(value)

	return length >= minLength && length <= maxLength
}

func hasOnlyAllowedTextRunes(value string, allowMultiline bool) bool {
	for _, valueRune := range value {
		if allowMultiline && (valueRune == '\n' || valueRune == '\t') {
			continue
		}

		if unicode.Is(unicode.C, valueRune) {
			return false
		}
	}

	return true
}

func isValidPrice(price decimal.Decimal) bool {
	maxProductPrice := decimal.New(maxProductPriceCoefficient, -maxPriceScale)

	return price.IsPositive() &&
		price.Exponent() >= -maxPriceScale &&
		!price.GreaterThan(maxProductPrice)
}
