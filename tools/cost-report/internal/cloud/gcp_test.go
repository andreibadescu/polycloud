package cloud

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// The Google Cloud calls of the fixture tables.
const (
	persist  = "polycloud-persist-fx01"
	focusDS  = "gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us"
	focusTbl = "gcp_billing_export_focus_01A2B3_C4D5E6_F7A8B9"
	stdDS    = "pc_gcp0_billing_fixture"
	stdTbl   = "gcp_billing_export_v1_01A2B3_C4D5E6_F7A8B9"
)

var (
	gcIdentity   = []string{"gcloud", "config", "get", "auth/impersonate_service_account", "--format=json", "--quiet"}
	gcProjects   = []string{"gcloud", "projects", "list", "--filter=labels.project=polycloud AND labels.scope=persist AND lifecycleState=ACTIVE", "--format=json", "--quiet"}
	gcDescribe   = []string{"gcloud", "billing", "projects", "describe", persist, "--format=json", "--quiet"}
	gcDescribe2  = []string{"gcloud", "billing", "projects", "describe", "fixture-other-proj01", "--format=json", "--quiet"}
	bqDatasets   = bqArgv("ls", "--max_results=1000")
	bqFocusShema = bqArgv("show", "--schema", persist+":"+focusDS+"."+focusTbl)
	bqStdSchema  = bqArgv("show", "--schema", persist+":"+stdDS+"."+stdTbl)
	bqStdShow    = bqArgv("show", persist+":"+stdDS)
	bqFocusShow  = bqArgv("show", persist+":"+focusDS)
	bqStdTables  = bqArgv("ls", "--max_results=1000", persist+":"+stdDS)
)

func bqArgv(args ...string) []string {
	return append([]string{"bq", "--format=json", "--headless", "--quiet", "--project_id=" + persist}, args...)
}

// bqQueryArgv is a query call with the caps of plan 3.12.
func bqQueryArgv(args ...string) []string {
	return bqArgv(append([]string{"query", "--use_legacy_sql=false", "--maximum_bytes_billed=1073741824", "--max_rows=100000"}, args...)...)
}

func readGCP(t *testing.T, env Env, choice string) (Data, *cost.Aggregate, error) {
	t.Helper()
	agg := aggregate(t, cost.GCP, env.Now)
	d, err := ReadGCP(context.Background(), env, gcpAccount(t), choice, started, agg.Add)
	return d, agg, err
}

func TestReadGCP(t *testing.T) {
	for _, c := range []struct {
		choice, source, reason string
		edit                   func(*testing.T, *clitest.Fake)
	}{
		{GCPAuto, GCPFocus, "", nil},
		{GCPFocus, GCPFocus, "", nil},
		{GCPStandard, GCPStandard, ReasonForced, nil},
		{GCPAuto, GCPStandard, ReasonFocusMissing, func(t *testing.T, f *clitest.Fake) {
			edit(t, f, func(v any) any { l := v.([]any); return append(l[:1], l[2:]...) }, bqDatasets)
		}},
		{GCPAuto, GCPStandard, ReasonFocusMissing, func(t *testing.T, f *clitest.Fake) {
			fail(f, "BigQuery error in show operation: Not found: Table polycloud-persist-fx01:"+focusDS+"."+focusTbl+"\n", bqFocusShema)
		}},
		{GCPAuto, GCPStandard, ReasonFocusSchemaChanged, func(t *testing.T, f *clitest.Fake) {
			edit(t, f, setter("FLOAT", "0", "type"), bqFocusShema)
		}},
		{GCPAuto, GCPStandard, ReasonFocusSchemaChanged, func(t *testing.T, f *clitest.Fake) {
			edit(t, f, setter("RECORD", "9", "mode"), bqFocusShema) // x_Labels no longer repeated
		}},
	} {
		name := c.choice + " gives " + c.source + " " + c.reason
		t.Run(name, func(t *testing.T) {
			f, env := lab(t)
			if c.edit != nil {
				c.edit(t, f)
			}
			d, agg, err := readGCP(t, env, c.choice)
			if err != nil {
				t.Fatal(err)
			}
			if !d.HasData || d.Source != c.source || d.FallbackReason != c.reason || cost.FormatTime(d.DataAsOf) != "2026-12-16T21:00:00Z" {
				t.Errorf("data %+v", d)
			}
			if got := figures(agg); got != wantGCP {
				t.Errorf("figures\n%s\nwant\n%s", got, wantGCP)
			}
			for _, call := range f.Calls() {
				if strings.Contains(call, " query ") && !strings.Contains(call, "--maximum_bytes_billed=1073741824 --max_rows=100000") {
					t.Errorf("a query without its caps: %s", call)
				}
			}
		})
	}
}

func TestGCPSourceRefused(t *testing.T) {
	t.Run("forced FOCUS with its schema changed", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("STRING", "4", "type"), bqFocusShema)
		_, _, err := readGCP(t, env, GCPFocus)
		wantErr(t, err, "gcp: the FOCUS export can't be used")
	})
	t.Run("forced standard without it", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("gcp1-network", "labels", "stack"), bqStdShow)
		_, _, err := readGCP(t, env, GCPStandard)
		wantErr(t, err, "gcp: the standard export can't be used")
	})
	t.Run("neither", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("FLOAT", "0", "type"), bqFocusShema)
		edit(t, f, setter("STRING", "5", "type"), bqStdSchema)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcp: the FOCUS export can't be used (focus-schema-changed) and the standard export can't be used either")
	})
	t.Run("100000 rows", func(t *testing.T) {
		f, env := lab(t)
		var b strings.Builder
		b.WriteString("[")
		for i := 0; i < 100000; i++ {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"period_start":"2026-12-15T18:00:00Z","period_end":"2026-12-15T19:00:00Z","currency":"USD","net":"0","credits":"0"}`)
		}
		b.WriteString("]")
		rows := rowsCall(t, f)
		f.On(clitest.Answer{Stdout: b.String()}, rows[0], rows[1:]...)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcp focus query output: 100000 rows, possibly truncated")
	})
	t.Run("no rows at all", func(t *testing.T) {
		f, env := lab(t)
		asOf := asOfCall(t, f)
		f.On(clitest.Answer{Stdout: `[{"as_of": null}]`}, asOf[0], asOf[1:]...)
		d, _, err := readGCP(t, env, GCPAuto)
		if err != nil || d.HasData {
			t.Errorf("%+v %v", d, err)
		}
		if f.Count(strings.Join(rowsCall(t, f), " ")) != 0 {
			t.Error("the row query ran on an empty table")
		}
	})
}

// asOfCall and rowsCall give the FOCUS queries' calls at the base run's time, as the fixture table holds them.
func asOfCall(t *testing.T, f *clitest.Fake) []string {
	t.Helper()
	sql := "SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', MAX(x_ExportTime)) AS as_of FROM `" + persist + "." + focusDS + "." + focusTbl + "`"
	call := bqQueryArgv(sql)
	if _, ok := f.Answer(call[0], call[1:]...); !ok {
		t.Fatal("no timestamp query in the table")
	}
	return call
}

func rowsCall(t *testing.T, f *clitest.Fake) []string {
	t.Helper()
	sql, err := source.FocusRowQuery(source.Table{Project: persist, Dataset: focusDS, Table: focusTbl})
	if err != nil {
		t.Fatal(err)
	}
	call := bqQueryArgv("--parameter=read_start:STRING:2026-12-15T18:00:00Z", "--parameter=read_end:STRING:2026-12-17T06:30:00Z", sql)
	if _, ok := f.Answer(call[0], call[1:]...); !ok {
		t.Fatal("no row query in the table")
	}
	return call
}

func TestGCPDatasets(t *testing.T) {
	t.Run("a dataset name outside BigQuery's rule", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("fixture-scratch", "0", "datasetReference", "datasetId"), bqDatasets)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "bq ls answer, entry 1 of 3, field datasetReference.datasetId: not a dataset name")
		if f.Count("bq --format=json --headless --quiet --project_id="+persist+" show") != 0 {
			t.Error("a call after a bad dataset name")
		}
	})
	t.Run("a dataset name over 1024 characters", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter(strings.Repeat("a", 1025), "0", "datasetReference", "datasetId"), bqDatasets)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "field datasetReference.datasetId: not a dataset name")
	})
	t.Run("two FOCUS datasets", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter(focusDS+"_eu", "0", "datasetReference", "datasetId"), bqDatasets)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "bq ls: 2 FOCUS export datasets, want at most 1")
	})
	t.Run("two labelled standard datasets", func(t *testing.T) {
		f, env := lab(t)
		a, _ := f.Answer(bqStdShow[0], bqStdShow[1:]...)
		other := bqArgv("show", persist+":fixture_scratch")
		f.On(a, other[0], other[1:]...)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "bq show: 2 datasets carry the gcp0-account labels, want at most 1")
	})
	t.Run("two standard tables", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("gcp_billing_export_v1_01A2B3-C4D5E6-F7A8B9", "0", "tableReference", "tableId"), bqStdTables)
		_, _, err := readGCP(t, env, GCPStandard)
		wantErr(t, err, "bq ls: 2 standard export tables, want at most 1")
	})
	t.Run("a failed schema read", func(t *testing.T) {
		f, env := lab(t)
		fail(f, "BigQuery error in show operation: Access Denied: Table polycloud-persist-fx01:"+focusDS+"\n", bqFocusShema)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "bq show failed, code access_denied")
	})
}

func TestGCPProjectRule(t *testing.T) {
	t.Run("one label-matched project billed to another account", func(t *testing.T) {
		f, env := lab(t)
		if _, _, err := readGCP(t, env, GCPAuto); err != nil {
			t.Fatal(err)
		}
		if f.Count(strings.Join(gcDescribe2, " ")) != 1 || f.Count(strings.Join(gcDescribe, " ")) != 1 {
			t.Error("not every label-matched project was described")
		}
	})
	t.Run("billing disabled", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter(false, "billingEnabled"), gcDescribe)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcloud: 2 label-matched active projects, 0 of them billed to the account of contracts/accounts/gcp.yaml, want 1")
	})
	t.Run("two matching", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("billingAccounts/01A2B3-C4D5E6-F7A8B9", "billingAccountName"), gcDescribe2)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcloud: 2 label-matched active projects, 2 of them billed to the account of contracts/accounts/gcp.yaml, want 1")
	})
	t.Run("none", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, func(any) any { return []any{} }, gcProjects)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcloud: 0 label-matched active projects, 0 of them billed")
	})
	t.Run("a project ID outside its pattern", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("Fixture_Other", "0", "projectId"), gcProjects)
		_, _, err := readGCP(t, env, GCPAuto)
		wantErr(t, err, "gcloud projects list answer, entry 1 of 2, field projectId: not a project ID")
		if f.Count("gcloud billing") != 0 {
			t.Error("a describe call after a bad project ID")
		}
	})
}

func TestGCPIdentity(t *testing.T) {
	for name, c := range map[string]struct {
		stdout, want string
		calls        int
	}{
		"impersonation unset": {"[]\n", "unset, not the cost-read service account", 1},
		"another account":     {`"fixture-owner-sa@polycloud-persist-fx01.iam.gserviceaccount.com"`, ": not the cost-read service account", 1},
		"a delegation chain": {`"fixture-delegate@fixture-other-proj03.iam.gserviceaccount.com,pc-gcp0-costread@polycloud-persist-fx01.iam.gserviceaccount.com"`,
			"a delegation chain, not the cost-read service account", 1},
		"not JSON":                         {"pc-gcp0-costread@polycloud-persist-fx01.iam.gserviceaccount.com\n", "not the expected JSON", 1},
		"the cost-read account of another": {`"pc-gcp0-costread@fixture-other-proj02.iam.gserviceaccount.com"`, "the cost-read service account of a project other than persist", 4},
	} {
		t.Run(name, func(t *testing.T) {
			f, env := lab(t)
			f.On(clitest.Answer{Stdout: c.stdout}, gcIdentity[0], gcIdentity[1:]...)
			_, _, err := readGCP(t, env, GCPAuto)
			wantErr(t, err, c.want)
			if n := len(f.Calls()); n != c.calls {
				t.Errorf("%d calls, want %d", n, c.calls)
			}
			if f.Count("bq ") != 0 {
				t.Error("a bq call after a wrong identity")
			}
		})
	}
}

func TestSchemaChecks(t *testing.T) {
	col := func(name, typ, mode string, fields ...schemaField) schemaField {
		return schemaField{Name: name, Type: typ, Mode: mode, Fields: fields}
	}
	focus := []schemaField{
		col("chargeperiodstart", "TIMESTAMP", ""), col("ChargePeriodEnd", "timestamp", ""), col("BillingCurrency", "STRING", ""),
		col("BilledCost", "BIGNUMERIC", ""), col("x_ExportTime", "TIMESTAMP", ""),
		col("x_Labels", "RECORD", "REPEATED", col("key", "STRING", ""), col("value", "STRING", "")),
		col("x_Credits", "RECORD", "REPEATED", col("amount", "NUMERIC", "")),
	}
	if !focusSchemaHolds(focus) {
		t.Error("a FOCUS schema in other cases refused")
	}
	focus[6].Fields[0].Type = "FLOAT"
	if focusSchemaHolds(focus) {
		t.Error("x_Credits.Amount FLOAT accepted")
	}
	std := []schemaField{
		col("usage_start_time", "TIMESTAMP", ""), col("usage_end_time", "TIMESTAMP", ""), col("export_time", "TIMESTAMP", ""),
		col("currency", "STRING", ""), col("cost", "NUMERIC", ""),
		col("labels", "RECORD", "REPEATED", col("key", "STRING", ""), col("value", "STRING", "")),
		col("credits", "RECORD", "REPEATED", col("amount", "FLOAT", "")),
	}
	if !standardSchemaHolds(std) {
		t.Error("a standard schema refused")
	}
	std[4].Type = "STRING"
	if standardSchemaHolds(std) {
		t.Error("cost STRING accepted")
	}
	if fmt.Sprint(column(std, "COST").Name) != "cost" {
		t.Error("column lookup isn't case-insensitive")
	}
}
