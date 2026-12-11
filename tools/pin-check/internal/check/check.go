// Package check runs pin-check over a repository: it walks it, has each reader list the pins it finds and their form
// violations, then checks every occurrence for consistency, release facts and age, in that order, and the
// exceptions file (plan 3.3).
package check

import (
	"fmt"
	"path"
	"sort"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/actions"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/containerfile"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/exceptions"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/gomod"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/images"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pins"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/terraform"
)

// ExceptionsPath is the exceptions file, relative to the root.
const ExceptionsPath = "contracts/pin-exceptions.yaml"

// Counts are the ok line's counts: unique pins per kind, files for go-mod-files and modules for terraform-modules.
type Counts struct {
	Actions, Images, OSPackages, AptSnapshots, Tools, GoModFiles, GoModules, TerraformModules, Providers, Exceptions int
}

// String gives the counts as the ok line prints them.
func (c Counts) String() string {
	return fmt.Sprintf("actions %d, images %d, os-packages %d, apt-snapshots %d, tools %d, go-mod-files %d, go-modules %d, terraform-modules %d, providers %d, exceptions %d",
		c.Actions, c.Images, c.OSPackages, c.AptSnapshots, c.Tools, c.GoModFiles, c.GoModules, c.TerraformModules, c.Providers, c.Exceptions)
}

// Result is a run's findings and counts.
type Result struct {
	Report *report.Report
	Counts Counts
}

// Run checks the repository at root with the release facts of src, on the UTC date today (YYYY-MM-DD). An error
// means the root can't be read.
func Run(root string, src meta.Source, today string) (*Result, error) {
	root, err := scan.Root(root)
	if err != nil {
		return nil, err
	}
	files, finds, err := scan.Walk(root)
	if err != nil {
		return nil, err
	}
	rep := &report.Report{}
	for _, f := range finds {
		rep.Add(f)
	}
	var occs []pin.Occurrence
	collect := func(o []pin.Occurrence, f []report.Finding) {
		occs = append(occs, o...)
		for _, x := range f {
			rep.Add(x)
		}
	}
	// pins.yaml first: the Go and Terraform versions and the tools a bound dpkg -i installs come from it.
	var pinsFile *pins.File
	var tools []string
	sums := map[string]*scan.File{}
	for i, f := range files {
		if f.Is(scan.Pins) {
			var o []pin.Occurrence
			var fs []report.Finding
			pinsFile, o, fs = pins.Read(f, root)
			collect(o, fs)
			for _, t := range pinsFile.Tools {
				tools = append(tools, t.Name)
			}
		}
		if f.Is(scan.GoSum) {
			sums[path.Dir(f.Rel)] = &files[i]
		}
	}
	goVersion, haveGo := pinsFile.Version("go")
	tfVersion, haveTF := pinsFile.Version("terraform")
	build := containerfile.New(root, tools)
	goModFiles := 0

	var entries []exceptions.Entry
	var tfFiles []scan.File
	for _, f := range files {
		if f.Is(scan.BuildFile) {
			collect(build.Read(f))
		}
		if f.Is(scan.GoMod) {
			goModFiles++
			collect(gomod.Read(f, sums[path.Dir(f.Rel)], root, goVersion, haveGo))
		}
		if f.Is(scan.GoWork) {
			collect(nil, gomod.Work(f))
		}
		if f.Is(scan.Exceptions) {
			var fs []report.Finding
			entries, fs = exceptions.Read(f)
			collect(nil, fs)
		}
		if f.Is(scan.Workflow) || f.Is(scan.ActionFile) {
			collect(actions.Read(f, root))
			collect(images.ReadYAML(f, root))
		}
		if f.Is(scan.MakeFile) {
			collect(images.ReadMake(f))
		}
		if f.Is(scan.ImagesLock) {
			collect(images.ReadLock(f))
		}
		if f.Is(scan.TerraformFile) || f.Is(scan.TerraformJSON) || f.Is(scan.TerraformLock) {
			tfFiles = append(tfFiles, f)
		}
	}
	tfOccs, tfFinds, tfModules := terraform.Read(tfFiles, root, tfVersion, haveTF)
	collect(tfOccs, tfFinds)

	sort.SliceStable(occs, func(i, j int) bool {
		if occs[i].Path != occs[j].Path {
			return occs[i].Path < occs[j].Path
		}
		return occs[i].Line < occs[j].Line
	})
	counts := count(occs)
	counts.GoModFiles = goModFiles
	counts.TerraformModules = tfModules
	counts.Exceptions = len(entries)

	// Consistency, then release facts. alive marks the occurrences no check has failed yet.
	alive := make([]bool, len(occs))
	dates := make([]string, len(occs))
	first := map[string]int{}
	for i, o := range occs {
		alive[i] = true
		dates[i] = o.Date
		if o.Value == "" {
			continue
		}
		k := fmt.Sprint(o.Kind, " ", o.Pin)
		j, seen := first[k]
		if !seen {
			first[k] = i
			continue
		}
		if f := occs[j]; f.Value != o.Value {
			rep.Add(report.Finding{Path: o.Path, Line: o.Line, Rule: o.Rule, Pin: o.Pin,
				Detail: fmt.Sprintf("%s %q differs from %q at %s:%d", o.ValueName, o.Value, f.Value, f.Path, f.Line)})
			alive[i] = false
		}
	}
	for i, o := range occs {
		if !alive[i] || o.Facts == nil {
			continue
		}
		res := o.Facts(src)
		if res.Rule != "" {
			rep.Add(report.Finding{Path: o.Path, Line: o.Line, Rule: res.Rule, Pin: o.Pin, Detail: res.Detail})
			alive[i] = false
			continue
		}
		if res.Date != "" {
			dates[i] = res.Date
		}
	}

	// The exceptions, which need every pin's age.
	states := map[string]*exceptions.PinState{}
	for i, o := range occs {
		s := states[o.Pin]
		if s == nil {
			s = &exceptions.PinState{}
			states[o.Pin] = s
		}
		// A young date needs the exception, and so does a date no check could give because an earlier one failed.
		if o.Dated && !age.Old(dates[i], today) {
			s.Needed = true
		}
		if o.Ecosystem != "" {
			s.Packages = append(s.Packages, meta.Package{Ecosystem: o.Ecosystem, Name: o.Package})
		}
	}
	valid, efinds := exceptions.Check(ExceptionsPath, entries, states, src)
	for _, f := range efinds {
		rep.Add(f)
	}

	// Age, at each occurrence.
	for i, o := range occs {
		if !alive[i] || !o.Dated || age.Old(dates[i], today) {
			continue
		}
		if adv, ok := valid[o.Pin]; ok && age.Valid(dates[i]) {
			rep.Add(report.Finding{Path: o.Path, Line: o.Line, Rule: "age", Pin: o.Pin, Exception: true, Advisory: adv})
			continue
		}
		rep.Add(report.Finding{Path: o.Path, Line: o.Line, Rule: "age", Pin: o.Pin, Detail: age.Detail(dates[i], today)})
	}
	return &Result{Report: rep, Counts: counts}, nil
}

func count(occs []pin.Occurrence) Counts {
	unique := map[pin.Kind]map[string]bool{}
	for _, o := range occs {
		if unique[o.Kind] == nil {
			unique[o.Kind] = map[string]bool{}
		}
		unique[o.Kind][o.Pin] = true
	}
	return Counts{
		Actions:      len(unique[pin.Action]),
		Images:       len(unique[pin.Image]),
		OSPackages:   len(unique[pin.OSPackage]),
		AptSnapshots: len(unique[pin.AptSnapshot]),
		Tools:        len(unique[pin.Tool]),
		GoModules:    len(unique[pin.GoModule]),
		Providers:    len(unique[pin.Provider]),
	}
}
