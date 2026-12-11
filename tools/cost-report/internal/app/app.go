// Package app is the cost-report command (cost-report plan 3.3): its four subcommands, their flags and exit codes,
// and the clock. stdout gets one line per step and provider, stderr the step and a fixed message; both are public
// evidence, so neither ever holds a value read from a cloud or a file.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cloud"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/render"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// Deps are what the command takes from its surroundings, so tests can replace them.
type Deps struct {
	Runner   cli.Runner
	Now      func() time.Time
	TempRoot string // where the command's temporary directory goes; empty for the system's
}

// Main runs the command with the real CLIs and clock, and returns its exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	return Run(args, stdout, stderr, Deps{Runner: cli.NewExec(), Now: time.Now})
}

const usage = `usage:
  cost-report report        --repo <worktree> --record <session run.yaml> [--gcp-source auto|focus|standard]
  cost-report after-end     --repo <worktree> --record <session run.yaml> [--gcp-source auto|focus|standard]
  cost-report activate-tags --repo <worktree> --record <session run.yaml>
  cost-report export-check  --repo <worktree>`

// once is a string flag that may be given at most once.
type once struct {
	value string
	set   bool
}

func (o *once) String() string { return o.value }

func (o *once) Set(v string) error {
	if o.set {
		return errors.New("repeated")
	}
	o.value, o.set = v, true
	return nil
}

// options are the parsed flags.
type options struct {
	sub, repo, record, gcpSource string
}

// parse reads the subcommand and its flags. Any problem is a usage error.
func parse(args []string) (options, bool) {
	if len(args) == 0 {
		return options{}, false
	}
	o := options{sub: args[0], gcpSource: cloud.GCPAuto}
	fs := flag.NewFlagSet(o.sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var repo, record, gcpSource once
	fs.Var(&repo, "repo", "")
	switch o.sub {
	case "report", "after-end":
		fs.Var(&record, "record", "")
		fs.Var(&gcpSource, "gcp-source", "")
	case "activate-tags":
		fs.Var(&record, "record", "")
	case "export-check":
	default:
		return options{}, false
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || repo.value == "" {
		return options{}, false
	}
	if o.sub != "export-check" && record.value == "" {
		return options{}, false
	}
	if gcpSource.set {
		switch gcpSource.value {
		case cloud.GCPAuto, cloud.GCPFocus, cloud.GCPStandard:
		default:
			return options{}, false
		}
		o.gcpSource = gcpSource.value
	}
	o.repo, o.record = repo.value, record.value
	return o, true
}

// Run runs the command with deps.
func Run(args []string, stdout, stderr io.Writer, d Deps) int {
	o, ok := parse(args)
	if !ok {
		fmt.Fprintln(stderr, usage)
		return cost.ExitError
	}
	c := &command{opts: o, out: stdout, errOut: stderr, now: d.Now().UTC().Truncate(time.Second)}
	tmp, err := os.MkdirTemp(d.TempRoot, "cost-report-")
	if err != nil {
		c.fail("", "a temporary directory can't be created")
		return cost.ExitError
	}
	defer os.RemoveAll(tmp)
	c.env = cloud.Env{Runner: d.Runner, TmpDir: tmp, Now: c.now}
	switch o.sub {
	case "report", "after-end":
		return c.readAll()
	case "activate-tags":
		return c.activateTags()
	}
	return c.exportCheck()
}

// command is one run of a subcommand.
type command struct {
	opts        options
	out, errOut io.Writer
	now         time.Time
	env         cloud.Env
}

// line prints one stdout line.
func (c *command) line(s string) {
	fmt.Fprintln(c.out, s)
}

// fail prints one stderr message, naming the step and, where one applies, the provider.
func (c *command) fail(provider, msg string) {
	step := c.opts.sub
	if provider != "" {
		step += " " + provider
	}
	fmt.Fprintln(c.errOut, step+": "+msg)
}

// message gives an error's fixed text. Every error the command meets is one of the tool's own types, whose text is
// fixed; anything else prints as a fixed word, so a library's text never reaches an output.
func message(err error) string {
	var (
		ce *contracts.Error
		cl *cloud.Error
		cf *cli.Failure
		pe *source.ParseError
	)
	if errors.As(err, &ce) || errors.As(err, &cl) || errors.As(err, &cf) || errors.As(err, &pe) {
		return err.Error()
	}
	return "failed"
}

// providerRead is one provider's outcome in report and after-end.
type providerRead struct {
	provider string
	status   string
	detail   string // an error's fixed text
	data     cloud.Data
	agg      *cost.Aggregate
}

// readAll runs report or after-end: the shared inputs, then every provider of the record's clouds, each on its
// own, so one provider's error never hides another's result.
func (c *command) readAll() int {
	shared, err := contracts.LoadShared(c.opts.repo)
	if err != nil {
		c.fail("", message(err))
		return cost.ExitError
	}
	rec, err := contracts.ReadRecord(c.opts.record, shared.SessionID)
	if err != nil {
		c.fail("", message(err))
		return cost.ExitError
	}
	end, endSource := rec.End()
	window, windowSource := cost.SessionWindow(rec.StartedAt, end, endSource, c.now)
	fromExpires := endSource == contracts.EndFromExpiresAt
	var tags *cost.TagState
	if rec.HasCloud(cost.AWS) {
		tags = cloud.ReadTagState(filepath.Dir(c.opts.record))
	}
	var reads []providerRead
	for _, p := range cost.Providers {
		if !rec.HasCloud(p) {
			continue
		}
		margin, hasMargin := shared.Margins[p]
		agg := cost.NewAggregate(p, cost.NewAttributor(rec.ID, shared), window,
			cost.MakeCutoffs(end, fromExpires, margin, hasMargin, shared.MaxStalenessHours))
		pr := providerRead{provider: p, agg: agg, status: cost.StatusData}
		pr.data, err = c.readProvider(p, rec.StartedAt, agg.Add)
		switch {
		case err != nil:
			pr.status, pr.detail, pr.agg = cost.StatusError, message(err), nil
			c.fail(p, pr.detail)
		case !pr.data.HasData:
			pr.status, pr.agg = cost.StatusNoData, nil
		}
		reads = append(reads, pr)
	}
	if c.opts.sub == "after-end" {
		return c.afterEnd(rec, end, fromExpires, shared, reads, tags)
	}
	return c.report(rec, end, window, windowSource, shared, reads, tags)
}

// readProvider reads one provider's account contract and export.
func (c *command) readProvider(p string, readStart time.Time, emit func(*cost.Row) error) (cloud.Data, error) {
	ctx := context.Background()
	switch p {
	case cost.AWS:
		acct, err := contracts.ReadAWSAccount(c.opts.repo, contracts.AWSAccountFile)
		if err != nil {
			return cloud.Data{}, err
		}
		return cloud.ReadAWS(ctx, c.env, acct, readStart, emit)
	case cost.Azure:
		acct, err := contracts.ReadAzureAccount(c.opts.repo, contracts.AzureAccountFile)
		if err != nil {
			return cloud.Data{}, err
		}
		return cloud.ReadAzure(ctx, c.env, acct, readStart, emit)
	}
	acct, err := contracts.ReadGCPAccount(c.opts.repo, contracts.GCPAccountFile)
	if err != nil {
		return cloud.Data{}, err
	}
	return cloud.ReadGCP(ctx, c.env, acct, c.opts.gcpSource, readStart, emit)
}

// report writes cost.json and cost.md next to the record (plan 3.15). It exits 2 when a provider erred, after
// writing both files with that provider's status error.
func (c *command) report(rec *contracts.Record, end time.Time, w cost.Window, windowSource string,
	shared *contracts.Shared, reads []providerRead, tags *cost.TagState) int {
	line := "report: window " + cost.FormatTime(w.Start) + " to " + cost.FormatTime(w.End) + ", end from " + windowSource
	if !rec.HasEnded {
		line += ", no ended_at"
	}
	c.line(line)
	rctx := cost.ReportContext{RunTime: c.now, End: end, RecordSites: rec.Sites, Shared: shared}
	r := &render.Report{Session: rec.ID, Start: rec.StartedAt, End: w.End, Ended: rec.HasEnded, EndedAt: rec.EndedAt,
		ExpiresAt: rec.ExpiresAt, EndSource: windowSource, WrittenAt: c.now, PolicyCurrency: shared.Currency}
	errorsSeen := 0
	for _, pr := range reads {
		prefix := "report " + pr.provider + ": "
		switch pr.status {
		case cost.StatusError:
			errorsSeen++
			r.Providers = append(r.Providers, cost.Result{Provider: pr.provider, Status: cost.StatusError})
			c.line(prefix + "error, " + pr.detail)
			continue
		case cost.StatusNoData:
			r.Providers = append(r.Providers, cost.Result{Provider: pr.provider, Status: cost.StatusNoData})
			c.line(prefix + "no-data")
			continue
		}
		rd := cost.Read{Source: pr.data.Source, FallbackReason: pr.data.FallbackReason, DataAsOf: pr.data.DataAsOf}
		if pr.provider == cost.AWS {
			rd.Tags = tags
		}
		res := pr.agg.Result(rd, rctx)
		r.Providers = append(r.Providers, res)
		s := prefix + "data, " + cost.Label(res.Measured) + ", data as of " + cost.FormatTime(res.DataAsOf) +
			", source " + res.Source
		if res.FallbackReason != "" {
			s += ", fallback " + res.FallbackReason
		}
		if res.TagsReason != "" {
			s += ", " + res.TagsReason
		}
		c.line(s)
	}
	r.Totals = cost.ComputeTotals(r.Providers, shared.Currency)
	dir := filepath.Dir(c.opts.record)
	if err := writeBoth(dir, render.JSON(r), render.Markdown(r)); err != nil {
		c.fail("", message(err))
		return cost.ExitError
	}
	done := "report: wrote cost.json and cost.md"
	if errorsSeen > 0 {
		word := "provider errors"
		if errorsSeen == 1 {
			word = "provider error"
		}
		c.line(fmt.Sprintf("%s, %d %s", done, errorsSeen, word))
		return cost.ExitError
	}
	c.line(done)
	return cost.ExitPassed
}

// writeBoth writes cost.json and cost.md: both to temporary names in dir first, then each renamed over the old
// one. On any failure the temporary files are removed.
func writeBoth(dir string, jsonData, mdData []byte) error {
	files := []struct {
		name string
		data []byte
	}{{"cost.json", jsonData}, {"cost.md", mdData}}
	var tmps []string
	cleanup := func() {
		for _, t := range tmps {
			os.Remove(t)
		}
	}
	for _, f := range files {
		tmp, err := os.CreateTemp(dir, "."+f.name+"-*")
		if err != nil {
			cleanup()
			return &cloud.Error{Msg: f.name + ": can't be written"}
		}
		tmps = append(tmps, tmp.Name())
		_, werr := tmp.Write(f.data)
		cerr := tmp.Close()
		if werr == nil && cerr == nil {
			werr = os.Chmod(tmp.Name(), 0o644)
		}
		if werr != nil || cerr != nil {
			cleanup()
			return &cloud.Error{Msg: f.name + ": can't be written"}
		}
	}
	for i, f := range files {
		if err := os.Rename(tmps[i], filepath.Join(dir, f.name)); err != nil {
			cleanup()
			return &cloud.Error{Msg: f.name + ": can't be written"}
		}
	}
	return nil
}

// afterEnd runs the after-end check (plan 3.9) and prints its lines.
func (c *command) afterEnd(rec *contracts.Record, end time.Time, fromExpires bool, shared *contracts.Shared,
	reads []providerRead, tags *cost.TagState) int {
	closeFrom := rec.StartedAt
	if rec.HasEnded {
		closeFrom = rec.EndedAt
	}
	ctx := cost.AfterEndContext{RunTime: c.now, End: end, FromExpires: fromExpires, CloseFrom: closeFrom,
		IdleDays: shared.IdlePeriodDays}
	states := make([]cost.ProviderState, 0, len(reads))
	for _, pr := range reads {
		ps := cost.ProviderState{Provider: pr.provider, Status: pr.status, ErrorDetail: pr.detail}
		if pr.status == cost.StatusData {
			ps.DataAsOf, ps.Agg = pr.data.DataAsOf, pr.agg
		}
		if pr.provider == cost.AWS {
			ps.Tags = tags
		}
		states = append(states, ps)
	}
	d := cost.DecideAfterEnd(ctx, states)
	for _, l := range d.Lines {
		c.line(l)
	}
	return d.Exit
}

// activateTags runs activate-tags (plan 3.13), AWS only.
func (c *command) activateTags() int {
	shared, err := contracts.LoadShared(c.opts.repo)
	if err != nil {
		c.fail("", message(err))
		return cost.ExitError
	}
	acct, err := contracts.ReadAWSAccount(c.opts.repo, contracts.AWSAccountFile)
	if err != nil {
		c.fail(cost.AWS, message(err))
		return cost.ExitError
	}
	res := cloud.ActivateTags(context.Background(), c.env, acct, c.opts.record, shared)
	for _, l := range res.Lines {
		c.line(l)
	}
	for _, e := range res.Errors {
		fmt.Fprintln(c.errOut, e)
	}
	return res.Exit
}

// exportCheck runs export-check (plan 3.14), Google Cloud only.
func (c *command) exportCheck() int {
	acct, err := contracts.ReadGCPAccount(c.opts.repo, contracts.GCPAccountFile)
	if err != nil {
		c.fail(cost.GCP, message(err))
		return cost.ExitError
	}
	exit, line, err := cloud.ExportCheck(context.Background(), c.env, acct)
	if err != nil {
		msg := message(err)
		c.line("export-check gcp: error, " + msg)
		c.fail(cost.GCP, msg)
		return cost.ExitError
	}
	c.line(line)
	return exit
}
