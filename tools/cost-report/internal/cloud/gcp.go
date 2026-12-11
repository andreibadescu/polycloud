package cloud

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// Google Cloud (plan 3.12).

// The --gcp-source choices.
const (
	GCPAuto     = "auto"
	GCPFocus    = source.SourceFocus
	GCPStandard = source.SourceStandard
)

// Fallback reasons of a standard source.
const (
	ReasonFocusMissing       = "focus-missing"
	ReasonFocusSchemaChanged = "focus-schema-changed"
	ReasonForced             = "forced"
)

// The BigQuery caps (plan section 4).
const (
	maxBytesBilled = "1073741824"
	maxRows        = "100000"
)

var (
	costReadSARe = regexp.MustCompile(`^pc-gcp0-costread@([a-z][a-z0-9-]{4,28}[a-z0-9])\.iam\.gserviceaccount\.com$`)
	projectIDRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	locationRe   = regexp.MustCompile(`^[a-z0-9_]+$`)
)

// gcpStandardLabels is the standard export dataset's marking (plan 3.12 step 4).
var gcpStandardLabels = map[string]string{"project": "polycloud", "stack": "gcp0-account"}

// gcloudCall runs one gcloud call: the subcommand words, then args, then --format=json --quiet.
func gcloudCall(ctx context.Context, env Env, sub []string, args ...string) ([]byte, error) {
	argv := append(append(append([]string(nil), sub...), args...), "--format=json", "--quiet")
	return cli.Call(ctx, env.Runner, "gcloud "+strings.Join(sub, " "), "gcloud", argv...)
}

// bqCall runs one bq call: the global flags, with the persist project, then the subcommand and its args.
func bqCall(ctx context.Context, env Env, persist, sub string, args ...string) ([]byte, error) {
	argv := append([]string{"--format=json", "--headless", "--quiet", "--project_id=" + persist, sub}, args...)
	return cli.Call(ctx, env.Runner, "bq "+sub, "bq", argv...)
}

// gcpExports is what plan 3.12 steps 1 to 4 find. A missing dataset or table is empty.
type gcpExports struct {
	persist       string
	billingUnder  string // the billing account ID with - replaced by _
	focusDataset  string
	focusTable    string        // empty when the FOCUS dataset or its table is missing
	focusSchema   []schemaField // the FOCUS table's schema
	standardDS    string
	standardTable string // empty when the standard dataset or its table is missing
}

// schemaField is one column of bq show --schema.
type schemaField struct {
	Name   string        `json:"name"`
	Type   string        `json:"type"`
	Mode   string        `json:"mode"`
	Fields []schemaField `json:"fields"`
}

// CheckGCPIdentity is plan 3.12 step 1, a local read: gcloud's auth/impersonate_service_account must be the
// cost-read service account alone, which bq follows too. It returns that account's project.
func CheckGCPIdentity(ctx context.Context, env Env) (string, error) {
	out, err := gcloudCall(ctx, env, []string{"config", "get"}, "auth/impersonate_service_account")
	if err != nil {
		return "", err
	}
	const what = "gcloud config get auth/impersonate_service_account answer"
	var v any
	if err := decode(out, &v, what); err != nil {
		return "", err
	}
	switch a := v.(type) {
	case []any:
		if len(a) == 0 {
			return "", failf("%s: unset, not the cost-read service account", what)
		}
	case string:
		if strings.Contains(a, ",") {
			return "", failf("%s: a delegation chain, not the cost-read service account", what)
		}
		if m := costReadSARe.FindStringSubmatch(a); m != nil {
			return m[1], nil
		}
		return "", failf("%s: not the cost-read service account", what)
	}
	return "", failf("%s: not the expected JSON", what)
}

// findGCPExports is plan 3.12 steps 1 to 4: the identity check, the persist project and both export datasets.
func findGCPExports(ctx context.Context, env Env, acct contracts.GCPAccount) (*gcpExports, error) {
	saProject, err := CheckGCPIdentity(ctx, env)
	if err != nil {
		return nil, err
	}
	out, err := gcloudCall(ctx, env, []string{"projects", "list"},
		"--filter=labels.project=polycloud AND labels.scope=persist AND lifecycleState=ACTIVE")
	if err != nil {
		return nil, err
	}
	var projects []struct {
		ProjectID string `json:"projectId"`
	}
	if err := decode(out, &projects, "gcloud projects list answer"); err != nil {
		return nil, err
	}
	var kept []string
	for i, p := range projects {
		if !projectIDRe.MatchString(p.ProjectID) {
			return nil, failf("gcloud projects list answer, entry %d of %d, field projectId: not a project ID", i+1, len(projects))
		}
		out, err := gcloudCall(ctx, env, []string{"billing", "projects", "describe"}, p.ProjectID)
		if err != nil {
			return nil, err
		}
		var b struct {
			BillingAccountName string `json:"billingAccountName"`
			BillingEnabled     bool   `json:"billingEnabled"`
		}
		if err := decode(out, &b, "gcloud billing projects describe answer"); err != nil {
			return nil, err
		}
		if b.BillingAccountName == "billingAccounts/"+acct.BillingAccountID && b.BillingEnabled {
			kept = append(kept, p.ProjectID)
		}
	}
	if len(kept) != 1 {
		return nil, failf("gcloud: %d label-matched active projects, %d of them billed to the account of %s, want 1",
			len(projects), len(kept), contracts.GCPAccountFile)
	}
	x := &gcpExports{persist: kept[0], billingUnder: strings.ReplaceAll(acct.BillingAccountID, "-", "_")}
	if saProject != x.persist {
		return nil, failf("gcloud config get auth/impersonate_service_account answer: the cost-read service account of a project other than persist")
	}

	out, err = bqCall(ctx, env, x.persist, "ls", "--max_results=1000")
	if err != nil {
		return nil, err
	}
	var datasets []struct {
		DatasetReference struct {
			DatasetID string `json:"datasetId"`
		} `json:"datasetReference"`
	}
	if err := decode(out, &datasets, "bq ls answer"); err != nil {
		return nil, err
	}
	focusPrefix := "gcp_billing_immutable_" + x.billingUnder + "_"
	var others []string
	nFocus := 0
	for i, d := range datasets {
		name := d.DatasetReference.DatasetID
		if !source.ValidName(name) {
			return nil, failf("bq ls answer, entry %d of %d, field datasetReference.datasetId: not a dataset name", i+1, len(datasets))
		}
		if loc, ok := strings.CutPrefix(name, focusPrefix); ok && locationRe.MatchString(loc) {
			nFocus++
			x.focusDataset = name
			continue
		}
		others = append(others, name)
	}
	if nFocus > 1 {
		return nil, failf("bq ls: %d FOCUS export datasets, want at most 1", nFocus)
	}
	if x.focusDataset != "" {
		table := "gcp_billing_export_focus_" + x.billingUnder
		schema, found, err := bqSchema(ctx, env, x.persist, x.focusDataset, table)
		if err != nil {
			return nil, err
		}
		if found {
			x.focusTable, x.focusSchema = table, schema
		}
	}

	nStandard := 0
	for _, name := range others {
		out, err := bqCall(ctx, env, x.persist, "show", x.persist+":"+name)
		if err != nil {
			return nil, err
		}
		var ds struct {
			Labels map[string]string `json:"labels"`
		}
		if err := decode(out, &ds, "bq show answer"); err != nil {
			return nil, err
		}
		if tagged(ds.Labels, gcpStandardLabels) {
			nStandard++
			x.standardDS = name
		}
	}
	if nStandard > 1 {
		return nil, failf("bq show: %d datasets carry the gcp0-account labels, want at most 1", nStandard)
	}
	if x.standardDS != "" {
		out, err := bqCall(ctx, env, x.persist, "ls", "--max_results=1000", x.persist+":"+x.standardDS)
		if err != nil {
			return nil, err
		}
		var tables []struct {
			TableReference struct {
				TableID string `json:"tableId"`
			} `json:"tableReference"`
		}
		if err := decode(out, &tables, "bq ls answer"); err != nil {
			return nil, err
		}
		names := map[string]bool{
			"gcp_billing_export_v1_" + x.billingUnder:        true,
			"gcp_billing_export_v1_" + acct.BillingAccountID: true,
		}
		n := 0
		for _, t := range tables {
			if names[t.TableReference.TableID] {
				n++
				x.standardTable = t.TableReference.TableID
			}
		}
		if n > 1 {
			return nil, failf("bq ls: %d standard export tables, want at most 1", n)
		}
	}
	return x, nil
}

// bqSchema reads a table's schema with bq show --schema. found is false when bq answers that the table isn't
// there.
func bqSchema(ctx context.Context, env Env, persist, dataset, table string) ([]schemaField, bool, error) {
	out, err := bqCall(ctx, env, persist, "show", "--schema", persist+":"+dataset+"."+table)
	if err != nil {
		var f *cli.Failure
		if errors.As(err, &f) && !f.Ended && f.Code == "not_found" {
			return nil, false, nil
		}
		return nil, false, err
	}
	var schema []schemaField
	if err := decode(out, &schema, "bq show --schema answer"); err != nil {
		return nil, false, err
	}
	return schema, true, nil
}

// column finds a column by name, case-insensitively: BigQuery column names are case-insensitive.
func column(fields []schemaField, name string) *schemaField {
	for i := range fields {
		if strings.EqualFold(fields[i].Name, name) {
			return &fields[i]
		}
	}
	return nil
}

// hasColumn reports whether fields has the column name, of one of the types.
func hasColumn(fields []schemaField, name string, types ...string) bool {
	c := column(fields, name)
	if c == nil {
		return false
	}
	for _, t := range types {
		if strings.EqualFold(c.Type, t) {
			return true
		}
	}
	return false
}

// focusSchemaHolds checks the FOCUS table's columns (plan 3.12).
func focusSchemaHolds(s []schemaField) bool {
	if !hasColumn(s, "ChargePeriodStart", "TIMESTAMP") || !hasColumn(s, "ChargePeriodEnd", "TIMESTAMP") ||
		!hasColumn(s, "BillingCurrency", "STRING") || !hasColumn(s, "BilledCost", "NUMERIC", "BIGNUMERIC") ||
		!hasColumn(s, "x_ExportTime", "TIMESTAMP") {
		return false
	}
	labels, credits := column(s, "x_Labels"), column(s, "x_Credits")
	return repeatedRecord(labels) && hasColumn(labels.Fields, "key", "STRING") && hasColumn(labels.Fields, "value", "STRING") &&
		repeatedRecord(credits) && hasColumn(credits.Fields, "Amount", "NUMERIC", "BIGNUMERIC")
}

func repeatedRecord(c *schemaField) bool {
	return c != nil && strings.EqualFold(c.Type, "RECORD") && strings.EqualFold(c.Mode, "REPEATED")
}

// standardSchemaHolds checks the standard table's columns (plan 3.12).
func standardSchemaHolds(s []schemaField) bool {
	if !hasColumn(s, "usage_start_time", "TIMESTAMP") || !hasColumn(s, "usage_end_time", "TIMESTAMP") ||
		!hasColumn(s, "export_time", "TIMESTAMP") || !hasColumn(s, "currency", "STRING") ||
		!hasColumn(s, "cost", "FLOAT", "NUMERIC") {
		return false
	}
	labels, credits := column(s, "labels"), column(s, "credits")
	return labels != nil && hasColumn(labels.Fields, "key", "STRING") && hasColumn(labels.Fields, "value", "STRING") &&
		credits != nil && hasColumn(credits.Fields, "amount", "FLOAT", "NUMERIC")
}

// chooseGCPSource picks the source to read (plan 3.12): FOCUS when its dataset and table exist and its schema
// holds, under auto or focus; else the standard export, with its fallback reason, when its table exists and its
// schema holds.
func chooseGCPSource(ctx context.Context, env Env, x *gcpExports, choice string) (source.Table, string, string, error) {
	focusOK := x.focusTable != "" && focusSchemaHolds(x.focusSchema)
	if choice != GCPStandard && focusOK {
		return source.Table{Project: x.persist, Dataset: x.focusDataset, Table: x.focusTable}, GCPFocus, "", nil
	}
	if choice == GCPFocus {
		return source.Table{}, "", "", failf("gcp: the FOCUS export can't be used")
	}
	reason := ReasonForced
	if choice == GCPAuto {
		reason = ReasonFocusMissing
		if x.focusTable != "" {
			reason = ReasonFocusSchemaChanged
		}
	}
	if x.standardTable != "" {
		schema, found, err := bqSchema(ctx, env, x.persist, x.standardDS, x.standardTable)
		if err != nil {
			return source.Table{}, "", "", err
		}
		if found && standardSchemaHolds(schema) {
			return source.Table{Project: x.persist, Dataset: x.standardDS, Table: x.standardTable}, GCPStandard, reason, nil
		}
	}
	if choice == GCPStandard {
		return source.Table{}, "", "", failf("gcp: the standard export can't be used")
	}
	return source.Table{}, "", "", failf("gcp: the FOCUS export can't be used (%s) and the standard export can't be used either", reason)
}

// bqQuery runs one query with the caps of plan 3.12, and the given parameters.
func bqQuery(ctx context.Context, env Env, persist, sql string, params ...string) ([]byte, error) {
	args := []string{"--use_legacy_sql=false", "--maximum_bytes_billed=" + maxBytesBilled, "--max_rows=" + maxRows}
	args = append(append(args, params...), sql)
	return bqCall(ctx, env, persist, "query", args...)
}

// ReadGCP reads the chosen Google Cloud export (plan 3.12) and emits its rows in the read range, from readStart to
// the run's time. choice is auto, focus or standard. The timestamp query runs first, so every row it covers is
// read; a table with no rows has no data, and its row query isn't run.
func ReadGCP(ctx context.Context, env Env, acct contracts.GCPAccount, choice string, readStart time.Time, emit func(*cost.Row) error) (Data, error) {
	x, err := findGCPExports(ctx, env, acct)
	if err != nil {
		return Data{}, err
	}
	table, src, reason, err := chooseGCPSource(ctx, env, x, choice)
	if err != nil {
		return Data{}, err
	}
	asOfSQL, rowSQL, ok := queries(table, src)
	if !ok {
		return Data{}, failf("gcp %s query: a table name outside its pattern", src)
	}
	d := Data{Source: src, FallbackReason: reason}
	out, err := bqQuery(ctx, env, x.persist, asOfSQL)
	if err != nil {
		return Data{}, err
	}
	asOf, ok, err := source.ReadGCPAsOf(out, src)
	if err != nil || !ok {
		return d, err
	}
	d.HasData, d.DataAsOf = true, asOf
	out, err = bqQuery(ctx, env, x.persist, rowSQL,
		"--parameter=read_start:STRING:"+cost.FormatTime(readStart), "--parameter=read_end:STRING:"+cost.FormatTime(env.Now))
	if err != nil {
		return Data{}, err
	}
	if err := source.ReadGCPRows(out, src, readStart, env.Now, emit); err != nil {
		return Data{}, err
	}
	return d, nil
}

// queries gives the source's two queries. ok is false when a table name is outside its pattern.
func queries(t source.Table, src string) (asOf, rows string, ok bool) {
	var err error
	if src == GCPFocus {
		asOf, err = source.FocusAsOfQuery(t)
		if err == nil {
			rows, err = source.FocusRowQuery(t)
		}
	} else {
		asOf, err = source.StandardAsOfQuery(t)
		if err == nil {
			rows, err = source.StandardRowQuery(t)
		}
	}
	return asOf, rows, err == nil
}
