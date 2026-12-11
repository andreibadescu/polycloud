// Package cost turns normalised cost rows into a session's sums, labels and after-end decision (cost-report plan
// 3.5 to 3.9).
package cost

import (
	"math/big"
	"regexp"
	"strings"
	"time"
)

var amountRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)

// ParseAmount reads a decimal amount, exactly. Anything that isn't a plain decimal with an optional exponent, such
// as an empty value, a fraction, NaN, Inf or a thousands separator, is refused.
func ParseAmount(s string) (*big.Rat, bool) {
	if !amountRe.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// FormatAmount rounds r half away from zero to places decimal places. A value that rounds to zero prints without
// a sign.
func FormatAmount(r *big.Rat, places int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	num := new(big.Int).Mul(new(big.Int).Abs(r.Num()), scale)
	q, rem := new(big.Int).QuoRem(num, r.Denom(), new(big.Int))
	if rem.Lsh(rem, 1).Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	if len(digits) <= places {
		digits = strings.Repeat("0", places-len(digits)+1) + digits
	}
	out := digits
	if places > 0 {
		out = digits[:len(digits)-places] + "." + digits[len(digits)-places:]
	}
	if r.Sign() < 0 && q.Sign() != 0 {
		out = "-" + out
	}
	return out
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidCurrency reports whether s is a three-letter ISO 4217 alphabetic code, as FOCUS specifies for
// BillingCurrency.
func ValidCurrency(s string) bool {
	return currencyRe.MatchString(s)
}

var (
	chargeTimeRe      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
	chargeTimeSpaceRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?$`)
	metadataTimeRe    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})$`)
	costExplorerRe    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(Z|[+-][0-9]{2}:[0-9]{2})$`)
)

func parseRFC3339(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// ParseChargeTime reads a charge period timestamp from a CSV export: YYYY-MM-DDTHH:MM:SS[.f]Z or
// YYYY-MM-DD HH:MM:SS[.f], with up to 9 fractional digits, both read as UTC.
func ParseChargeTime(s string) (time.Time, bool) {
	switch {
	case chargeTimeRe.MatchString(s):
		return parseRFC3339(s)
	case chargeTimeSpaceRe.MatchString(s):
		return parseRFC3339(strings.Replace(s, " ", "T", 1) + "Z")
	}
	return time.Time{}, false
}

// ParseMetadataTime reads a CLI metadata timestamp, such as S3's or a blob's LastModified: RFC 3339 with any
// offset, converted to UTC.
func ParseMetadataTime(s string) (time.Time, bool) {
	if !metadataTimeRe.MatchString(s) {
		return time.Time{}, false
	}
	return parseRFC3339(s)
}

// ParseCostExplorerTime reads a Cost Explorer date-time, such as LastUpdatedDate or a backfill's RequestedAt:
// seconds and an offset or Z, converted to UTC.
func ParseCostExplorerTime(s string) (time.Time, bool) {
	if !costExplorerRe.MatchString(s) {
		return time.Time{}, false
	}
	return parseRFC3339(s)
}

// TimeLayout is the form of every timestamp the outputs print.
const TimeLayout = "2006-01-02T15:04:05Z"

// FormatTime prints t in UTC, to the second.
func FormatTime(t time.Time) string {
	return t.UTC().Format(TimeLayout)
}
