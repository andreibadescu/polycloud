// Package contracts reads the repository files the cost report relies on, and the session's run record
// (cost-report plan 3.4). Every error names the file, the line and the field, never a value from the file.
package contracts

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/yamlsub"
)

// The files read, by their paths under the repository.
const (
	SitesFile        = "contracts/sites.yaml"
	TenantsFile      = "contracts/tenants.yaml"
	CostPolicyFile   = "contracts/cost-policy.yaml"
	RulesFile        = "infra/modules/naming/rules.yaml"
	AWSAccountFile   = "contracts/accounts/aws.yaml"
	AzureAccountFile = "contracts/accounts/azure.yaml"
	GCPAccountFile   = "contracts/accounts/gcp.yaml"
)

// The providers the cost report reads, by the names the record's clouds use.
const (
	AWS   = "aws"
	Azure = "azure"
	GCP   = "gcp"
)

// providerOfCode maps sites.yaml's provider codes to the providers above.
var providerOfCode = map[string]string{"aws": AWS, "az": Azure, "gcp": GCP}

// TagKeys are the seven mandatory tag keys, in rules.yaml's order (design 3.4).
var TagKeys = []string{"project", "session", "site", "tenant", "package", "stack", "expires"}

// Error is a problem with one file. Problem is the tool's own fixed text.
type Error struct {
	File    string // the path under the repository, or the record's own path
	Line    int    // 0 when the problem isn't on a line, such as a file that can't be read
	Field   string // the dotted path of the field, or empty
	Problem string
}

func (e *Error) Error() string {
	switch {
	case e.Line == 0 && e.Field == "":
		return fmt.Sprintf("%s: %s", e.File, e.Problem)
	case e.Line == 0:
		return fmt.Sprintf("%s, field %s: %s", e.File, e.Field, e.Problem)
	case e.Field == "":
		return fmt.Sprintf("%s line %d: %s", e.File, e.Line, e.Problem)
	}
	return fmt.Sprintf("%s line %d, field %s: %s", e.File, e.Line, e.Field, e.Problem)
}

// Shared holds the shared contracts: sites, tenants, the cost policy and the naming rules.
type Shared struct {
	// Sites holds the active site codes of each provider, in sites.yaml's order.
	Sites map[string][]string
	// SiteProvider gives the provider of every site sites.yaml lists whose provider is aws, az or gcp.
	SiteProvider map[string]string
	// Tenants holds the tenant codes, in tenants.yaml's order.
	Tenants []string
	// Currency is the cost policy's currency.
	Currency string
	// Margins holds cost_report.after_end_margin_hours by provider; a provider without one is absent.
	Margins map[string]int
	// MaxStalenessHours is cleanup.max_staleness_hours.
	MaxStalenessHours int
	// IdlePeriodDays is idle.period_days.
	IdlePeriodDays int
	// SessionID is patterns.session_id.
	SessionID *regexp.Regexp
}

// ActiveSite reports whether code is an active site of provider.
func (s *Shared) ActiveSite(provider, code string) bool {
	for _, c := range s.Sites[provider] {
		if c == code {
			return true
		}
	}
	return false
}

// Tenant reports whether code is a tenant code.
func (s *Shared) Tenant(code string) bool {
	for _, c := range s.Tenants {
		if c == code {
			return true
		}
	}
	return false
}

// LoadShared reads the four shared contracts under repo.
func LoadShared(repo string) (*Shared, error) {
	s := &Shared{}
	if err := s.readSites(repo); err != nil {
		return nil, err
	}
	if err := s.readTenants(repo); err != nil {
		return nil, err
	}
	if err := s.readCostPolicy(repo); err != nil {
		return nil, err
	}
	if err := s.readRules(repo); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Shared) readSites(repo string) error {
	r, root, err := open(repo, SitesFile)
	if err != nil {
		return err
	}
	sites, err := r.mapping(root, "sites", "sites")
	if err != nil {
		return err
	}
	s.Sites = map[string][]string{}
	s.SiteProvider = map[string]string{}
	for _, code := range sites.Keys {
		field := "sites." + code
		site := sites.Get(code)
		if site.Kind != yamlsub.Map {
			return r.fail(site.Line, field, "not a mapping")
		}
		provider, err := r.str(site, "provider", field+".provider")
		if err != nil {
			return err
		}
		status, err := r.str(site, "status", field+".status")
		if err != nil {
			return err
		}
		p, ok := providerOfCode[provider]
		if !ok {
			continue
		}
		s.SiteProvider[code] = p
		if status == "active" {
			s.Sites[p] = append(s.Sites[p], code)
		}
	}
	return nil
}

func (s *Shared) readTenants(repo string) error {
	r, root, err := open(repo, TenantsFile)
	if err != nil {
		return err
	}
	tenants, err := r.mapping(root, "tenants", "tenants")
	if err != nil {
		return err
	}
	s.Tenants = append([]string(nil), tenants.Keys...)
	return nil
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

func (s *Shared) readCostPolicy(repo string) error {
	r, root, err := open(repo, CostPolicyFile)
	if err != nil {
		return err
	}
	if s.Currency, err = r.str(root, "currency", "currency"); err != nil {
		return err
	}
	if !currencyRe.MatchString(s.Currency) {
		return r.fail(root.KeyLine("currency"), "currency", "not a three-letter currency code")
	}
	report, err := r.mapping(root, "cost_report", "cost_report")
	if err != nil {
		return err
	}
	margins, err := r.mapping(report, "after_end_margin_hours", "cost_report.after_end_margin_hours")
	if err != nil {
		return err
	}
	s.Margins = map[string]int{}
	for _, p := range margins.Keys {
		field := "cost_report.after_end_margin_hours." + p
		if p != AWS && p != Azure && p != GCP {
			return r.fail(margins.KeyLine(p), field, "not a provider")
		}
		if s.Margins[p], err = r.integer(margins, p, field, 0, 24); err != nil {
			return err
		}
	}
	cleanup, err := r.mapping(root, "cleanup", "cleanup")
	if err != nil {
		return err
	}
	if s.MaxStalenessHours, err = r.integer(cleanup, "max_staleness_hours", "cleanup.max_staleness_hours", 0, 24); err != nil {
		return err
	}
	idle, err := r.mapping(root, "idle", "idle")
	if err != nil {
		return err
	}
	s.IdlePeriodDays, err = r.integer(idle, "period_days", "idle.period_days", 1, 30)
	return err
}

func (s *Shared) readRules(repo string) error {
	r, root, err := open(repo, RulesFile)
	if err != nil {
		return err
	}
	keys := root.Get("tag_keys")
	if keys == nil {
		return r.fail(root.Line, "tag_keys", "missing")
	}
	if keys.Kind != yamlsub.Seq || len(keys.Items) != len(TagKeys) {
		return r.fail(keys.Line, "tag_keys", "not the seven mandatory tag keys")
	}
	for i, item := range keys.Items {
		if item.Kind != yamlsub.Str || item.Text != TagKeys[i] {
			return r.fail(item.Line, "tag_keys", "not the seven mandatory tag keys")
		}
	}
	patterns, err := r.mapping(root, "patterns", "patterns")
	if err != nil {
		return err
	}
	pattern, err := r.str(patterns, "session_id", "patterns.session_id")
	if err != nil {
		return err
	}
	if s.SessionID, err = regexp.Compile(pattern); err != nil {
		return r.fail(patterns.KeyLine("session_id"), "patterns.session_id", "not a regular expression")
	}
	return nil
}

// AWSAccount is contracts/accounts/aws.yaml.
type AWSAccount struct {
	AccountID string
}

// AzureAccount is contracts/accounts/azure.yaml.
type AzureAccount struct {
	TenantID       string
	SubscriptionID string
}

// GCPAccount is contracts/accounts/gcp.yaml.
type GCPAccount struct {
	BillingAccountID string
}

var (
	awsAccountRe = regexp.MustCompile(`^[0-9]{12}$`)
	guidRe       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	billingRe    = regexp.MustCompile(`^[0-9A-Z]{6}-[0-9A-Z]{6}-[0-9A-Z]{6}$`)
)

// ReadAWSAccount reads the AWS account contract at rel under repo. The caller reads it only when AWS is used, so
// an empty account_id is an error.
func ReadAWSAccount(repo, rel string) (AWSAccount, error) {
	r, root, err := open(repo, rel)
	if err != nil {
		return AWSAccount{}, err
	}
	id, err := r.code(root, "account_id", awsAccountRe, "not a 12-digit account ID")
	return AWSAccount{AccountID: id}, err
}

// ReadAzureAccount reads the Azure account contract at rel under repo, when Azure is used.
func ReadAzureAccount(repo, rel string) (AzureAccount, error) {
	r, root, err := open(repo, rel)
	if err != nil {
		return AzureAccount{}, err
	}
	var a AzureAccount
	if a.TenantID, err = r.code(root, "tenant_id", guidRe, "not a lowercase GUID"); err != nil {
		return AzureAccount{}, err
	}
	if a.SubscriptionID, err = r.code(root, "subscription_id", guidRe, "not a lowercase GUID"); err != nil {
		return AzureAccount{}, err
	}
	return a, nil
}

// ReadGCPAccount reads the Google Cloud account contract at rel under repo, when Google Cloud is used.
func ReadGCPAccount(repo, rel string) (GCPAccount, error) {
	r, root, err := open(repo, rel)
	if err != nil {
		return GCPAccount{}, err
	}
	id, err := r.code(root, "billing_account_id", billingRe, "not a billing account ID")
	return GCPAccount{BillingAccountID: id}, err
}

// reader reads fields of one parsed file and gives errors that name it.
type reader struct {
	file string
}

func (r reader) fail(line int, field, problem string) *Error {
	return &Error{File: r.file, Line: line, Field: field, Problem: problem}
}

// open reads and parses rel under repo.
func open(repo, rel string) (reader, *yamlsub.Node, error) {
	r := reader{file: rel}
	root, err := parseFile(filepath.Join(repo, rel), rel)
	return r, root, err
}

// parseFile reads path, named display in errors, and parses it.
func parseFile(path, display string) (*yamlsub.Node, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &Error{File: display, Problem: "can't be read"}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, yamlsub.MaxSize+1))
	if err != nil {
		return nil, &Error{File: display, Problem: "can't be read"}
	}
	if len(data) > yamlsub.MaxSize {
		return nil, &Error{File: display, Problem: "too large"}
	}
	root, err := yamlsub.Parse(data)
	if err != nil {
		var se *yamlsub.SyntaxError
		if errors.As(err, &se) {
			return nil, &Error{File: display, Line: se.Line, Problem: se.Problem}
		}
		return nil, &Error{File: display, Problem: "not in the YAML subset"}
	}
	return root, nil
}

// kindName names a node's kind for an error.
func kindName(n *yamlsub.Node) string {
	switch n.Kind {
	case yamlsub.Map:
		return "a mapping"
	case yamlsub.Seq:
		return "a sequence"
	case yamlsub.Int:
		return "an integer"
	case yamlsub.Bool:
		return "a boolean"
	}
	return "a string"
}

func (r reader) mapping(parent *yamlsub.Node, key, field string) (*yamlsub.Node, error) {
	n := parent.Get(key)
	if n == nil {
		return nil, r.fail(parent.Line, field, "missing")
	}
	if n.Kind != yamlsub.Map {
		return nil, r.fail(n.Line, field, kindName(n)+", not a mapping")
	}
	return n, nil
}

// str reads a required string. An integer or a boolean isn't a string.
func (r reader) str(parent *yamlsub.Node, key, field string) (string, error) {
	n := parent.Get(key)
	if n == nil {
		return "", r.fail(parent.Line, field, "missing")
	}
	if n.Kind != yamlsub.Str {
		return "", r.fail(n.Line, field, kindName(n)+", not a string")
	}
	return n.Text, nil
}

// integer reads a required integer in [min, max].
func (r reader) integer(parent *yamlsub.Node, key, field string, min, max int) (int, error) {
	n := parent.Get(key)
	if n == nil {
		return 0, r.fail(parent.Line, field, "missing")
	}
	if n.Kind != yamlsub.Int {
		return 0, r.fail(n.Line, field, kindName(n)+", not an integer")
	}
	v, err := strconv.Atoi(n.Text)
	if err != nil || v < min || v > max {
		return 0, r.fail(n.Line, field, fmt.Sprintf("not an integer from %d to %d", min, max))
	}
	return v, nil
}

// code reads a required, non-empty string that must match re.
func (r reader) code(parent *yamlsub.Node, key string, re *regexp.Regexp, problem string) (string, error) {
	v, err := r.str(parent, key, key)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", r.fail(parent.KeyLine(key), key, "empty")
	}
	if !re.MatchString(v) {
		return "", r.fail(parent.KeyLine(key), key, problem)
	}
	return v, nil
}
