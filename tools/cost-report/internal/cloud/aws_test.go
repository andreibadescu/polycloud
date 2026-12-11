package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// Shared helpers for this package's tests: the fixture session of plan 3.17, the fake loaded with the three
// providers' tables, and ways to edit one answer for a variant.

const (
	testdata = "../../testdata/"
	repo     = "../../../../"
	sid      = "s-20261215-01"
)

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v.UTC()
}

var (
	started = at("2026-12-15T18:00:00Z")
	endedAt = at("2026-12-15T22:41:07Z")
	baseRun = at("2026-12-17T06:30:00Z")
)

var (
	sharedOnce sync.Once
	sharedVal  *contracts.Shared
	sharedErr  error
)

func shared(t *testing.T) *contracts.Shared {
	t.Helper()
	sharedOnce.Do(func() { sharedVal, sharedErr = contracts.LoadShared(repo) })
	if sharedErr != nil {
		t.Fatal(sharedErr)
	}
	return sharedVal
}

// lab gives the fake with the three providers' tables, and an environment at the base run's time.
func lab(t *testing.T) (*clitest.Fake, Env) {
	t.Helper()
	tmp := t.TempDir()
	f := clitest.New(t, tmp)
	for _, p := range []string{"aws", "azure", "gcp"} {
		f.Load(testdata + "cli/" + p + ".json")
	}
	return f, Env{Runner: f, TmpDir: tmp, Now: baseRun}
}

func awsAccount(t *testing.T) contracts.AWSAccount {
	t.Helper()
	a, err := contracts.ReadAWSAccount(testdata, "accounts/aws.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func azureAccount(t *testing.T) contracts.AzureAccount {
	t.Helper()
	a, err := contracts.ReadAzureAccount(testdata, "accounts/azure.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func gcpAccount(t *testing.T) contracts.GCPAccount {
	t.Helper()
	a, err := contracts.ReadGCPAccount(testdata, "accounts/gcp.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// aggregate starts the fixture session's sums for provider at the run's time.
func aggregate(t *testing.T, provider string, run time.Time) *cost.Aggregate {
	t.Helper()
	sh := shared(t)
	w, _ := cost.SessionWindow(started, endedAt, contracts.EndFromEndedAt, run)
	margin, has := sh.Margins[provider]
	return cost.NewAggregate(provider, cost.NewAttributor(sid, sh), w, cost.MakeCutoffs(endedAt, false, margin, has, sh.MaxStalenessHours))
}

func show(lines ...cost.Line) string {
	var parts []string
	for _, l := range lines {
		parts = append(parts, l.Name+" "+cost.FormatAmount(l.Before, 2)+"/"+cost.FormatAmount(l.After, 2))
	}
	return strings.Join(parts, "; ")
}

func showSum(s *cost.Sum) string {
	return cost.FormatAmount(s.Before(), 2) + "/" + cost.FormatAmount(s.After(), 2)
}

// figures prints an aggregate's sites, tenants, total, unattributed line and untagged period charges.
func figures(a *cost.Aggregate) string {
	return show(a.SiteLines([]string{"aws1", "aws2", "az1", "gcp1"})...) + " | " + show(a.TenantLines()...) + " | " +
		showSum(&a.Total) + " | " + showSum(&a.Unattributed) + " | " + showSum(&a.PeriodCharges)
}

// The expected figures of plan 3.17, before / after credits.
const (
	wantAWS   = "aws1 1.52/1.32; aws2 0.25/0.25; unknown 0.10/0.10 | platform 1.22/1.02; shop 0.55/0.55; unknown 0.10/0.10 | 1.87/1.67 | 0.09/0.08 | 0.40/0.25"
	wantAzure = "az1 1.30/1.30 | platform 0.80/0.80; stream 0.50/0.50 | 1.30/1.30 | 0.06/0.06 | 0.00/0.00"
	wantGCP   = "gcp1 1.65/1.35; unknown 0.05/0.05 | platform 1.20/0.90; shop 0.05/0.05; social 0.45/0.45 | 1.70/1.40 | 0.03/0.02 | 0.12/0.12"
)

func denylist(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(testdata + "denylist.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// public fails when text holds any deny-list entry.
func public(t *testing.T, what, text string) {
	t.Helper()
	for _, d := range denylist(t) {
		if strings.Contains(text, d) {
			t.Errorf("%s holds the deny-list entry %q: %s", what, d, text)
		}
	}
}

// wantErr checks that err is the tool's own error holding want, with no deny-list entry.
func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one holding %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q, want one holding %q", err, want)
	}
	public(t, "the error", err.Error())
}

// edit changes the JSON answer of a call: change gets the decoded answer and returns the new one.
func edit(t *testing.T, f *clitest.Fake, change func(v any) any, call []string) {
	t.Helper()
	a, ok := f.Answer(call[0], call[1:]...)
	if !ok {
		t.Fatalf("no answer for %v", call)
	}
	var v any
	if err := json.Unmarshal([]byte(a.Stdout), &v); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(change(v))
	if err != nil {
		t.Fatal(err)
	}
	a.Stdout = string(data)
	f.On(a, call[0], call[1:]...)
}

// set changes the value at path in a decoded JSON value: map keys, or list indexes.
func set(v any, value any, path ...string) any {
	cur := v
	for i, p := range path {
		last := i == len(path)-1
		switch c := cur.(type) {
		case map[string]any:
			if last {
				if value == nil {
					delete(c, p)
				} else {
					c[p] = value
				}
				return v
			}
			cur = c[p]
		case []any:
			n, err := strconv.Atoi(p)
			if err != nil {
				panic(p)
			}
			if last {
				c[n] = value
				return v
			}
			cur = c[n]
		default:
			panic(p)
		}
	}
	return v
}

// setter edits one path of an answer.
func setter(value any, path ...string) func(any) any {
	return func(v any) any { return set(v, value, path...) }
}

// fail answers a call with an error on stderr.
func fail(f *clitest.Fake, stderr string, call []string) {
	f.On(clitest.Answer{Stderr: stderr, Exit: 254}, call[0], call[1:]...)
}

// writeFixture writes a variant fixture file and returns its path.
func writeFixture(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The AWS calls of the fixture tables.
var (
	awsTail          = []string{"--output", "json", "--no-cli-pager"}
	awsExportArn     = "arn:aws:bcm-data-exports:us-east-1:111122223333:export/pc-aws0-fixture-focus-0f1x7ure"
	awsOtherArn      = "arn:aws:bcm-data-exports:us-east-1:111122223333:export/other-fixture-export-0f1x7ure"
	awsIdentity      = awsArgv("sts", "get-caller-identity")
	awsList          = awsArgv("bcm-data-exports", "list-exports", "--region", "us-east-1")
	awsTags          = awsArgv("bcm-data-exports", "list-tags-for-resource", "--resource-arn", awsExportArn, "--region", "us-east-1")
	awsOtherTags     = awsArgv("bcm-data-exports", "list-tags-for-resource", "--resource-arn", awsOtherArn, "--region", "us-east-1")
	awsGetExport     = awsArgv("bcm-data-exports", "get-export", "--export-arn", awsExportArn, "--region", "us-east-1")
	awsBucketTagging = awsArgv("s3api", "get-bucket-tagging", "--bucket", "pc-aws0-fixture-exports", "--expected-bucket-owner",
		"111122223333", "--region", "us-east-1")
	awsManifestKey = "fixture-prefix/pc-aws0-fixture-focus/metadata/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-Manifest.json"
	awsDataKey     = "fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-00001.csv.gz"
)

func awsArgv(args ...string) []string {
	return append(append([]string{"aws"}, args...), awsTail...)
}

func getObjectCall(key string) []string {
	return awsArgv("s3api", "get-object", "--bucket", "pc-aws0-fixture-exports", "--key", key, "--expected-bucket-owner",
		"111122223333", "--region", "us-east-1", clitest.Tmp)
}

func readAWS(t *testing.T, f *clitest.Fake, env Env) (Data, *cost.Aggregate, error) {
	t.Helper()
	agg := aggregate(t, cost.AWS, env.Now)
	d, err := ReadAWS(context.Background(), env, awsAccount(t), started, agg.Add)
	return d, agg, err
}

func TestReadAWS(t *testing.T) {
	f, env := lab(t)
	d, agg, err := readAWS(t, f, env)
	if err != nil {
		t.Fatal(err)
	}
	if !d.HasData || d.Source != SourceFocus12 || cost.FormatTime(d.DataAsOf) != "2026-12-17T03:00:00Z" {
		t.Errorf("data %+v", d)
	}
	if got := figures(agg); got != wantAWS {
		t.Errorf("figures\n%s\nwant\n%s", got, wantAWS)
	}
	want := []string{
		strings.Join(awsIdentity, " "), strings.Join(awsList, " "), strings.Join(awsOtherTags, " "), strings.Join(awsTags, " "),
		strings.Join(awsGetExport, " "), strings.Join(awsBucketTagging, " "),
		strings.Join(getObjectCall(awsManifestKey), " "), strings.Join(getObjectCall(awsDataKey), " "),
	}
	if got := f.Calls(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if entries, _ := os.ReadDir(env.TmpDir); len(entries) != 0 {
		t.Errorf("%d downloaded files left in the temporary directory", len(entries))
	}
}

func TestAWSIdentity(t *testing.T) {
	cases := map[string]map[string]any{
		"another account": {"UserId": "AROAOTHERFIXTURE0ID002:other-fixture-session", "Account": "444455556666",
			"Arn": "arn:aws:sts::444455556666:assumed-role/pc-aws0-costread/other-fixture-session"},
		"another role": {"UserId": "AROAFIXTURE0ROLE0ID001:fixture-session", "Account": "111122223333",
			"Arn": "arn:aws:sts::111122223333:assumed-role/fixture-admin/fixture-session"},
		"a user, not a role": {"UserId": "AROAFIXTURE0ROLE0ID001", "Account": "111122223333",
			"Arn": "arn:aws:iam::111122223333:user/fixture-admin"},
		"a role session name too short": {"UserId": "AROAFIXTURE0ROLE0ID001:x", "Account": "111122223333",
			"Arn": "arn:aws:sts::111122223333:assumed-role/pc-aws0-costread/x"},
		"the account in another field": {"Account": "", "Arn": "arn:aws:sts::111122223333:assumed-role/pc-aws0-costread/fixture-session"},
	}
	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			f, env := lab(t)
			edit(t, f, func(any) any { return id }, awsIdentity)
			_, _, err := readAWS(t, f, env)
			wantErr(t, err, "aws sts get-caller-identity answer, field ")
			if n := len(f.Calls()); n != 1 {
				t.Errorf("%d calls after a wrong identity, want 1", n)
			}
		})
	}
	t.Run("a failed call", func(t *testing.T) {
		f, env := lab(t)
		fail(f, clitest.CLIError("ExpiredToken", "GetCallerIdentity"), awsIdentity)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws sts get-caller-identity failed, code ExpiredToken")
		if n := len(f.Calls()); n != 1 {
			t.Errorf("%d calls", n)
		}
	})
}

func TestAWSExportByTag(t *testing.T) {
	t.Run("none carries the tags", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("polycloud-old", "ResourceTags", "0", "Value"), awsTags)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "0 exports carry the lab's account tags, want 1")
	})
	t.Run("two carry them", func(t *testing.T) {
		f, env := lab(t)
		a, _ := f.Answer(awsTags[0], awsTags[1:]...)
		f.On(a, awsOtherTags[0], awsOtherTags[1:]...)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "2 exports carry the lab's account tags, want 1")
	})
}

func TestAWSRefusedConfigurations(t *testing.T) {
	const s3 = "Export.DestinationConfigurations.S3Destination."
	const conf = s3 + "S3OutputConfigurations."
	cases := []struct {
		name  string
		value any
		path  string
		want  string
	}{
		{"daily", "DAILY", "Export.DataQuery.TableConfigurations.FOCUS_1_2_AWS.TIME_GRANULARITY",
			"field Export.DataQuery.TableConfigurations.FOCUS_1_2_AWS.TIME_GRANULARITY: not HOURLY"},
		{"no granularity", nil, "Export.DataQuery.TableConfigurations.FOCUS_1_2_AWS.TIME_GRANULARITY", "TIME_GRANULARITY: not HOURLY"},
		{"Parquet", "PARQUET", conf + "Format", "field " + conf + "Format: not TEXT_OR_CSV"},
		{"Parquet compression", "PARQUET", conf + "Compression", "field " + conf + "Compression: not GZIP"},
		{"ZIP", "ZIP", conf + "Compression", "Compression: not GZIP"},
		{"Athena", "ATHENA", conf + "OutputType", "field " + conf + "OutputType: not CUSTOM"},
		{"new files per run", "CREATE_NEW_REPORT", conf + "Overwrite", "field " + conf + "Overwrite: not OVERWRITE_REPORT"},
		{"CUR 2.0", "SELECT line_item_unblended_cost FROM COST_AND_USAGE_REPORT", "Export.DataQuery.QueryStatement",
			"field Export.DataQuery.QueryStatement: reads neither FOCUS_1_2_AWS nor FOCUS_1_0_AWS"},
		{"another bucket owner", "444455556666", s3 + "S3BucketOwner", "field " + s3 + "S3BucketOwner: not the account"},
		{"a bad export name", "pc aws0", "Export.Name", "field Export.Name: not a valid export name"},
		{"a bad bucket name", "Pc_Bucket", s3 + "S3Bucket", "field " + s3 + "S3Bucket: not a valid bucket name"},
		{"a bad region", "us-east", s3 + "S3Region", "field " + s3 + "S3Region: not a valid region"},
		{"a prefix with ..", "fixture-prefix/../other", s3 + "S3Prefix", "field " + s3 + "S3Prefix: not a valid prefix"},
		{"a prefix with a leading slash", "/fixture-prefix", s3 + "S3Prefix", "S3Prefix: not a valid prefix"},
		{"a prefix with an empty segment", "fixture-prefix//x", s3 + "S3Prefix", "S3Prefix: not a valid prefix"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, env := lab(t)
			edit(t, f, setter(c.value, strings.Split(c.path, ".")...), awsGetExport)
			_, _, err := readAWS(t, f, env)
			wantErr(t, err, c.want)
			if err != nil && !strings.HasPrefix(err.Error(), "aws bcm-data-exports get-export answer, field ") {
				t.Errorf("error %q doesn't name the answer and field", err)
			}
			if f.Count("aws s3api ") != 0 {
				t.Error("an S3 call after a refused configuration")
			}
		})
	}
	t.Run("FOCUS 1.0, always hourly", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, func(v any) any {
			set(v, "SELECT * FROM FOCUS_1_0_AWS", "Export", "DataQuery", "QueryStatement")
			return set(v, map[string]any{}, "Export", "DataQuery", "TableConfigurations")
		}, awsGetExport)
		d, _, err := readAWS(t, f, env)
		if err != nil || d.Source != SourceFocus10 {
			t.Errorf("%+v %v", d, err)
		}
	})
	t.Run("the bucket's marking", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("aws0-bootstrap", "TagSet", "5", "Value"), awsBucketTagging)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws s3api get-bucket-tagging answer, field TagSet: not the lab's account marking")
	})
}

func TestAWSEmptyPrefix(t *testing.T) {
	f, env := lab(t)
	edit(t, f, setter("", "Export", "DestinationConfigurations", "S3Destination", "S3Prefix"), awsGetExport)
	key := strings.TrimPrefix(awsManifestKey, "fixture-prefix/")
	m, _ := f.Answer(getObjectCall(awsManifestKey)[0], getObjectCall(awsManifestKey)[1:]...)
	manifest := writeFixture(t, "manifest.json", `{"dataFiles": ["s3://pc-aws0-fixture-exports/`+strings.TrimPrefix(awsDataKey, "fixture-prefix/")+`"]}`)
	m.File = manifest
	f.On(m, getObjectCall(key)[0], getObjectCall(key)[1:]...)
	dataCall := getObjectCall(awsDataKey)
	data, _ := f.Answer(dataCall[0], dataCall[1:]...)
	dataCall = getObjectCall(strings.TrimPrefix(awsDataKey, "fixture-prefix/"))
	f.On(data, dataCall[0], dataCall[1:]...)
	_, agg, err := readAWS(t, f, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := figures(agg); got != wantAWS {
		t.Errorf("figures %s", got)
	}
}

func TestAWSManifests(t *testing.T) {
	manifestCall := getObjectCall(awsManifestKey)
	t.Run("no delivery yet", func(t *testing.T) {
		f, env := lab(t)
		fail(f, "\naws: [ERROR]: An error occurred (NoSuchKey) when calling the GetObject operation: The specified key does not exist.\n", manifestCall)
		d, agg, err := readAWS(t, f, env)
		if err != nil || d.HasData || agg.Total.Before().Sign() != 0 {
			t.Errorf("%+v %v", d, err)
		}
	})
	t.Run("another failure", func(t *testing.T) {
		f, env := lab(t)
		fail(f, clitest.CLIError("AccessDenied", "GetObject"), manifestCall)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws s3api get-object failed, code AccessDenied")
	})
	t.Run("a timeout", func(t *testing.T) {
		f, env := lab(t)
		f.On(clitest.Answer{End: cli.EndTimeout}, manifestCall[0], manifestCall[1:]...)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws s3api get-object failed, timeout")
	})
	t.Run("a bad LastModified", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("17 Dec 2026", "LastModified"), manifestCall)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws s3api get-object answer for the aws manifest, 2026-12, field LastModified: not a timestamp")
	})
	for name, uri := range map[string]string{
		"another bucket":       "s3://pc-aws1-vm-fixture/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-00001.csv.gz",
		"another month":        "s3://pc-aws0-fixture-exports/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-11/pc-aws0-fixture-focus-00001.csv.gz",
		"outside by ..":        "s3://pc-aws0-fixture-exports/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/../../x.csv.gz",
		"not gzip CSV":         "s3://pc-aws0-fixture-exports/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-00001.snappy.parquet",
		"the metadata path":    "s3://pc-aws0-fixture-exports/fixture-prefix/pc-aws0-fixture-focus/metadata/BILLING_PERIOD=2026-12/x.csv.gz",
		"a deeper data folder": "s3://pc-aws0-fixture-exports/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/sub/x.csv.gz",
	} {
		t.Run("a data file in "+name, func(t *testing.T) {
			f, env := lab(t)
			m, _ := f.Answer(manifestCall[0], manifestCall[1:]...)
			m.File = writeFixture(t, "manifest.json", `{"dataFiles": ["s3://pc-aws0-fixture-exports/`+awsDataKey+`", "`+uri+`"]}`)
			f.On(m, manifestCall[0], manifestCall[1:]...)
			_, _, err := readAWS(t, f, env)
			wantErr(t, err, "aws manifest, 2026-12, dataFiles entry 2 of 2: not a gzip CSV file in the export's data path")
			if n := f.Count("aws s3api get-object"); n != 1 {
				t.Errorf("%d get-object calls, want only the manifest's", n)
			}
		})
	}
	t.Run("a manifest that isn't JSON", func(t *testing.T) {
		f, env := lab(t)
		m, _ := f.Answer(manifestCall[0], manifestCall[1:]...)
		m.File = writeFixture(t, "manifest.json", `{"dataFiles": ["s3://pc-aws0-fixture-exports/`+awsDataKey)
		f.On(m, manifestCall[0], manifestCall[1:]...)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws manifest, 2026-12: not the expected JSON")
	})
	t.Run("a data file with a bad amount", func(t *testing.T) {
		f, env := lab(t)
		data := getObjectCall(awsDataKey)
		a, _ := f.Answer(data[0], data[1:]...)
		a.File = writeFixture(t, "focus.csv", "BilledCost,BillingCurrency,ChargeCategory,ChargePeriodStart,ChargePeriodEnd,Tags\n"+
			"1.20,USD,Usage,2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,\nUSD111122223333,USD,Usage,2026-12-15T18:00:00Z,2026-12-15T19:00:00Z,\n")
		f.On(a, data[0], data[1:]...)
		_, _, err := readAWS(t, f, env)
		wantErr(t, err, "aws data file 1 of 1, 2026-12, row 3, column BilledCost: not a decimal amount")
	})
	t.Run("two months", func(t *testing.T) {
		f, env := lab(t)
		env.Now = at("2027-01-01T06:00:00Z")
		jan := strings.Replace(awsManifestKey, "2026-12", "2027-01", 1)
		fail(f, "\naws: [ERROR]: An error occurred (NoSuchKey) when calling the GetObject operation: The specified key does not exist.\n", getObjectCall(jan))
		d, agg, err := readAWS(t, f, env)
		if err != nil || !d.HasData {
			t.Fatalf("%+v %v", d, err)
		}
		if f.Count(strings.Join(getObjectCall(jan), " ")) != 1 {
			t.Error("January's manifest wasn't read")
		}
		if agg.Total.Before().Sign() <= 0 {
			t.Error("no rows")
		}
	})
}

func TestReadCSVSizeCap(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.csv.gz")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, MaxDataFile+1); err != nil {
		t.Fatal(err)
	}
	err := readCSV(p, true, cost.AWS, "aws data file 1 of 1, 2026-12", started, baseRun, func(*cost.Row) error { return nil })
	wantErr(t, err, "aws data file 1 of 1, 2026-12: over 512 MiB")
	if err := os.Truncate(p, 10); err != nil {
		t.Fatal(err)
	}
	err = readCSV(p, true, cost.AWS, "aws data file 1 of 1, 2026-12", started, baseRun, func(*cost.Row) error { return nil })
	wantErr(t, err, "aws data file 1 of 1, 2026-12: not gzip")
}

func TestHelpers(t *testing.T) {
	if got := strings.Join(months(at("2026-11-30T23:00:00Z"), at("2027-02-01T00:00:00Z")), ","); got != "2026-11,2026-12,2027-01,2027-02" {
		t.Errorf("months %s", got)
	}
	for p, want := range map[string]bool{"": true, "a": true, "a/b.c_d-e": true, ".": false, "a/..": false, "a//b": false,
		"/a": false, "a/": false, "a b": false, "a\\b": false} {
		if validPath(p, true) != want {
			t.Errorf("validPath(%q)", p)
		}
	}
	if validPath("", false) {
		t.Error("an empty path allowed")
	}
	var e *Error
	if !errors.As(failf("x %d", 1), &e) || e.Error() != "x 1" {
		t.Error("failf")
	}
}
