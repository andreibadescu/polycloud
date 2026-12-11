package marking

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/yamlsubset"
)

func load(t *testing.T, root, rel string) *yamlsubset.Node {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	n, err := yamlsubset.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return n
}

// committed builds a checker from the committed rules.yaml, sites.yaml and tenants.yaml, and returns
// tag-examples.yaml.
func committed(t *testing.T) (*Checker, *yamlsubset.Node) {
	t.Helper()
	root, err := reporoot.FromWorkingDirectory()
	if err != nil {
		t.Fatal(err)
	}
	rules := load(t, root, "infra/modules/naming/rules.yaml")
	pattern := func(name string) *regexp.Regexp {
		return regexp.MustCompile(rules.Get("patterns").Get(name).Str)
	}
	c := Config{
		TagValue: pattern("tag_value"), SessionID: pattern("session_id"), Expires: pattern("expires"),
		Token: pattern("token"), Qualifier: pattern("qualifier"), Index: pattern("index"),
		TagValueMax:       int(rules.Get("limits").Get("tag_value").Int),
		DescriptionPrefix: rules.Get("description_prefix").Str,
	}
	c.Sites = load(t, root, "contracts/sites.yaml").Get("sites").Keys
	c.Tenants = load(t, root, "contracts/tenants.yaml").Get("tenants").Keys
	return New(c), load(t, root, "contracts/tag-examples.yaml")
}

// valid is a valid persistent set; session is a valid session set.
func valid() map[string]string {
	return map[string]string{
		"project": "polycloud", "session": "persistent", "site": "aws0", "tenant": "platform",
		"package": "aws-account", "stack": "aws0-account", "expires": "idle",
	}
}

func session() map[string]string {
	p := valid()
	p["session"], p["site"], p["stack"], p["expires"] = "s-20261215-01", "aws1", "aws1-network", "utc-20261216-0200"
	return p
}

func isSevenKey(key string) bool {
	for _, k := range Keys {
		if k == key {
			return true
		}
	}
	return false
}

// TestTagExamples runs contracts/tag-examples.yaml (docs/plans/cleanup-core.md 3.7): every tags entry for the
// seven keys gives its per-key result, and an entry for another key, valid or not, added to a valid set leaves it
// lab-marked; every descriptions, metadata and fallback_names entry gives its result, and each valid fallback name
// decodes to its site and stack. The names section is plan-check's and isn't used.
func TestTagExamples(t *testing.T) {
	k, ex := committed(t)
	for _, base := range []map[string]string{valid(), session()} {
		if _, ok := k.Check(Input{Source: "tags", Pairs: base}); !ok {
			t.Fatalf("the base set %v isn't lab-marked", base)
		}
	}
	seen := map[string]int{}
	for _, section := range []string{"valid", "invalid"} {
		want := section == "valid"
		for _, e := range ex.Get("tags").Get(section).Items {
			key, value := e.Get("key").Str, e.Get("value").Str
			seen[section]++
			if isSevenKey(key) {
				if got := k.KeyValid(key, value); got != want {
					t.Errorf("tags %s: %s=%q gave %v, want %v", section, key, value, got, want)
				}
				continue
			}
			for _, base := range []map[string]string{valid(), session()} {
				pairs := map[string]string{key: value}
				for bk, bv := range base {
					pairs[bk] = bv
				}
				if _, ok := k.Check(Input{Source: "tags", Pairs: pairs}); !ok {
					t.Errorf("tags %s: adding %s=%q to a valid set unmarked it", section, key, value)
				}
			}
		}
		for _, e := range ex.Get("descriptions").Get(section).Items {
			seen[section]++
			text := e.Get("value").Str
			if _, got := k.Check(Input{Source: "description", Text: text}); got != want {
				t.Errorf("descriptions %s: line %d gave %v, want %v", section, e.Line, got, want)
			}
		}
		for _, e := range ex.Get("metadata").Get(section).Items {
			seen[section]++
			pairs := map[string]string{}
			p := e.Get("pairs")
			for _, key := range p.Keys {
				if v := p.Fields[key]; v.Kind == yamlsubset.Str {
					pairs[key] = v.Str
				}
			}
			if _, got := k.Check(Input{Source: "metadata", Pairs: pairs}); got != want {
				t.Errorf("metadata %s: line %d gave %v, want %v", section, e.Line, got, want)
			}
		}
		for _, e := range ex.Get("fallback_names").Get(section).Items {
			seen[section]++
			name := e.Get("name").Str
			m, got := k.Check(Input{Source: "name", Name: name})
			if got != want {
				t.Errorf("fallback_names %s: %q gave %v, want %v", section, name, got, want)
				continue
			}
			if !want {
				continue
			}
			site, stack, _ := k.DecodeFallbackName(name)
			if site != e.Get("site").Str || stack != e.Get("stack").Str {
				t.Errorf("%q decoded to site %q stack %q, want %q %q", name, site, stack, e.Get("site").Str, e.Get("stack").Str)
			}
			want := Marking{Session: "persistent", Site: site, Stack: site + "-" + stack, Expires: "idle", FromName: true}
			if m != want || !m.Persistent() {
				t.Errorf("%q gave %+v, want %+v", name, m, want)
			}
		}
	}
	if seen["valid"] < 30 || seen["invalid"] < 30 {
		t.Errorf("read %d valid and %d invalid examples; tag-examples.yaml has more", seen["valid"], seen["invalid"])
	}
}

// TestMalformedExpiryIsUnmarked: a marking whose expiry fails its check is unmarked, in every source (D1).
func TestMalformedExpiryIsUnmarked(t *testing.T) {
	k, _ := committed(t)
	prefix := "polycloud: project=polycloud session=s-20261215-01 site=aws1 tenant=platform package=aws-network stack=aws1-network expires="
	if _, ok := k.Check(Input{Source: "description", Text: prefix + "utc-20261216-0200"}); !ok {
		t.Fatal("the well-formed description isn't lab-marked")
	}
	for _, expiry := range []string{
		"utc-20261215-2400", "utc-20261215-2360", "utc-20260230-1200", "utc-2026121-1200", "2026-12-15T23:00Z",
		"never", "", "UTC-20261215-2300", "utc-20261215-2300-x",
	} {
		pairs := session()
		pairs["expires"] = expiry
		if m, ok := k.Check(Input{Source: "tags", Pairs: pairs}); ok {
			t.Errorf("tags with expires=%q gave %+v", expiry, m)
		}
		if _, ok := k.Check(Input{Source: "metadata", Pairs: pairs}); ok {
			t.Errorf("metadata with expires=%q is lab-marked", expiry)
		}
		if _, ok := k.Check(Input{Source: "description", Text: prefix + expiry}); ok {
			t.Errorf("a description with expires=%q is lab-marked", expiry)
		}
	}
}

func TestChecks(t *testing.T) {
	k, _ := committed(t)
	mark := func(change func(map[string]string)) bool {
		p := session()
		change(p)
		_, ok := k.Check(Input{Source: "tags", Pairs: p})
		return ok
	}
	cases := []struct {
		name   string
		change func(map[string]string)
		want   bool
	}{
		{"as_is", func(map[string]string) {}, true},
		{"name_ignored", func(p map[string]string) { p["Name"] = "ip-10-32-1-5.ec2.internal" }, true},
		{"aws_keys_ignored", func(p map[string]string) { p["aws:ec2launchtemplate:id"] = "x"; p["karpenter.sh/nodepool"] = "y" }, true},
		{"k8s_stack", func(p map[string]string) { p["stack"] = "k8s-pc-aws1-eks" }, true},
		{"stack_of_another_site", func(p map[string]string) { p["stack"] = "gcp1-network" }, false},
		{"stack_of_unknown_site", func(p map[string]string) { p["stack"] = "aws9-network" }, false},
		{"session_persistent_with_utc_expiry", func(p map[string]string) { p["session"] = "persistent" }, false},
		{"session_with_idle", func(p map[string]string) { p["expires"] = "idle" }, false},
		{"session_not_a_real_date", func(p map[string]string) { p["session"] = "s-20260230-01" }, false},
		{"missing_key", func(p map[string]string) { delete(p, "tenant") }, false},
		{"empty_value", func(p map[string]string) { p["package"] = "" }, false},
		{"package_too_long", func(p map[string]string) {
			p["package"] = "abcdefghij-abcdefghij-abcdefghij-abcdefghij-abcdefghij-abcdefghi"
		}, false},
		{"unknown_tenant", func(p map[string]string) { p["tenant"] = "retail" }, false},
		{"wrong_project", func(p map[string]string) { p["project"] = "lab" }, false},
	}
	for _, c := range cases {
		if got := mark(c.change); got != c.want {
			t.Errorf("%s: lab-marked %v, want %v", c.name, got, c.want)
		}
	}
	for _, src := range []string{"none", "", "other"} {
		if _, ok := k.Check(Input{Source: src, Pairs: session(), Text: "x", Name: "pc-az0-account-gross"}); ok {
			t.Errorf("source %q is lab-marked", src)
		}
	}
	for name, want := range map[string]bool{
		"pc-az0-account-gross": true, "pc-az0-my-stack-gross": true, "pc-gcp0-account-z1": true,
		"pc-az0-account-01": false, "pc-az0-account": false, "pc-az0-gross": false, "pc-aws9-account-gross": false,
		"pc-az0-account-": false, "pc-az0--gross": false, "pc-az0-account-Gross": false, "az0-account-gross": false,
		"pc-az0-account-abcdefghijk": false,
	} {
		if _, _, got := k.DecodeFallbackName(name); got != want {
			t.Errorf("fallback name %q decoded %v, want %v", name, got, want)
		}
	}
	for id, want := range map[string]bool{
		"s-20261215-01": true, "s-20240229-99": true, "s-20250229-01": false, "s-20260230-01": false,
		"s-2026123-01": false, "persistent": false, "": false, "r-20261215-01": false,
	} {
		if got := k.SessionID(id); got != want {
			t.Errorf("SessionID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestExpiresAt(t *testing.T) {
	at, ok := Marking{Expires: "utc-20261216-0200"}.ExpiresAt()
	if !ok || !at.Equal(time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)) {
		t.Errorf("got %v %v", at, ok)
	}
	if _, ok := (Marking{Expires: "idle"}).ExpiresAt(); ok {
		t.Error("idle has an expiry time")
	}
}
