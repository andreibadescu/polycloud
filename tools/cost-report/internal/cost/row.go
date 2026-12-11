package cost

import (
	"math/big"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
)

// The providers, by the names the record's clouds use, and in the order every output lists them.
const (
	AWS   = contracts.AWS
	Azure = contracts.Azure
	GCP   = contracts.GCP
)

// Providers lists the providers in output order.
var Providers = []string{AWS, Azure, GCP}

// Tag is one of the session, site and tenant tag values of a row, as read (plan 3.6).
type Tag struct {
	Value    string
	Set      bool // a value was read
	Conflict bool // more than one accepted key held different values
}

// Row is the normalised form of a cost row from any source (plan 3.5).
type Row struct {
	Provider              string
	Start, End            time.Time // the charge period, UTC; End is after Start
	Currency              string    // a three-letter code
	Session, Site, Tenant Tag
	Gross                 *big.Rat // before credits
	Credit                *big.Rat // zero or negative
}

// Length is the row's charge period length.
func (r *Row) Length() time.Duration {
	return r.End.Sub(r.Start)
}
