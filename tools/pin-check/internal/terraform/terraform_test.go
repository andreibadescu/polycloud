package terraform

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

const versions = `terraform {
  required_version = "1.17.3"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
}
`

func lock(address, version string, extra ...string) string {
	h := func(c string) string { return `"h1:` + strings.Repeat(c, 43) + `=",` }
	hashes := "    " + h("a") + "\n    " + h("b") + "\n    " + h("c") + "\n    \"zh:" + strings.Repeat("0", 64) + "\",\n"
	if len(extra) > 0 {
		hashes = strings.Join(extra, "\n") + "\n"
	}
	return "# This file is maintained automatically by \"terraform init\".\n\nprovider \"" + address + "\" {\n  version     = \"" + version +
		"\"\n  constraints = \"" + version + "\"\n  hashes = [\n" + hashes + "  ]\n}\n"
}

// files turns path-to-content pairs into the files the walk would give.
func files(m map[string]string) []scan.File {
	var out []scan.File
	for rel, data := range m {
		out = append(out, scan.File{Rel: rel, Kinds: scan.Classify(rel), Data: data})
	}
	return out
}

func read(t *testing.T, root string, m map[string]string) ([]string, []pin.Occurrence, int) {
	t.Helper()
	occs, finds, n := Read(files(m), root, "1.17.3", true)
	var lines []string
	for _, f := range finds {
		lines = append(lines, f.String())
	}
	sort.Strings(lines)
	return lines, occs, n
}

func TestCompliant(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "infra", "modules", "b"), 0o755)
	main := `module "b" {
  source = "../modules/b"
}

provider "aws" {
  region = "us-east-1"
}
`
	builtin := `terraform {
  required_version = "= 1.17.3"
  required_providers {
    aws = {
      source                = "registry.terraform.io/hashicorp/aws"
      version               = "=6.74.0"
      configuration_aliases = [aws.east]
    }
    terraform = { source = "terraform.io/builtin/terraform" }
  }
}
`
	lines, occs, n := read(t, root, map[string]string{
		"infra/a/versions.tf":                 versions,
		"infra/a/main.tf":                     main,
		"infra/a/.terraform.lock.hcl":         lock("registry.terraform.io/hashicorp/aws", "6.74.0"),
		"infra/modules/b/versions.tf":         builtin,
		"infra/modules/b/.terraform.lock.hcl": lock("registry.terraform.io/hashicorp/aws", "6.74.0"),
	})
	if lines != nil || n != 2 {
		t.Fatalf("lines %q, modules %d", lines, n)
	}
	var got []string
	for _, o := range occs {
		got = append(got, o.Path+":"+strconv.Itoa(o.Line)+" "+o.Pin)
	}
	sort.Strings(got)
	want := []string{
		"infra/a/.terraform.lock.hcl:4 registry.terraform.io/hashicorp/aws@6.74.0",
		"infra/a/versions.tf:2 terraform@1.17.3",
		"infra/modules/b/.terraform.lock.hcl:4 registry.terraform.io/hashicorp/aws@6.74.0",
		"infra/modules/b/versions.tf:2 terraform@1.17.3",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("occurrences %q", got)
	}

	src, _ := meta.ParseRecorded([]byte(`{"terraform": {"terraform@1.17.3": {"released": "2026-10-02"}},
		"providers": {"registry.terraform.io/hashicorp/aws@6.74.0": {"released": "2026-10-01"}}}`))
	for _, o := range occs {
		if !o.Dated {
			t.Errorf("%s isn't dated", o.Pin)
		}
		r := o.Facts(src)
		if r.Rule != "" || (r.Date != "2026-10-02" && r.Date != "2026-10-01") {
			t.Errorf("%s facts %+v", o.Pin, r)
		}
	}
	empty, _ := meta.ParseRecorded([]byte(`{}`))
	if r := occs[0].Facts(empty); r.Rule != "metadata" {
		t.Errorf("unrecorded: %+v", r)
	}
}

func TestViolations(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	tfv := func(v string) string { return "terraform {\n  required_version = " + v + "\n}\n" }
	entry := func(body string) string {
		return "terraform {\n  required_version = \"1.17.3\"\n  required_providers {\n    aws = " + body + "\n  }\n}\n"
	}
	lines, _, n := read(t, root, map[string]string{
		"two/a.tf":              tfv(`"1.17.3"`),
		"two/b.tf":              tfv(`"1.17.3"`),
		"none/main.tf":          "locals {}\n",
		"broken/main.tf":        "locals {\n",
		"over/override.tf":      tfv(`"1.17.3"`),
		"json/versions.tf.json": "{}\n",
		"label/main.tf":         "terraform \"x\" {\n}\n",
		"mismatch/v.tf":         versions,
		"mismatch/" + lockName:  lock("registry.terraform.io/hashicorp/aws", "6.75.0"),
		"badhash/v.tf":          versions,
		"badhash/" + lockName:   lock("registry.terraform.io/hashicorp/aws", "6.74.0", `"h1:x",`),
		"nozh/v.tf":             versions,
		"nozh/" + lockName:      lock("registry.terraform.io/hashicorp/aws", "6.74.0", `"h1:`+strings.Repeat("a", 43)+`=", "h1:`+strings.Repeat("b", 43)+`=", "h1:`+strings.Repeat("c", 43)+`="`),
		"item/v.tf":             versions,
		"item/" + lockName:      "module \"x\" {\n}\n" + lock("registry.terraform.io/hashicorp/aws", "6.74.0"),
		"dupkey/v.tf":           entry(`{ source = "hashicorp/aws", source = "hashicorp/aws", version = "6.74.0" }`),
		"unknown/v.tf":          entry(`{ source = "hashicorp/aws", version = "6.74.0", sourc = "x" }`),
		"nosource/v.tf":         entry(`{ version = "6.74.0" }`),
		"upper/v.tf":            entry(`{ source = "HashiCorp/aws", version = "6.74.0" }`),
		"noversion/v.tf":        entry(`{ source = "hashicorp/aws" }`),
		"ref/v.tf":              entry(`var.providers`),
		"tmpl/v.tf":             entry(`{ source = "hashicorp/aws", version = "${var.v}" }`),
		"mods/main.tf":          tfv(`"1.17.3"`) + "module \"a\" {\n}\nmodule \"b\" {\n  source = \"../../outside\"\n}\nmodule \"c\" {\n  source = \"../link/m\"\n}\nmodule \"d\" {\n  source = \"git::https://example.com/m.git\"\n}\n",
	})
	want := []string{
		`badhash/.terraform.lock.hcl:6: tf-lock: registry.terraform.io/hashicorp/aws@6.74.0: the hash h1:x is neither h1: and 44 base64 characters nor zh: and 64 hex`,
		`broken/main.tf:2: unreadable: -: an HCL line pin-check can't read: a block that doesn't close`,
		`dupkey/v.tf:4: unreadable: -: source given twice in the entry aws`,
		`item/.terraform.lock.hcl:1: unreadable: -: a lock file item other than provider "<host>/<namespace>/<type>" { ... }`,
		`json/versions.tf.json:1: unreadable: -: a .tf.json file: pin-check doesn't read Terraform's JSON syntax`,
		`label/main.tf:1: unreadable: -: a terraform block with a label`,
		`mismatch/v.tf:5: tf-lock: registry.terraform.io/hashicorp/aws@6.74.0: the root module's lock mismatch/.terraform.lock.hcl locks registry.terraform.io/hashicorp/aws at 6.75.0`,
		`mods/main.tf:4: tf-module: -: a module block without source`,
		`mods/main.tf:7: tf-module: ../../outside: the module source leaves the root`,
		`mods/main.tf:10: tf-module: ../link/m: the module source passes through a symlink, which pin-check never follows`,
		`mods/main.tf:13: tf-module: git::https://example.com/m.git: a remote module source: only local paths (./, ../) are read, and remote modules are a later increment's`,
		`none/main.tf:1: tf-version: -: the module none has no required_version in a terraform block`,
		`nosource/v.tf:4: tf-provider: aws: the entry has no source`,
		`noversion/v.tf:4: tf-provider: registry.terraform.io/hashicorp/aws: the entry has no version`,
		`nozh/.terraform.lock.hcl:6: tf-lock: registry.terraform.io/hashicorp/aws@6.74.0: 3 h1: and 0 zh: hashes, where the lock needs at least three h1: (darwin_arm64, linux_arm64, linux_amd64) and one zh:`,
		`over/override.tf:1: unreadable: -: an override file: pin-check doesn't read Terraform's override merging`,
		`ref/v.tf:4: unreadable: -: the required_providers entry aws isn't an object of quoted strings`,
		`tmpl/v.tf:4: unreadable: -: the value of version in the entry aws isn't one quoted string with no template`,
		`two/b.tf:2: tf-version: terraform@1.17.3: a second required_version in the module, after two/a.tf:2`,
		`unknown/v.tf:4: tf-provider: aws: the key sourc: an entry holds only source, version and configuration_aliases`,
		`upper/v.tf:4: tf-provider: aws: source HashiCorp/aws isn't [<host>/]<namespace>/<type> in lowercase`,
	}
	sort.Strings(want)
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines =\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	// json/ holds no *.tf file, so it is no module.
	if n != 17 {
		t.Errorf("modules %d", n)
	}
}

func TestNoTerraformPin(t *testing.T) {
	occs, finds, _ := Read(files(map[string]string{"a/v.tf": "terraform {\n  required_version = \"1.17.3\"\n}\n"}), t.TempDir(), "", false)
	if len(occs) != 0 || len(finds) != 1 || finds[0].String() != "a/v.tf:2: tf-version: terraform@1.17.3: containers/pins.yaml has no terraform entry to compare it with" {
		t.Errorf("%v %v", occs, finds)
	}
}

// TestProviderUses: every provider a block uses needs an entry in its module, by the provider argument's first name
// or else the type label up to the first _, terraform aside.
func TestProviderUses(t *testing.T) {
	lines, _, _ := read(t, t.TempDir(), map[string]string{
		"u/main.tf": `terraform {
  required_version = "1.17.3"
  required_providers {
    random = "3.7.2"
  }
}

provider "google" {}
resource "random_id" "ok" {}
resource "terraform_data" "west" {
  provider = aws.west
}
resource "terraform_data" "ok" {}
data "aws_caller_identity" "x" {}
ephemeral "vault_token" "x" {}
action "aws_lambda_invoke" "x" {}
check "c" {
  data "http" "x" {}
  assert {
    condition     = true
    error_message = "x"
  }
}
resource "aws_s3_bucket" "q" {
  provider = "aws"
}
resource "lonely" {}
provider {}
`,
		"skip/main.tf": "provider \"google\" {}\n",
		"skip/bad.tf":  "locals {\n",
	})
	want := []string{
		`skip/bad.tf:2: unreadable: -: an HCL line pin-check can't read: a block that doesn't close`,
		`u/main.tf:10: tf-provider: aws: the module uses the provider aws with no required_providers entry for it, so Terraform would take hashicorp/aws at its newest version`,
		`u/main.tf:14: tf-provider: aws: the module uses the provider aws with no required_providers entry for it, so Terraform would take hashicorp/aws at its newest version`,
		`u/main.tf:15: tf-provider: vault: the module uses the provider vault with no required_providers entry for it, so Terraform would take hashicorp/vault at its newest version`,
		`u/main.tf:16: tf-provider: aws: the module uses the provider aws with no required_providers entry for it, so Terraform would take hashicorp/aws at its newest version`,
		`u/main.tf:18: tf-provider: http: the module uses the provider http with no required_providers entry for it, so Terraform would take hashicorp/http at its newest version`,
		`u/main.tf:25: unreadable: -: a provider argument that isn't <name> or <name>.<alias>`,
		`u/main.tf:27: unreadable: -: a resource block without its type and name labels`,
		`u/main.tf:28: unreadable: -: a provider block without its one name label`,
		`u/main.tf:4: tf-provider: random: the legacy string form: write random = { source = "<namespace>/<type>", version = "X.Y.Z" }`,
		`u/main.tf:8: tf-provider: google: the module uses the provider google with no required_providers entry for it, so Terraform would take hashicorp/google at its newest version`,
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines =\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// TestRoots: a module is a root if no module calls it or it holds a lock; every entry in a root's tree needs a
// block in the root's lock, reported once per root; a cycle of calls fails at each call in it.
func TestRoots(t *testing.T) {
	random := func() string {
		return "terraform {\n  required_version = \"1.17.3\"\n  required_providers {\n" +
			"    random = { source = \"hashicorp/random\", version = \"3.7.2\" }\n  }\n}\n"
	}
	calls := func(sources ...string) string {
		s := "terraform {\n  required_version = \"1.17.3\"\n}\n"
		for i, src := range sources {
			s += "module \"m" + strconv.Itoa(i) + "\" {\n  source = \"" + src + "\"\n}\n"
		}
		return s
	}
	lines, occs, n := read(t, t.TempDir(), map[string]string{
		// a root whose lock lacks its child's provider, and a second root reaching the same child without a lock
		"a/main.tf":       calls("./child"),
		"a/" + lockName:   lock("registry.terraform.io/hashicorp/aws", "6.74.0"),
		"a/child/main.tf": random(),
		"b/main.tf":       calls("../a/child"),
		// a root whose lock has its child's block, the child with its own complete lock (a second root)
		"c/main.tf":           calls("./child"),
		"c/" + lockName:       lock("registry.terraform.io/hashicorp/random", "3.7.2"),
		"c/child/main.tf":     random(),
		"c/child/" + lockName: lock("registry.terraform.io/hashicorp/random", "3.7.2"),
		// a cycle, and a module calling itself
		"x/main.tf": calls("../y"),
		"y/main.tf": calls("../x"),
		"z/main.tf": calls("./"),
	})
	want := []string{
		`a/child/main.tf:4: tf-lock: registry.terraform.io/hashicorp/random@3.7.2: the root module's lock a/.terraform.lock.hcl has no provider block for registry.terraform.io/hashicorp/random`,
		`a/child/main.tf:4: tf-lock: registry.terraform.io/hashicorp/random@3.7.2: the root module's lock b/.terraform.lock.hcl doesn't exist`,
		`x/main.tf:5: tf-module: ../y: a cycle of module calls: y leads back to x, which Terraform refuses`,
		`y/main.tf:5: tf-module: ../x: a cycle of module calls: x leads back to y, which Terraform refuses`,
		`z/main.tf:5: tf-module: ./: a cycle of module calls: z leads back to z, which Terraform refuses`,
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("lines =\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if n != 8 {
		t.Errorf("modules %d", n)
	}
	// Every lock's blocks are dated: a's aws, c's random and c/child's random.
	var got []string
	for _, o := range occs {
		if o.Kind == pin.Provider {
			got = append(got, o.Path)
		}
	}
	sort.Strings(got)
	if want := []string{"a/" + lockName, "c/" + lockName, "c/child/" + lockName}; !reflect.DeepEqual(got, want) {
		t.Errorf("dated locks %q", got)
	}
}
