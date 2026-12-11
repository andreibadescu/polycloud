package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
)

// TestResultLine: each row's exact phrase of 3.13, in row order, clouds sorted within a row, each phrase once.
func TestResultLine(t *testing.T) {
	if got := ResultLine(nil); got != "cleanup: result success" {
		t.Errorf("success line %q", got)
	}
	reasons := []Reason{
		{Row: RowClockMissing},
		{Row: RowOverdue, Cloud: "fakeb"},
		{Row: RowOverdue, Cloud: "fakea"},
		{Row: RowDeadline},
		{Row: RowFailTest},
		{Row: RowRefusal, Cloud: "fakea"},
		{Row: RowWarning, Due: "2026-12-22T10:00:00Z"},
		{Row: RowSelfRemoval, Cloud: "fakeb"},
		{Row: RowSelfRemoval, Cloud: "fakea"},
		{Row: RowClockBad},
		{Row: RowDeletionOff, Cloud: "fakea"},
		{Row: RowDeletion, Cloud: "fakeb"},
		{Row: RowDeletion, Cloud: "fakeb"},
		{Row: RowTeardown, Cloud: "fakea"},
		{Row: RowInventory, Cloud: "fakeb"},
		{Row: RowContract, Cloud: "fakea"},
		{Row: RowCloudList, Cloud: "fakec"},
		{Row: RowCloudList, Cloud: "fakea"},
		{Row: RowCloudList},
	}
	want := "cleanup: result failure: cloud list malformed; no adapter fakea; no adapter fakec; contract invalid fakea; " +
		"inventory failed fakeb; teardown missed fakea; deletion failed fakeb; deletion off fakea; " +
		"idle clock malformed; self-removal failed fakea; self-removal failed fakeb; " +
		"idle wipe due at 2026-12-22T10:00:00Z: start a session or run make create-all before then; " +
		"listed refusal fakea; failure test; deadline reached; wipe overdue fakea; wipe overdue fakeb; " +
		"idle clock missing: wiping"
	if got := ResultLine(reasons); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestLabNames: a lab-marked record's name is printed only in the naming scheme's form, and withheld with its hash
// otherwise.
func TestLabNames(t *testing.T) {
	for name, printable := range map[string]bool{
		"pc-aws1-vm-01":                  true,
		"pc-aws0-account-gross":          true,
		"pc":                             false,
		"pc-":                            false,
		"pc-aws1-vm-":                    false,
		"ip-10-32-7-9":                   false,
		"ip-10-32-7-9.ec2.local":         false,
		"pc-aws1-VM":                     false,
		"pc-aws1 vm":                     false,
		"pc-aws1-vm\n":                   false,
		"pc-" + strings.Repeat("a", 126): true,
		"pc-" + strings.Repeat("a", 127): false,
		"":                               false,
	} {
		if got := PrintableName(name); got != printable {
			t.Errorf("PrintableName(%q) = %v, want %v", name, got, printable)
		}
	}
	m := marking.Marking{Site: "aws1", Expires: "utc-20261215-2300"}
	r := adapter.Record{ID: "arn:aws:ec2:us-east-1:123456789012:instance/i-1", Name: "pc-aws1-vm-01"}
	if got := Label("aws", r, m); got != "pc-aws1-vm-01 site aws1 expires utc-20261215-2300" {
		t.Errorf("label %q", got)
	}
	r.Name = "ip-10-32-7-9.ec2.internal"
	if got, want := Label("aws", r, m), "name withheld "+Hash("aws", r.ID)+" site aws1 expires utc-20261215-2300"; got != want {
		t.Errorf("label %q, want %q", got, want)
	}
}

func TestHash(t *testing.T) {
	sum := sha256.Sum256([]byte("aws\narn:x"))
	want := "h:" + hex.EncodeToString(sum[:])[:12]
	if got := Hash("aws", "arn:x"); got != want || len(got) != 14 {
		t.Errorf("Hash = %q, want %q", got, want)
	}
	if Hash("aws", "a") == Hash("azure", "a") {
		t.Error("the hash doesn't depend on the cloud")
	}
}

func TestCounts(t *testing.T) {
	c := Counts{}
	c.Add(classify.WithinGrace, "fake:disk", "global")
	c.Add(classify.UnmarkedBillable, "fake:disk", "global")
	c.Add(classify.Excluded, "fake:role", "global")
	c.Add(classify.Expired, "fake:vm", "us-east-1")
	c.Add(classify.Expired, "fake:vm", "eu-west-1")
	var out bytes.Buffer
	New(&out).Counts(c)
	want := "count excluded fake:role global 1\ncount expired fake:vm eu-west-1 1\ncount expired fake:vm us-east-1 1\n" +
		"count unmarked-billable fake:disk global 2\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

func TestLines(t *testing.T) {
	var out bytes.Buffer
	w := New(&out)
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	w.Header(Header{Command: "run", At: at, Mode: "hourly"})
	w.Header(Header{Command: "run", At: at, Clock: "missing", Due: "2026-12-22T12:00:00Z", Mode: "wipe"})
	w.Mode("fakea", "hourly", false, true)
	w.Call("delete", "wipe", 3, adapter.Call{Outcome: "failed", StderrLines: 2}, 1500*time.Millisecond)
	w.Call("self-remove", "", 0, adapter.Call{Outcome: "ok"}, 0)
	w.Call("inventory", "full", 0, adapter.Call{Outcome: "skipped: deadline"}, 0)
	w.GitHubCall("runs", "skipped: deadline", 0)
	w.GitHubCall("run", "ok", 300*time.Millisecond)
	w.Empty(0, 0)
	w.Empty(3, 2)
	w.SelfRemovalStep("remove-trust", "ok", "")
	w.SelfRemovalStep("remove-identity", "error", "FakeFailure")
	want := "cleanup run at 2026-12-15T12:00:00Z, mode hourly\n" +
		"cleanup run at 2026-12-15T12:00:00Z, idle clock missing, due 2026-12-22T12:00:00Z, mode wipe\n" +
		"cloud fakea: mode hourly, deletion off, dry run\n" +
		"adapter wrote 2 stderr lines, not shown\n" +
		"call delete wipe step 3 failed 1.5s\n" +
		"call self-remove ok 0.0s\n" +
		"call inventory full skipped: deadline 0.0s\n" +
		"call github runs skipped: deadline 0.0s\n" +
		"call github run ok 0.3s\n" +
		"empty\n" +
		"not empty: 3 objects at step 2\n" +
		"self-removal step remove-trust ok\n" +
		"self-removal step remove-identity FakeFailure\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

func TestWriteLeftover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "leftover.json")
	name := "pc-aws1-vm-01"
	l := Leftover{Version: 1, Kind: "leftover", All: true, CheckedAt: "2026-12-15T12:00:00Z", Result: "leftovers",
		Clouds: []LeftoverCloud{{Provider: "fakea", Inventory: "complete",
			Lab:      []LabObject{{Type: "fake:vm", Region: "global", Name: &name, Hash: "h:0", Site: "aws1", Session: "persistent", Expires: "idle"}},
			Unmarked: []Unmarked{}, Counts: []Count{}}}}
	if err := WriteLeftover(path, l); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if _, ok := back["session"]; ok || back["all"] != true || back["result"] != "leftovers" {
		t.Errorf("leftover.json %s", data)
	}
	entries, _ := os.ReadDir(dir)
	if info, _ := os.Stat(path); len(entries) != 1 || info.Mode().Perm() != 0o644 {
		t.Errorf("%d entries, mode %v", len(entries), info.Mode())
	}
	if err := WriteLeftover(filepath.Join(dir, "missing", "leftover.json"), l); err == nil {
		t.Error("no error for a missing directory")
	}
}
