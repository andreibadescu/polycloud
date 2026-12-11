package source

import (
	"errors"
	"regexp"
	"strings"
)

// Table is a BigQuery table, by its project, dataset and table names.
type Table struct {
	Project, Dataset, Table string
}

// The patterns every identifier must match before it is put in a query (plan 3.12): a project ID, and BigQuery's
// naming rule for datasets, ^[A-Za-z0-9_]{1,1024}$, which the export tables also follow. Go's regexp allows repeat
// counts up to 1000 only, so the length is checked apart.
var (
	projectRe = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	nameRe    = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// MaxNameLength is the longest dataset or table name.
const MaxNameLength = 1024

// ValidName reports whether s follows BigQuery's dataset naming rule.
func ValidName(s string) bool {
	return len(s) <= MaxNameLength && nameRe.MatchString(s)
}

// ErrIdentifier is returned for a project, dataset or table name outside its pattern.
var ErrIdentifier = errors.New("a BigQuery identifier outside its pattern")

// ref gives the table's reference in backticks, the only identifiers the queries hold.
func (t Table) ref() (string, error) {
	if !projectRe.MatchString(t.Project) || !ValidName(t.Dataset) || !ValidName(t.Table) {
		return "", ErrIdentifier
	}
	return "`" + t.Project + "." + t.Dataset + "." + t.Table + "`", nil
}

// The queries' fixed text. {table} is the only part filled in; values come only through the query parameters
// @read_start and @read_end, named to avoid the reserved keywords FROM and TO.
const (
	focusRowSQL = `SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodStart) AS period_start,
  FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodEnd) AS period_end, BillingCurrency AS currency,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'session') AS session,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'site') AS site,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'tenant') AS tenant,
  CAST(SUM(BilledCost) AS STRING) AS net,
  CAST(SUM((SELECT IFNULL(SUM(c.Amount), 0) FROM UNNEST(x_Credits) AS c)) AS STRING) AS credits
FROM {table}
WHERE ChargePeriodEnd > PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_start)
  AND ChargePeriodStart < PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_end)
GROUP BY period_start, period_end, currency, session, site, tenant`

	standardRowSQL = `SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', usage_start_time) AS period_start,
  FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', usage_end_time) AS period_end, currency AS currency,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'session') AS session,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'site') AS site,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'tenant') AS tenant,
  CAST(SUM(CAST(cost AS NUMERIC)) AS STRING) AS gross,
  CAST(SUM((SELECT IFNULL(SUM(CAST(c.amount AS NUMERIC)), 0) FROM UNNEST(credits) AS c)) AS STRING) AS credits
FROM {table}
WHERE usage_end_time > PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_start)
  AND usage_start_time < PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_end)
GROUP BY period_start, period_end, currency, session, site, tenant`

	focusAsOfSQL    = `SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', MAX(x_ExportTime)) AS as_of FROM {table}`
	standardAsOfSQL = `SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', MAX(export_time)) AS as_of FROM {table}`
)

func fill(sql string, t Table) (string, error) {
	ref, err := t.ref()
	if err != nil {
		return "", err
	}
	return strings.Replace(sql, "{table}", ref, 1), nil
}

// FocusRowQuery is the FOCUS table's row query: one row per period, currency and session, site and tenant labels.
func FocusRowQuery(t Table) (string, error) { return fill(focusRowSQL, t) }

// StandardRowQuery is the standard export table's row query, the same shape.
func StandardRowQuery(t Table) (string, error) { return fill(standardRowSQL, t) }

// FocusAsOfQuery gives the FOCUS table's latest append time. It takes no parameters.
func FocusAsOfQuery(t Table) (string, error) { return fill(focusAsOfSQL, t) }

// StandardAsOfQuery gives the standard table's latest append time. It takes no parameters.
func StandardAsOfQuery(t Table) (string, error) { return fill(standardAsOfSQL, t) }
