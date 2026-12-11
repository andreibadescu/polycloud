// Package plancheck checks Terraform plan JSON in the deploy container, and the contracts and stacks it relies on, so
// a plan that breaks the lab's naming, tagging, expiry, class, provider or network rules never reaches apply; and,
// before every init and plan, the lock and configuration files under infra/ (docs/plans/plan-check.md).
package plancheck

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const usageLine = "usage: plan-check -repo <dir> -examples | plan-check -repo <dir> -preinit | " +
	"plan-check -repo <dir> -stack <provider>/<stack> -site <site> -run <run.yaml> <plan.json>"

// errUsage prints the usage line.
var errUsage = errors.New(usageLine)

// stackArg is -stack's form: stack.schema.json's depends_on form, so no .. or / can reach the path (3.3).
var stackArg = regexp.MustCompile(`^(aws|azure|gcp|github|baremetal|macbook)/[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// Run is the command. It returns 0 when nothing is found, 1 with findings, and 2 on a usage or input error, which
// prints exactly one line on stderr and nothing on stdout (3.10). A panic prints only "plan-check: internal error",
// so no value reaches a panic message. It reads no environment variable.
func Run(args []string, stdout, stderr io.Writer) (code int) {
	defer func() {
		if recover() != nil {
			fmt.Fprintln(stderr, "plan-check: internal error")
			code = 2
		}
	}()
	var out bytes.Buffer
	code, err := run(args, &out)
	if err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintln(stderr, usageLine)
		} else {
			fmt.Fprintln(stderr, "plan-check: "+err.Error())
		}
		return 2
	}
	// Written only once everything has run, so an error or a panic leaves stdout empty.
	if _, err := stdout.Write(out.Bytes()); err != nil {
		return 2
	}
	return code
}

func run(args []string, out *bytes.Buffer) (int, error) {
	fs := flag.NewFlagSet("plan-check", flag.ContinueOnError)
	// Go's own messages repeat an unknown flag's name, so they go nowhere and only the usage line is printed.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	repo := fs.String("repo", "", "")
	examples := fs.Bool("examples", false, "")
	preinit := fs.Bool("preinit", false, "")
	stack := fs.String("stack", "", "")
	site := fs.String("site", "", "")
	runRecord := fs.String("run", "", "")
	if err := fs.Parse(args); err != nil {
		return 2, errUsage
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if info, err := os.Stat(*repo); *repo == "" || err != nil || !info.IsDir() {
		return 2, errUsage
	}
	checkMode := set["stack"] || set["site"] || set["run"] || fs.NArg() > 0
	// -examples and -preinit each take none of check mode's flags, not each other, and no argument (3.3).
	if *examples || *preinit {
		if checkMode || *examples && *preinit {
			return 2, errUsage
		}
		if *preinit {
			return runPreinit(*repo, out)
		}
		return runExamples(*repo, out)
	}
	if !set["stack"] || !set["site"] || !set["run"] || *runRecord == "" || fs.NArg() != 1 ||
		!stackArg.MatchString(*stack) {
		return 2, errUsage
	}
	c, err := loadContracts(*repo)
	if err != nil {
		return 2, err
	}
	if !c.stackArgOK(*stack) || !c.siteArgOK(*site) {
		return 2, errUsage
	}
	return runCheck(*repo, *stack, *site, *runRecord, fs.Arg(0), c, out)
}

// stackArgOK reports a -stack, already matching stackArg, whose stack part is at most limits.stack long (3.3).
func (c *contracts) stackArgOK(stack string) bool {
	_, name, _ := strings.Cut(stack, "/")
	return len(name) <= c.rules.Limits.Stack
}

// siteArgOK reports a -site that is a site code in contracts/sites.yaml (3.3).
func (c *contracts) siteArgOK(site string) bool {
	_, ok := c.sites.ByCode[site]
	return ok
}

// runExamples is -examples: every entry of contracts/tag-examples.yaml must agree with its probe (3.6, 3.10).
func runExamples(repo string, out *bytes.Buffer) (int, error) {
	c, err := loadContracts(repo)
	if err != nil {
		return 2, err
	}
	ex, err := loadTagExamples(repo)
	if err != nil {
		return 2, err
	}
	counts, disagree := c.probes().examples(ex)
	if len(disagree) > 0 {
		for _, d := range disagree {
			fmt.Fprintf(out, "plan-check: %s: %s disagrees\n", pathTagExamples, d)
		}
		fmt.Fprintf(out, "plan-check: %s: failed, findings: %d\n", pathTagExamples, len(disagree))
		return 1, nil
	}
	parts := make([]string, len(exampleSections))
	for i, s := range exampleSections {
		parts[i] = fmt.Sprintf("%s %d valid and %d invalid", s, counts[i][0], counts[i][1])
	}
	fmt.Fprintf(out, "plan-check: %s: ok, %s\n", pathTagExamples, strings.Join(parts, ", "))
	return 0, nil
}
