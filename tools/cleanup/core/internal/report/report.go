// Package report prints the cleanup core's run report and writes leftover.json (docs/plans/cleanup-core.md 3.13 and
// 3.14). Actions logs of a public repository are public, so the report holds only fixed texts, cloud codes, types,
// regions, codes and self-removal step names that passed their schema patterns, lab names in the naming scheme's
// form, the idle clock as a TS, counts, hashes of IDs and durations. It never prints an ID, the name of anything that
// isn't lab-marked, attributes, marking pairs or text, adapter stderr, malformed message text, the GitHub API's
// answers or the value of a malformed variable or flag.
package report

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
)

// Hash is `h:` and the first 12 hexadecimal characters of SHA-256 over the cloud, LF and the ID.
func Hash(cloud, id string) string {
	sum := sha256.Sum256([]byte(cloud + "\n" + id))
	return "h:" + hex.EncodeToString(sum[:])[:12]
}

// printableRe is the naming scheme's form, the only names printed: a controller may name a lab resource after its
// address, and the report prints no addresses.
var printableRe = regexp.MustCompile(`^pc[-a-z0-9]{0,126}[a-z0-9]$`)

// PrintableName reports whether a lab-marked record's name may be printed.
func PrintableName(name string) bool { return printableRe.MatchString(name) }

// Label is a lab-marked record's label: `<name> site <site> expires <expires>`, with `name withheld <hash>` in place
// of a name outside the scheme's form.
func Label(cloud string, r adapter.Record, m marking.Marking) string {
	name := r.Name
	if !PrintableName(name) {
		name = "name withheld " + Hash(cloud, r.ID)
	}
	return name + " site " + m.Site + " expires " + m.Expires
}

// Who is how a deletion line names a record: its lab label when lab-marked, else its hash.
func Who(cloud string, r adapter.Record, res classify.Result) string {
	if res.Marked {
		return Label(cloud, r, res.Marking)
	}
	return Hash(cloud, r.ID)
}

// The reasons a run fails, the rows of 3.13, in their order.
const (
	RowCloudList    = 1  // cloud list malformed; no adapter <c>
	RowContract     = 2  // contract invalid <c>
	RowInventory    = 3  // inventory failed <c>
	RowTeardown     = 4  // teardown missed <c>
	RowDeletion     = 5  // deletion failed <c>
	RowDeletionOff  = 6  // deletion off <c>
	RowClockBad     = 7  // idle clock malformed
	RowSelfRemoval  = 8  // self-removal failed <c>
	RowWarning      = 9  // idle wipe due at <due>: ...
	RowRefusal      = 10 // listed refusal <c>
	RowFailTest     = 11 // failure test
	RowDeadline     = 12 // deadline reached
	RowOverdue      = 13 // wipe overdue <c>
	RowClockMissing = 14 // idle clock missing: wiping
)

// Reason is one reason a run failed: its row, the cloud for the rows that name one (none for row 1's malformed
// list), and the due time for row 9.
type Reason struct {
	Row   int
	Cloud string
	Due   string
}

// Phrase is a reason's phrase in the result line.
func Phrase(r Reason) string {
	switch r.Row {
	case RowCloudList:
		if r.Cloud == "" {
			return "cloud list malformed"
		}
		return "no adapter " + r.Cloud
	case RowContract:
		return "contract invalid " + r.Cloud
	case RowInventory:
		return "inventory failed " + r.Cloud
	case RowTeardown:
		return "teardown missed " + r.Cloud
	case RowDeletion:
		return "deletion failed " + r.Cloud
	case RowDeletionOff:
		return "deletion off " + r.Cloud
	case RowClockBad:
		return "idle clock malformed"
	case RowSelfRemoval:
		return "self-removal failed " + r.Cloud
	case RowWarning:
		return "idle wipe due at " + r.Due + ": start a session or run make create-all before then"
	case RowRefusal:
		return "listed refusal " + r.Cloud
	case RowFailTest:
		return "failure test"
	case RowDeadline:
		return "deadline reached"
	case RowOverdue:
		return "wipe overdue " + r.Cloud
	case RowClockMissing:
		return "idle clock missing: wiping"
	}
	return "unknown reason"
}

// ResultLine is `cleanup: result success`, or `cleanup: result failure: ` and every reason's phrase, once, joined by
// `; `, in row order and, within a row, in sorted cloud order.
func ResultLine(reasons []Reason) string {
	if len(reasons) == 0 {
		return "cleanup: result success"
	}
	sorted := append([]Reason(nil), reasons...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Row != sorted[j].Row {
			return sorted[i].Row < sorted[j].Row
		}
		return sorted[i].Cloud < sorted[j].Cloud
	})
	var phrases []string
	seen := map[string]bool{}
	for _, r := range sorted {
		if p := Phrase(r); !seen[p] {
			seen[p] = true
			phrases = append(phrases, p)
		}
	}
	return "cleanup: result failure: " + strings.Join(phrases, "; ")
}

// Count is the number of records of one class, type and region.
type Count struct {
	Class  string `json:"class"`
	Type   string `json:"type"`
	Region string `json:"region"`
	Count  int    `json:"count"`
}

type countKey struct {
	class       classify.Class
	typ, region string
}

// Counts counts records per class, type and region.
type Counts map[countKey]int

// Add counts one record.
func (c Counts) Add(class classify.Class, typ, region string) {
	c[countKey{class, typ, region}]++
}

// Sorted returns the counts by class order (rows 6 to 8 together as unmarked-billable), type and region.
func (c Counts) Sorted() []Count {
	merged := map[countKey]int{}
	for k, n := range c {
		if k.class > classify.UnmarkedBillable {
			k.class = classify.UnmarkedBillable
		}
		merged[k] += n
	}
	keys := make([]countKey, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.class != b.class {
			return a.class < b.class
		}
		if a.typ != b.typ {
			return a.typ < b.typ
		}
		return a.region < b.region
	})
	out := make([]Count, len(keys))
	for i, k := range keys {
		out[i] = Count{Class: k.class.Name(), Type: k.typ, Region: k.region, Count: merged[k]}
	}
	return out
}

// Header is the report's first line: the command, the time, the idle clock and due time where the command has them,
// and the mode.
type Header struct {
	Command string
	At      time.Time
	Clock   string // a TS, missing or malformed; empty for commands without an idle clock
	Due     string // a TS, or empty
	Mode    string
}

// Writer prints report lines. Write errors are ignored: the exit code carries the result.
type Writer struct{ w io.Writer }

// New returns a writer to w, stdout.
func New(w io.Writer) *Writer { return &Writer{w} }

func (w *Writer) line(format string, args ...any) {
	fmt.Fprintf(w.w, format+"\n", args...)
}

// Header prints the header line.
func (w *Writer) Header(h Header) {
	s := "cleanup " + h.Command + " at " + h.At.UTC().Format(adapter.TimeLayout)
	if h.Clock != "" {
		s += ", idle clock " + h.Clock
	}
	if h.Due != "" {
		s += ", due " + h.Due
	}
	w.line("%s, mode %s", s, h.Mode)
}

// NoAdapter prints that a listed cloud has no adapter.
func (w *Writer) NoAdapter(cloud string) {
	w.line("cloud %s: no adapter cleanup-%s next to the core", cloud, cloud)
}

// ContractInvalid prints that a cloud's contract is missing or invalid, with its problems: they come from a committed
// file, and hold only what the contracts package lets them hold.
func (w *Writer) ContractInvalid(cloud string, problems []string) {
	w.line("cloud %s: contract invalid", cloud)
	for _, p := range problems {
		w.line("%s", p)
	}
}

// Mode prints a cloud's mode line.
func (w *Writer) Mode(cloud, mode string, deletion, dryRun bool) {
	s := fmt.Sprintf("cloud %s: mode %s, deletion %s", cloud, mode, onOff(deletion))
	if dryRun {
		s += ", dry run"
	}
	w.line("%s", s)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// Inventory prints an inventory's state and record count.
func (w *Writer) Inventory(inv adapter.Inventory) {
	if inv.Outcome == adapter.OK {
		w.line("inventory complete, %d records", len(inv.Records))
		return
	}
	w.line("inventory failed: %s", inv.Reason)
}

// Call prints an adapter call, after the count of the stderr lines it wrote, if any: `call <kind>[ <mode>][ step
// <n>] <outcome> <seconds>s`. Step 0 prints no step.
func (w *Writer) Call(kind, mode string, step int, c adapter.Call, d time.Duration) {
	if c.StderrLines > 0 {
		w.line("adapter wrote %d stderr lines, not shown", c.StderrLines)
	}
	s := "call " + kind
	if mode != "" {
		s += " " + mode
	}
	if step > 0 {
		s += fmt.Sprintf(" step %d", step)
	}
	w.line("%s %s %.1fs", s, c.Outcome, d.Seconds())
}

// GitHubCall prints a call of the first-of-day check: `call github <run|runs> <ok|failed|skipped: deadline>
// <seconds>s`. Nothing of the answer is printed.
func (w *Writer) GitHubCall(what, outcome string, d time.Duration) {
	w.line("call github %s %s %.1fs", what, outcome, d.Seconds())
}

// Empty prints whether a cloud is empty after a wipe run's steps: `empty`, or `not empty: <n> objects at step <s>`,
// n being what the run's inventory found that keeps it from being empty and s the lowest step among them.
func (w *Writer) Empty(n, step int) {
	if n == 0 {
		w.line("empty")
		return
	}
	w.line("not empty: %d objects at step %d", n, step)
}

// SelfRemovalStep prints one self-removal step by name, with ok or its error code: `self-removal step <name>
// <ok|code>`. The name passed TOKEN and the code CODE.
func (w *Writer) SelfRemovalStep(name, outcome, code string) {
	if outcome != "ok" {
		outcome = code
	}
	w.line("self-removal step %s %s", name, outcome)
}

// Delete prints one deletion: `delete step <n> <type> <region> <who> <outcome>[ <code>]`.
func (w *Writer) Delete(step int, r adapter.Record, who, outcome, code string) {
	s := fmt.Sprintf("delete step %d %s %s %s %s", step, r.Type, r.Region, who, outcome)
	if code != "" {
		s += " " + code
	}
	w.line("%s", s)
}

// WouldDelete prints a deletion that deletion off or a dry run held back.
func (w *Writer) WouldDelete(step int, r adapter.Record, who string) {
	w.line("would delete step %d %s %s %s", step, r.Type, r.Region, who)
}

// Kept prints a class 1 or reported unmarked billable record: `kept <what> <type> <region> <hash>`.
func (w *Writer) Kept(what string, cloud string, r adapter.Record) {
	w.line("kept %s %s %s %s", what, r.Type, r.Region, Hash(cloud, r.ID))
}

// Counts prints the counts.
func (w *Writer) Counts(c Counts) {
	for _, n := range c.Sorted() {
		w.line("count %s %s %s %d", n.Class, n.Type, n.Region, n.Count)
	}
}

// Text prints a line of fixed text built by the caller from the parts this package allows.
func (w *Writer) Text(s string) { w.line("%s", s) }

// Result prints the result line, last.
func (w *Writer) Result(reasons []Reason) { w.line("%s", ResultLine(reasons)) }

// LeftoverLab prints a lab-marked leftover: `leftover <type> <region> <lab label>`.
func (w *Writer) LeftoverLab(cloud string, r adapter.Record, m marking.Marking) {
	w.line("leftover %s %s %s", r.Type, r.Region, Label(cloud, r, m))
}

// LeftoverUnmarked prints an unmarked billable leftover of leftover --session: `leftover unmarked-billable <type>
// <region> <hash>`.
func (w *Writer) LeftoverUnmarked(cloud string, r adapter.Record) {
	w.line("leftover unmarked-billable %s %s %s", r.Type, r.Region, Hash(cloud, r.ID))
}

// ReportedUnmarked prints an unmarked record leftover --all reports and never fails on: `unmarked <billable|not
// billable> <type> <region> <hash>`.
func (w *Writer) ReportedUnmarked(cloud string, r adapter.Record, billable bool) {
	b := "not billable"
	if billable {
		b = "billable"
	}
	w.line("unmarked %s %s %s %s", b, r.Type, r.Region, Hash(cloud, r.ID))
}

// StackObject prints a lab-marked record that carries the stack: `stack object <type> <region> <lab label>`.
func (w *Writer) StackObject(cloud string, r adapter.Record, m marking.Marking) {
	w.line("stack object %s %s %s", r.Type, r.Region, Label(cloud, r, m))
}
