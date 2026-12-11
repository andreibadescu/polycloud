package contracts

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// repo is the worktree's root, seen from this package's directory.
const repo = "../../../../"

var sessionIDRe = regexp.MustCompile(`^s-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$`)

func TestRealContracts(t *testing.T) {
	s, err := LoadShared(repo)
	if err != nil {
		t.Fatalf("LoadShared: %v", err)
	}
	if got := strings.Join(s.Sites[AWS], ","); got != "aws0,aws1,aws2" {
		t.Errorf("active aws sites %q", got)
	}
	if got := strings.Join(s.Sites[Azure], ","); got != "az0,az1,az2" {
		t.Errorf("active azure sites %q", got)
	}
	if got := strings.Join(s.Sites[GCP], ","); got != "gcp0,gcp1,gcp2" {
		t.Errorf("active gcp sites %q", got)
	}
	if !s.ActiveSite(AWS, "aws1") || s.ActiveSite(AWS, "gcp1") || s.ActiveSite(AWS, "aws3") {
		t.Error("ActiveSite")
	}
	if s.SiteProvider["az4"] != Azure || s.SiteProvider["bm1"] != "" {
		t.Errorf("SiteProvider az4 %q bm1 %q", s.SiteProvider["az4"], s.SiteProvider["bm1"])
	}
	if got := strings.Join(s.Tenants, ","); got != "platform,shop,stream,social,bank" {
		t.Errorf("tenants %q", got)
	}
	if !s.Tenant("shop") || s.Tenant("marketing") {
		t.Error("Tenant")
	}
	// cost-policy.yaml holds booleans (aws_include_credit) and rules.yaml too (global: true); both still read.
	if s.Currency != "USD" || s.MaxStalenessHours != 3 || s.IdlePeriodDays != 7 {
		t.Errorf("cost policy: currency %q staleness %d idle %d", s.Currency, s.MaxStalenessHours, s.IdlePeriodDays)
	}
	if len(s.Margins) != 2 || s.Margins[AWS] != 2 || s.Margins[GCP] != 2 {
		t.Errorf("margins %v", s.Margins)
	}
	if _, ok := s.Margins[Azure]; ok {
		t.Error("an Azure margin, but the policy has none")
	}
	if !s.SessionID.MatchString("s-20261215-01") || s.SessionID.MatchString("persistent") {
		t.Error("patterns.session_id")
	}

	t.Run("accounts", func(t *testing.T) {
		dir := "contracts/examples/accounts/"
		aws, err := ReadAWSAccount(repo, dir+"aws-filled.yaml")
		if err != nil || aws.AccountID != "123456789012" {
			t.Errorf("aws-filled: %+v %v", aws, err)
		}
		az, err := ReadAzureAccount(repo, dir+"azure-filled.yaml")
		if err != nil || az.TenantID != "11111111-1111-1111-1111-111111111111" ||
			az.SubscriptionID != "22222222-2222-2222-2222-222222222222" {
			t.Errorf("azure-filled: %+v %v", az, err)
		}
		gcp, err := ReadGCPAccount(repo, dir+"gcp-filled.yaml")
		if err != nil || gcp.BillingAccountID != "012345-567890-ABCDEF" {
			t.Errorf("gcp-filled: %+v %v", gcp, err)
		}
		// The examples before sign-up are empty, which is refused whenever the cloud is used.
		empty := []struct {
			read  func() error
			field string
		}{
			{func() error { _, err := ReadAWSAccount(repo, dir+"aws.yaml"); return err }, "account_id"},
			{func() error { _, err := ReadAzureAccount(repo, dir+"azure.yaml"); return err }, "tenant_id"},
			{func() error { _, err := ReadGCPAccount(repo, dir+"gcp.yaml"); return err }, "billing_account_id"},
		}
		for _, c := range empty {
			var e *Error
			if err := c.read(); !errors.As(err, &e) || e.Field != c.field || e.Problem != "empty" || e.Line != 5 {
				t.Errorf("empty example: got %v, want field %s empty on line 5", err, c.field)
			}
		}
	})

	t.Run("runs", func(t *testing.T) {
		dir := filepath.Join(repo, "contracts/examples/runs")
		rec, err := ReadRecord(filepath.Join(dir, "session.yaml"), s.SessionID)
		if err != nil {
			t.Fatalf("session.yaml: %v", err)
		}
		end, source := rec.End()
		if rec.ID != "s-20261215-01" || !rec.HasEnded || source != EndFromEndedAt ||
			!end.Equal(time.Date(2026, 12, 15, 22, 41, 7, 0, time.UTC)) ||
			!rec.ExpiresAt.Equal(time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)) ||
			strings.Join(rec.Clouds, ",") != "aws,gcp" || strings.Join(rec.Sites, ",") != "aws1,gcp1" {
			t.Errorf("session.yaml read as %+v", rec)
		}
		// Every example reads as a session record or is refused on its kind or ID, never on its form.
		matches, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
		if err != nil || len(matches) == 0 {
			t.Fatalf("glob: %v, %d matches", err, len(matches))
		}
		for _, m := range matches {
			_, err := ReadRecord(m, s.SessionID)
			var e *Error
			if err != nil && (!errors.As(err, &e) || (e.Field != "kind" && e.Field != "id")) {
				t.Errorf("%s: got %v, want a record or a refusal on kind or id", filepath.Base(m), err)
			}
		}
		_, err = ReadRecord(filepath.Join(dir, "close.yaml"), regexp.MustCompile(`^[rs]-`))
		var e *Error
		if !errors.As(err, &e) || e.Field != "kind" || e.Line != 5 {
			t.Errorf("close.yaml with an ID allowed: got %v, want field kind on line 5", err)
		}
	})

	t.Run("fixture record", func(t *testing.T) {
		rec, err := ReadRecord("../../testdata/records/s-20261215-01/run.yaml", s.SessionID)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(rec.Clouds, ",") != "aws,azure,gcp" || strings.Join(rec.Sites, ",") != "aws1,aws2,az1,gcp1" ||
			!rec.StartedAt.Equal(time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)) {
			t.Errorf("fixture read as %+v", rec)
		}
	})
}

// copyShared copies the four shared contracts into a temporary repository, changing one with edit.
func copyShared(t *testing.T, file string, edit func(string) string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{SitesFile, TenantsFile, CostPolicyFile, RulesFile} {
		data, err := os.ReadFile(filepath.Join(repo, f))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if f == file {
			changed := edit(text)
			if changed == text {
				t.Fatalf("the edit didn't change %s", f)
			}
			text = changed
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func lineOf(t *testing.T, file, text string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, file))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, text) {
			return i + 1
		}
	}
	t.Fatalf("%s has no line %q", file, text)
	return 0
}

func TestSharedRefused(t *testing.T) {
	replace := func(old, new string) func(string) string {
		return func(s string) string { return strings.Replace(s, old, new, 1) }
	}
	cases := []struct {
		name, file, old, new string
		line                 int // 0: the line of old
		field, problem       string
	}{
		{"currency a boolean", CostPolicyFile, "currency: USD", "currency: true", 0, "currency", "a boolean, not a string"},
		{"currency not a code", CostPolicyFile, "currency: USD", "currency: dollars", 0, "currency", "not a three-letter currency code"},
		{"idle period a boolean", CostPolicyFile, "  period_days: 7", "  period_days: false", 0, "idle.period_days", "a boolean, not an integer"},
		{"idle period too long", CostPolicyFile, "  period_days: 7", "  period_days: 31", 0, "idle.period_days", "not an integer from 1 to 30"},
		{"idle period zero", CostPolicyFile, "  period_days: 7", "  period_days: 0", 0, "idle.period_days", "not an integer from 1 to 30"},
		{"idle period quoted", CostPolicyFile, "  period_days: 7", "  period_days: \"7\"", 0, "idle.period_days", "a string, not an integer"},
		{"margin too large", CostPolicyFile, "    aws: 2", "    aws: 25", 0, "cost_report.after_end_margin_hours.aws", "not an integer from 0 to 24"},
		{"margin of another provider", CostPolicyFile, "    aws: 2", "    bm: 2", 0, "cost_report.after_end_margin_hours.bm", "not a provider"},
		{"staleness too large", CostPolicyFile, "  max_staleness_hours: 3", "  max_staleness_hours: 30", 0, "cleanup.max_staleness_hours", "not an integer from 0 to 24"},
		{"tag keys reordered", RulesFile, "  - project\n  - session", "  - session\n  - project", 0, "tag_keys", "not the seven mandatory tag keys"},
		{"tag key added", RulesFile, "tag_keys:\n  - project", "tag_keys:\n  - project\n  - owner", 0, "tag_keys", "not the seven mandatory tag keys"},
		{"session pattern not a regexp", RulesFile, `  session_id: "^s-20`, `  session_id: "(^s-20`, 0, "patterns.session_id", "not a regular expression"},
		{"site provider a boolean", SitesFile, "    provider: az\n    slot: 0", "    provider: true\n    slot: 0", 0, "sites.az0.provider", "a boolean, not a string"},
		{"tenants a scalar", TenantsFile, "tenants:\n  platform: Shared platform services, omitted from names\n", "tenants: none\nother:\n  platform: x\n", 0, "tenants", "a string, not a mapping"},
		{"syntax", SitesFile, "version: 1", "version: yes", 0, "", "a plain scalar YAML could read as another type"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			line := c.line
			if line == 0 {
				line = lineOf(t, c.file, strings.SplitN(c.old, "\n", 2)[0])
			}
			dir := copyShared(t, c.file, replace(c.old, c.new))
			_, err := LoadShared(dir)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want an *Error", err)
			}
			if e.File != c.file || e.Line != line || e.Field != c.field || e.Problem != c.problem {
				t.Errorf("got %q, want %s line %d, field %q: %s", err, c.file, line, c.field, c.problem)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		_, err := LoadShared(t.TempDir())
		if err == nil || err.Error() != "contracts/sites.yaml: can't be read" {
			t.Errorf("got %v", err)
		}
	})
}

// TestFieldErrorsNameTheFieldOnly checks that an error names the file, line and field, never the value.
func TestFieldErrorsNameTheFieldOnly(t *testing.T) {
	path := writeFile(t, "run.yaml", strings.Replace(sessionRecord, "id: s-20261215-01", "id: s-20261299-77", 1))
	_, err := ReadRecord(path, sessionIDRe)
	if err == nil || strings.Contains(err.Error(), "20261299") || err.Error() != path+" line 2, field id: not a session ID" {
		t.Errorf("got %v", err)
	}
	dir := copyShared(t, CostPolicyFile, func(s string) string { return strings.Replace(s, "currency: USD", "currency: ZZZZ", 1) })
	if _, err := LoadShared(dir); err == nil || strings.Contains(err.Error(), "ZZZZ") {
		t.Errorf("got %v", err)
	}
}
