// Package cloud finds each provider's cost export and reads it through the cloud CLIs (cost-report plan 3.10 to
// 3.14): the identity checks, the discovery of each export, the downloads and queries, activate-tags and
// export-check. Every error is the tool's own fixed text: it names a repository file by its path and field, a
// downloaded file by provider, month and index, an answer by its CLI call and field, or a failed call by its CLI,
// subcommand and error code. Never a value read from a cloud or a file, and never a library's error text.
package cloud

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// Env is what every reader needs from the run.
type Env struct {
	Runner cli.Runner
	TmpDir string    // the command's temporary directory, in the container's own filesystem
	Now    time.Time // the run's time
}

// Error is a reader's failure, with its fixed text.
type Error struct {
	Msg string
}

func (e *Error) Error() string { return e.Msg }

// failf builds an Error. Its arguments are only fixed texts, counts and months, never values read from a cloud.
func failf(format string, a ...any) error {
	return &Error{Msg: fmt.Sprintf(format, a...)}
}

// Data is what reading a provider gave, besides its rows.
type Data struct {
	HasData        bool // some export data has been delivered
	Source         string
	FallbackReason string
	DataAsOf       time.Time
}

// The limits on downloaded files (plan section 4).
const (
	MaxDataFile = 512 << 20
	maxManifest = 16 << 20
)

// decode reads a CLI's JSON answer into v. what names the answer in the error.
func decode(data []byte, v any, what string) error {
	if err := json.Unmarshal(data, v); err != nil {
		return failf("%s: not the expected JSON", what)
	}
	return nil
}

// readFile reads a downloaded file of at most limit bytes. what names it by provider, month and index.
func readFile(path string, limit int64, what string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, failf("%s: can't be read", what)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, failf("%s: can't be read", what)
	}
	if int64(len(data)) > limit {
		return nil, failf("%s: too large", what)
	}
	return data, nil
}

// readCSV reads a downloaded FOCUS CSV file, gzip-compressed or not, into rows. A file over MaxDataFile is refused.
func readCSV(path string, gz bool, provider, what string, readStart, readEnd time.Time, emit func(*cost.Row) error) error {
	fi, err := os.Stat(path)
	if err != nil {
		return failf("%s: can't be read", what)
	}
	if fi.Size() > MaxDataFile {
		return failf("%s: over 512 MiB", what)
	}
	f, err := os.Open(path)
	if err != nil {
		return failf("%s: can't be read", what)
	}
	defer f.Close()
	var r io.Reader = f
	if gz {
		z, err := gzip.NewReader(f)
		if err != nil {
			return failf("%s: not gzip", what)
		}
		defer z.Close()
		r = z
	}
	return source.ReadFOCUSCSV(r, provider, what, readStart, readEnd, emit)
}

// months lists the months from start's to end's, in UTC, as YYYY-MM.
func months(start, end time.Time) []string {
	var out []string
	m := time.Date(start.UTC().Year(), start.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(end.UTC().Year(), end.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	for !m.After(last) {
		out = append(out, m.Format("2006-01"))
		m = m.AddDate(0, 1, 0)
	}
	return out
}

// segmentRe is one segment of an S3 prefix or an Azure root folder.
var segmentRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// validPath reports whether p is /-separated segments of [A-Za-z0-9._-], none . or .., or empty when allowEmpty.
func validPath(p string, allowEmpty bool) bool {
	if p == "" {
		return allowEmpty
	}
	for _, s := range strings.Split(p, "/") {
		if !segmentRe.MatchString(s) || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// tagged reports whether the key and value pairs hold every pair of want.
func tagged(have map[string]string, want map[string]string) bool {
	for k, v := range want {
		if have[k] != v {
			return false
		}
	}
	return true
}

// AWS (plan 3.10).

const (
	awsRegion = "us-east-1"
	// awsCostReadRole is the cost-read role, named by the naming module (pc-<site>-<component>).
	awsCostReadRole = "pc-aws0-costread"
)

var (
	awsSessionNameRe = regexp.MustCompile(`^[A-Za-z0-9+=,.@_-]{2,64}$`)
	exportNameRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	bucketRe         = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionRe         = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
	dataFileRe       = regexp.MustCompile(`^[A-Za-z0-9._-]+\.csv\.gz$`)
	focus12Re        = regexp.MustCompile(`(?i)\bFROM\s+FOCUS_1_2_AWS\b`)
	focus10Re        = regexp.MustCompile(`(?i)\bFROM\s+FOCUS_1_0_AWS\b`)
)

// The AWS export's marking (plan 3.10 step 2) and its bucket's (step 4).
var (
	awsExportTags = map[string]string{"project": "polycloud", "stack": "aws0-account", "session": "persistent", "expires": "idle"}
	awsBucketTags = map[string]string{"project": "polycloud", "stack": "aws0-account"}
)

// The AWS sources.
const (
	SourceFocus12 = "focus-1.2"
	SourceFocus10 = "focus-1.0"
)

// awsCall runs one aws call: the subcommand words, then args, then --output json --no-cli-pager.
func awsCall(ctx context.Context, env Env, sub []string, args ...string) ([]byte, error) {
	argv := append(append(append([]string(nil), sub...), args...), "--output", "json", "--no-cli-pager")
	return cli.Call(ctx, env.Runner, "aws "+strings.Join(sub, " "), "aws", argv...)
}

// CheckAWSIdentity is plan 3.10 step 1: the caller must be the cost-read role in the pinned account.
func CheckAWSIdentity(ctx context.Context, env Env, acct contracts.AWSAccount) error {
	out, err := awsCall(ctx, env, []string{"sts", "get-caller-identity"})
	if err != nil {
		return err
	}
	var id struct {
		Account string
		Arn     string
	}
	const what = "aws sts get-caller-identity answer"
	if err := decode(out, &id, what); err != nil {
		return err
	}
	if id.Account != acct.AccountID {
		return failf("%s, field Account: not the account of %s", what, contracts.AWSAccountFile)
	}
	prefix := "arn:aws:sts::" + acct.AccountID + ":assumed-role/" + awsCostReadRole + "/"
	name, ok := strings.CutPrefix(id.Arn, prefix)
	if !ok || !awsSessionNameRe.MatchString(name) {
		return failf("%s, field Arn: not the cost-read role", what)
	}
	return nil
}

// awsExport is the export's definition, as get-export gives it (plan 3.10 step 3).
type awsExport struct {
	name, source, bucket, prefix, region string
}

// ReadAWS reads the AWS FOCUS export (plan 3.10) and emits its rows in the read range, from readStart to the run's
// time.
func ReadAWS(ctx context.Context, env Env, acct contracts.AWSAccount, readStart time.Time, emit func(*cost.Row) error) (Data, error) {
	if err := CheckAWSIdentity(ctx, env, acct); err != nil {
		return Data{}, err
	}
	arn, err := findAWSExport(ctx, env)
	if err != nil {
		return Data{}, err
	}
	exp, err := getAWSExport(ctx, env, acct, arn)
	if err != nil {
		return Data{}, err
	}
	if err := checkAWSBucket(ctx, env, acct, exp); err != nil {
		return Data{}, err
	}
	d := Data{Source: exp.source}
	for _, m := range months(readStart, env.Now) {
		asOf, files, found, err := awsManifest(ctx, env, acct, exp, m)
		if err != nil {
			return Data{}, err
		}
		if !found {
			continue
		}
		if !d.HasData || asOf.After(d.DataAsOf) {
			d.DataAsOf = asOf
		}
		d.HasData = true
		for i, key := range files {
			what := fmt.Sprintf("aws data file %d of %d, %s", i+1, len(files), m)
			path := filepath.Join(env.TmpDir, fmt.Sprintf("aws-data-%s-%d.csv.gz", m, i+1))
			if _, err := awsGetObject(ctx, env, acct, exp, key, path); err != nil {
				return Data{}, err
			}
			err := readCSV(path, true, cost.AWS, what, readStart, env.Now, emit)
			os.Remove(path)
			if err != nil {
				return Data{}, err
			}
		}
	}
	return d, nil
}

// findAWSExport is plan 3.10 step 2: exactly one export carries the lab's account tags.
func findAWSExport(ctx context.Context, env Env) (string, error) {
	out, err := awsCall(ctx, env, []string{"bcm-data-exports", "list-exports"}, "--region", awsRegion)
	if err != nil {
		return "", err
	}
	var list struct {
		Exports []struct{ ExportArn string }
	}
	if err := decode(out, &list, "aws bcm-data-exports list-exports answer"); err != nil {
		return "", err
	}
	var found []string
	for _, e := range list.Exports {
		out, err := awsCall(ctx, env, []string{"bcm-data-exports", "list-tags-for-resource"},
			"--resource-arn", e.ExportArn, "--region", awsRegion)
		if err != nil {
			return "", err
		}
		var tags struct {
			ResourceTags []struct{ Key, Value string }
		}
		if err := decode(out, &tags, "aws bcm-data-exports list-tags-for-resource answer"); err != nil {
			return "", err
		}
		have := map[string]string{}
		for _, t := range tags.ResourceTags {
			have[t.Key] = t.Value
		}
		if tagged(have, awsExportTags) {
			found = append(found, e.ExportArn)
		}
	}
	if len(found) != 1 {
		return "", failf("aws bcm-data-exports: %d exports carry the lab's account tags, want 1", len(found))
	}
	return found[0], nil
}

// getAWSExport is plan 3.10 step 3: the export's settings must be aws-account's.
func getAWSExport(ctx context.Context, env Env, acct contracts.AWSAccount, arn string) (awsExport, error) {
	out, err := awsCall(ctx, env, []string{"bcm-data-exports", "get-export"}, "--export-arn", arn, "--region", awsRegion)
	if err != nil {
		return awsExport{}, err
	}
	var ge struct {
		Export struct {
			Name      string
			DataQuery struct {
				QueryStatement      string
				TableConfigurations map[string]map[string]string
			}
			DestinationConfigurations struct {
				S3Destination struct {
					S3Bucket, S3BucketOwner, S3Prefix, S3Region string
					S3OutputConfigurations                      struct {
						OutputType, Format, Compression, Overwrite string
					}
				}
			}
		}
	}
	const what = "aws bcm-data-exports get-export answer"
	if err := decode(out, &ge, what); err != nil {
		return awsExport{}, err
	}
	e := ge.Export
	dest := e.DestinationConfigurations.S3Destination
	out3 := dest.S3OutputConfigurations
	const s3 = "Export.DestinationConfigurations.S3Destination."
	const conf = s3 + "S3OutputConfigurations."
	for _, c := range []struct{ field, got, want string }{
		{conf + "Format", out3.Format, "TEXT_OR_CSV"},
		{conf + "Compression", out3.Compression, "GZIP"},
		{conf + "OutputType", out3.OutputType, "CUSTOM"},
		{conf + "Overwrite", out3.Overwrite, "OVERWRITE_REPORT"},
	} {
		if c.got != c.want {
			return awsExport{}, failf("%s, field %s: not %s", what, c.field, c.want)
		}
	}
	x := awsExport{name: e.Name, bucket: dest.S3Bucket, prefix: dest.S3Prefix, region: dest.S3Region}
	q := e.DataQuery.QueryStatement
	switch {
	case focus12Re.MatchString(q):
		if e.DataQuery.TableConfigurations["FOCUS_1_2_AWS"]["TIME_GRANULARITY"] != "HOURLY" {
			return awsExport{}, failf("%s, field Export.DataQuery.TableConfigurations.FOCUS_1_2_AWS.TIME_GRANULARITY: not HOURLY", what)
		}
		x.source = SourceFocus12
	case focus10Re.MatchString(q):
		x.source = SourceFocus10
	default:
		return awsExport{}, failf("%s, field Export.DataQuery.QueryStatement: reads neither FOCUS_1_2_AWS nor FOCUS_1_0_AWS", what)
	}
	switch {
	case dest.S3BucketOwner != "" && dest.S3BucketOwner != acct.AccountID:
		return awsExport{}, failf("%s, field %sS3BucketOwner: not the account of %s", what, s3, contracts.AWSAccountFile)
	case !exportNameRe.MatchString(x.name):
		return awsExport{}, failf("%s, field Export.Name: not a valid export name", what)
	case !bucketRe.MatchString(x.bucket):
		return awsExport{}, failf("%s, field %sS3Bucket: not a valid bucket name", what, s3)
	case !regionRe.MatchString(x.region):
		return awsExport{}, failf("%s, field %sS3Region: not a valid region", what, s3)
	case !validPath(x.prefix, true):
		return awsExport{}, failf("%s, field %sS3Prefix: not a valid prefix", what, s3)
	}
	return x, nil
}

// checkAWSBucket is plan 3.10 step 4: the bucket carries the lab's account marking.
func checkAWSBucket(ctx context.Context, env Env, acct contracts.AWSAccount, exp awsExport) error {
	out, err := awsCall(ctx, env, []string{"s3api", "get-bucket-tagging"},
		"--bucket", exp.bucket, "--expected-bucket-owner", acct.AccountID, "--region", exp.region)
	if err != nil {
		return err
	}
	var t struct {
		TagSet []struct{ Key, Value string }
	}
	const what = "aws s3api get-bucket-tagging answer"
	if err := decode(out, &t, what); err != nil {
		return err
	}
	have := map[string]string{}
	for _, kv := range t.TagSet {
		have[kv.Key] = kv.Value
	}
	if !tagged(have, awsBucketTags) {
		return failf("%s, field TagSet: not the lab's account marking", what)
	}
	return nil
}

// base is the export's own path in the bucket: <prefix>/<name>, or <name> when the prefix is empty.
func (x awsExport) base() string {
	if x.prefix == "" {
		return x.name
	}
	return x.prefix + "/" + x.name
}

// awsGetObject downloads one object of the export's bucket to path, and returns its LastModified.
func awsGetObject(ctx context.Context, env Env, acct contracts.AWSAccount, exp awsExport, key, path string) (string, error) {
	out, err := awsCall(ctx, env, []string{"s3api", "get-object"}, "--bucket", exp.bucket, "--key", key,
		"--expected-bucket-owner", acct.AccountID, "--region", exp.region, path)
	if err != nil {
		return "", err
	}
	var o struct{ LastModified string }
	if err := decode(out, &o, "aws s3api get-object answer"); err != nil {
		return "", err
	}
	return o.LastModified, nil
}

// awsManifest is plan 3.10 steps 5 and 6 for one billing period: the manifest's LastModified and the keys of its
// data files, each checked to lie in the export's own data path. found is false when the month has no delivery yet.
func awsManifest(ctx context.Context, env Env, acct contracts.AWSAccount, exp awsExport, month string) (time.Time, []string, bool, error) {
	what := "aws manifest, " + month
	key := exp.base() + "/metadata/BILLING_PERIOD=" + month + "/" + exp.name + "-Manifest.json"
	path := filepath.Join(env.TmpDir, "aws-manifest-"+month+".json")
	lastModified, err := awsGetObject(ctx, env, acct, exp, key, path)
	if err != nil {
		var f *cli.Failure
		if errors.As(err, &f) && !f.Ended && f.StderrHas("(NoSuchKey)") {
			return time.Time{}, nil, false, nil
		}
		return time.Time{}, nil, false, err
	}
	asOf, ok := cost.ParseMetadataTime(lastModified)
	if !ok {
		return time.Time{}, nil, false, failf("aws s3api get-object answer for the %s, field LastModified: not a timestamp", what)
	}
	data, err := readFile(path, maxManifest, what)
	os.Remove(path)
	if err != nil {
		return time.Time{}, nil, false, err
	}
	var man struct {
		DataFiles []json.RawMessage `json:"dataFiles"`
	}
	if err := decode(data, &man, what); err != nil {
		return time.Time{}, nil, false, err
	}
	dataPrefix := "s3://" + exp.bucket + "/" + exp.base() + "/data/BILLING_PERIOD=" + month + "/"
	keys := make([]string, 0, len(man.DataFiles))
	for i, raw := range man.DataFiles {
		var uri string
		if json.Unmarshal(raw, &uri) != nil {
			return time.Time{}, nil, false, failf("%s, dataFiles entry %d of %d: not a string", what, i+1, len(man.DataFiles))
		}
		file, ok := strings.CutPrefix(uri, dataPrefix)
		if !ok || !dataFileRe.MatchString(file) {
			return time.Time{}, nil, false, failf("%s, dataFiles entry %d of %d: not a gzip CSV file in the export's data path",
				what, i+1, len(man.DataFiles))
		}
		keys = append(keys, strings.TrimPrefix(uri, "s3://"+exp.bucket+"/"))
	}
	return asOf, keys, true, nil
}
