package plancheck

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The stack the pre-init trees put their files in, and its lock and main files.
const (
	preinitStack = "infra/aws/bootstrap"
	preinitLock  = preinitStack + "/.terraform.lock.hcl"
	preinitMain  = preinitStack + "/main.tf"
)

// lockHeader is the comment Terraform writes at the top of every lock file.
const lockHeader = "# This file is maintained automatically by \"terraform init\".\n" +
	"# Manual edits may be lost in future updates.\n"

// lockBlock is one provider block as Terraform writes it [TF10], with made-up hashes.
func lockBlock(addr, version string) string {
	return "\nprovider \"" + addr + "\" {\n" +
		"  version     = \"" + version + "\"\n" +
		"  constraints = \"" + version + "\"\n" +
		"  hashes = [\n" +
		"    \"h1:" + strings.Repeat("A", 43) + "=\",\n" +
		"    \"zh:" + strings.Repeat("0", 64) + "\",\n" +
		"  ]\n" +
		"}\n"
}

// lockAWS is a lock file of one listed provider, as Terraform writes it.
var lockAWS = lockHeader + lockBlock("registry.terraform.io/hashicorp/aws", "6.74.0")

// mainAWS is a compliant configuration file.
const mainAWS = "provider \"aws\" {\n  region = \"us-east-1\"\n}\n"

// removedBlock holds a destroy-time local-exec in a removed block, which the configuration JSON never shows [TF8].
const removedBlock = "removed {\n" +
	"  from = aws_instance.zzcanaryzz\n" +
	"\n" +
	"  lifecycle {\n" +
	"    destroy = true\n" +
	"  }\n" +
	"\n" +
	"  provisioner \"local-exec\" {\n" +
	"    when    = destroy\n" +
	"    command = \"echo zzcanaryzz\"\n" +
	"  }\n" +
	"}\n"

// preinitRepo builds a repository in a temporary directory holding infra/ and files, each a repository path and its
// content.
func preinitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, infraDir), 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		writeFile(t, repo, rel, content)
	}
	return repo
}

// symlink makes the repository path rel a symbolic link to target.
func symlink(t *testing.T, repo, target, rel string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// preinitFinding is a finding line of the pre-init check.
func preinitFinding(path, rule, reason string) string {
	return "plan-check: preinit: " + path + ": " + rule + ": " + reason
}

func preinitFailed(n int) string { return fmt.Sprintf("plan-check: preinit: failed, findings: %d", n) }

func preinitOK(locks, configs int) string {
	return fmt.Sprintf("plan-check: preinit: ok, %d lock files and %d configuration files checked", locks, configs)
}

// expectPreinit runs -preinit on repo and checks the exit code, the exact lines on stdout, an empty stderr and that
// the canary isn't printed. It logs the lines.
func expectPreinit(t *testing.T, repo string, code int, want ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	got := Run([]string{"-repo", repo, "-preinit"}, &stdout, &stderr)
	wantOut := strings.Join(want, "\n") + "\n"
	if got != code || stdout.String() != wantOut || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d and %q", got, stdout.String(), stderr.String(), code, wantOut)
	}
	if strings.Contains(stdout.String()+stderr.String(), canary) {
		t.Errorf("output %q holds the canary", stdout.String()+stderr.String())
	}
	for _, l := range strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n") {
		t.Log(l)
	}
}

// TestPreinitRealRepository checks the real infra/: it passes, with its own count of lock and configuration files.
func TestPreinitRealRepository(t *testing.T) {
	locks, configs := 0, 0
	err := filepath.WalkDir(filepath.Join(repoRoot, infraDir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		switch {
		case d.IsDir() && name == ".terraform":
			return filepath.SkipDir
		case d.IsDir():
		case name == ".terraform.lock.hcl":
			locks++
		case strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tf.json"):
			configs++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	expectPreinit(t, repoRoot, 0, preinitOK(locks, configs))
}

func TestPreinitLockProvider(t *testing.T) {
	for _, addr := range []string{"registry.terraform.io/hashicorp/external", "registry.terraform.io/hashicorp/awscc"} {
		t.Run(strings.TrimPrefix(addr, "registry.terraform.io/"), func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{
				preinitLock: lockAWS + lockBlock(addr, "2.3.5-"+canary),
				preinitMain: mainAWS,
			})
			expectPreinit(t, repo, 1,
				preinitFinding(preinitLock, "lock-provider", "locks a provider outside plan-check's list"),
				preinitFailed(1))
		})
	}
	t.Run("every listed provider", func(t *testing.T) {
		lock := lockHeader
		for _, addr := range []string{"aws", "azurerm", "google", "google-beta", "random", "time"} {
			lock += lockBlock("registry.terraform.io/hashicorp/"+addr, "1.2.3")
		}
		lock += lockBlock("registry.terraform.io/integrations/github", "1.2.3")
		repo := preinitRepo(t, map[string]string{preinitLock: lock})
		expectPreinit(t, repo, 0, preinitOK(1, 0))
	})
	t.Run("no constraints", func(t *testing.T) {
		lock := strings.Replace(lockAWS, "  constraints = \"6.74.0\"\n", "", 1)
		repo := preinitRepo(t, map[string]string{preinitLock: lock})
		expectPreinit(t, repo, 0, preinitOK(1, 0))
	})
}

// TestPreinitLockForm checks that a line outside the forms Terraform writes stops the check at that line, so it can't
// hide a block.
func TestPreinitLockForm(t *testing.T) {
	aws := "provider \"registry.terraform.io/hashicorp/aws\" {\n"
	version := "  version     = \"6.74.0\"\n"
	cases := []struct {
		name, lock, line string // line is the offending line's text, whose first occurrence is reported
	}{
		{"a /* */ comment", strings.Replace(lockAWS, aws, "/* "+canary+" */\n"+aws, 1), "/* " + canary + " */"},
		{"a one-line block", lockHeader + "\n" + `provider "registry.terraform.io/hashicorp/aws" { version = "` +
			canary + `" }` + "\n", "provider \"registry.terraform.io/hashicorp/aws\" { "},
		{"an unquoted label", strings.Replace(lockAWS, aws, "provider registry.terraform.io/hashicorp/"+canary+" {\n", 1),
			"provider registry"},
		{"a ${ in a string", strings.Replace(lockAWS, version, "  version     = \"${"+canary+"}\"\n", 1), "  version"},
		{"an extra attribute", strings.Replace(lockAWS, version, version+"  "+canary+" = \"x\"\n", 1), "  " + canary},
		{"hashes before version", strings.Replace(lockAWS, version, "", 1), "  constraints"},
		{"a hash of another form", strings.Replace(lockAWS, "\"zh:", "\"zz:"+canary, 1), "    \"zz:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{preinitLock: c.lock})
			expectInputError(t, []string{"-repo", repo, "-preinit"},
				"plan-check: "+preinitLock+": line "+lineOf(t, c.lock, c.line, 0)+": not in the lock file form")
		})
	}
	t.Run("a block the file doesn't close", func(t *testing.T) {
		lock := strings.TrimSuffix(lockHeader+lockBlock("registry.terraform.io/hashicorp/aws", "1.0.0-"+canary), "}\n")
		repo := preinitRepo(t, map[string]string{preinitLock: lock})
		expectInputError(t, []string{"-repo", repo, "-preinit"},
			"plan-check: "+preinitLock+": line "+lineCount(lock, 0)+": not in the lock file form")
	})
}

func TestPreinitProvisioner(t *testing.T) {
	cases := []struct{ name, path, content string }{
		{"a local-exec in a removed block", preinitMain, removedBlock},
		{"an indented provisioner in a resource", preinitMain, "resource \"aws_instance\" \"" + canary + "\" {\n" +
			"  ami = \"x\"\n\n\t\tprovisioner \"remote-exec\" {\n    inline = [\"" + canary + "\"]\n  }\n}\n"},
		{"a .tf.json holding \"provisioner\"", preinitStack + "/main.tf.json",
			`{"resource": {"aws_instance": {"zzcanaryzz": {"provisioner": [{"local-exec": {"command": "zzcanaryzz"}}]}}}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{preinitLock: lockAWS, c.path: c.content})
			expectPreinit(t, repo, 1, preinitFinding(c.path, "provisioner-block", "holds a provisioner block"),
				preinitFailed(1))
		})
	}
}

// TestPreinitSkipped checks what the walk doesn't read: test files, which plan and apply don't load, and Terraform's
// data directories.
func TestPreinitSkipped(t *testing.T) {
	repo := preinitRepo(t, map[string]string{
		preinitLock: lockAWS,
		preinitMain: mainAWS,
		preinitStack + "/tests/destroy.tftest.hcl": removedBlock,
		preinitStack + "/.terraform/providers/.terraform.lock.hcl": lockHeader +
			lockBlock("registry.terraform.io/hashicorp/external", "2.3.5-"+canary),
		preinitStack + "/.terraform/modules/" + canary + "/main.tf": removedBlock,
	})
	symlink(t, repo, "../../../../modules", preinitStack+"/.terraform/modules/linked")
	expectPreinit(t, repo, 0, preinitOK(1, 1))
}

func TestPreinitSymlink(t *testing.T) {
	cases := []struct{ name, target, link string }{
		{"a link to a directory", "../../modules/" + canary, preinitStack + "/shared"},
		{"a link to a .tf file", "../../modules/" + canary + "/main.tf", preinitStack + "/shared.tf"},
		{"a link that names nothing", "../../" + canary, preinitStack + "/dangling"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{
				preinitLock:                            lockAWS,
				preinitMain:                            mainAWS,
				"infra/modules/" + canary + "/main.tf": mainAWS,
			})
			symlink(t, repo, c.target, c.link)
			expectPreinit(t, repo, 1, preinitFinding(c.link, "symlink", "is a symbolic link"), preinitFailed(1))
		})
	}
	t.Run("infra itself", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, repo, "elsewhere/main.tf", mainAWS)
		symlink(t, repo, "elsewhere", "infra")
		expectPreinit(t, repo, 1, preinitFinding("infra", "symlink", "is a symbolic link"), preinitFailed(1))
	})
}

func TestPreinitModuleSource(t *testing.T) {
	notLocal := "holds a module source that is not a local path under infra/"
	layout := "holds a module block in a layout plan-check doesn't read"
	jsonPath := preinitStack + "/main.tf.json"
	gitSource := "git::https://" + canary + ".example/m.git"
	cases := []struct {
		name, path, content, reason string // reason is "" when the file passes
	}{
		{"a registry source", preinitMain,
			"module \"" + canary + "\" {\n  source  = \"terraform-aws-modules/vpc/aws\"\n  version = \"6.0.0\"\n}\n", notLocal},
		{"a Git source", preinitMain, "module \"vpc\" {\n  source = \"git::https://" + canary + ".example/m.git\"\n}\n",
			notLocal},
		{"a local source outside infra/", preinitMain, "module \"" + canary + "\" {\n  source = \"../../../tools/x\"\n}\n",
			notLocal},
		{"a template in a local source", preinitMain, "module \"x\" {\n  source = \"./${" + canary + "}\"\n}\n", notLocal},
		{"a .tf.json registry source", jsonPath,
			`{"module": {"zzcanaryzz": {"source": "terraform-aws-modules/vpc/aws", "version": "6.0.0"}}}`, notLocal},
		{"a .tf.json local source outside infra/", jsonPath, `{"module": {"zzcanaryzz": {"source": "../../../tools/x"}}}`,
			notLocal},
		{"a one-line module block", preinitMain, "module \"x\" { source = \"./" + canary + "\" }\n", layout},
		{"a module block with no source line", preinitMain, "module \"" + canary + "\" {\n  version = \"1.0.0\"\n}\n",
			layout},
		{"an indented module block", preinitMain, "  module \"x\" {\n    source = \"./" + canary + "\"\n  }\n", layout},
		{"a .tf.json module list", jsonPath, `{"module": [{"zzcanaryzz": {"source": "` + gitSource + `"}}]}`, layout},
		{"a .tf.json list of module bodies", jsonPath, `{"module": {"zzcanaryzz": [{"source": "` + gitSource + `"}]}}`,
			layout},
		{"a .tf.json module without a string source", jsonPath, `{"module": {"zzcanaryzz": {"source": ["./a"]}}}`, layout},
		{"required_providers' source", preinitStack + "/versions.tf", "terraform {\n  required_providers {\n" +
			"    aws = {\n      source  = \"hashicorp/aws\"\n      version = \"6.74.0\"\n    }\n  }\n}\n", ""},
		{"module.naming in a depends_on list", preinitMain, "resource \"aws_s3_bucket\" \"x\" {\n  bucket = \"b\"\n\n" +
			"  depends_on = [\n    module.naming,\n  ]\n}\n", ""},
		{"an aws_s3_object's source", preinitMain, "resource \"aws_s3_object\" \"x\" {\n  bucket = \"b\"\n" +
			"  key    = \"k\"\n  source = \"x\"\n}\n", ""},
		{"a local source under infra/", preinitMain, "module \"naming\" {\n  source   = \"../../modules/naming\"\n" +
			"  for_each = toset([\"a\"])\n}\n", ""},
		{"a .tf.json local source under infra/", jsonPath, `{"module": {"naming": {"source": "../../modules/naming"}}}`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{preinitLock: lockAWS, c.path: c.content})
			if c.reason == "" {
				expectPreinit(t, repo, 0, preinitOK(1, 1))
				return
			}
			expectPreinit(t, repo, 1, preinitFinding(c.path, "module-source", c.reason), preinitFailed(1))
		})
	}
	t.Run("a .tf.json whose root is an array", func(t *testing.T) {
		repo := preinitRepo(t, map[string]string{preinitLock: lockAWS, jsonPath: `[{"module": {"a": {"source": "` +
			gitSource + `"}}}, {"module": {"b": {"source": "./b"}}}]`})
		expectInputError(t, []string{"-repo", repo, "-preinit"}, "plan-check: "+jsonPath+": is not a JSON object")
	})
}

// TestPreinitDuplicateKey checks that a key repeated in one JSON object, at any level, is a finding: encoding/json
// keeps only the last, which here is always the harmless one, while HCL reads every repeat.
func TestPreinitDuplicateKey(t *testing.T) {
	jsonPath := preinitStack + "/main.tf.json"
	gitSource := "git::https://" + canary + ".example/m.git"
	cases := []struct {
		name, content string
		repeated      bool
	}{
		{"two top-level module keys", `{"module": {"a": {"source": "` + gitSource + `"}}, ` +
			`"module": {"b": {"source": "./b"}}}`, true},
		{"two source keys in one module object", `{"module": {"a": {"source": "` + gitSource + `", ` +
			`"source": "./a"}}}`, true},
		{"module and an escaped modul\\u0065", `{"module": {"a": {"source": "` + gitSource + `"}}, ` +
			`"modul\u0065": {"b": {"source": "./b"}}}`, true},
		{"a key repeated in a resource", `{"resource": {"aws_s3_bucket": {"x": {"bucket": "` + canary + `", ` +
			`"bucket": "b"}}}}`, true},
		{"a key repeated in an object in an array", `{"locals": [{"a": "` + canary + `", "a": "b"}]}`, true},
		{"one key in sibling objects", `{"module": {"a": {"source": "./a"}, "b": {"source": "./b"}}}`, false},
		{"keys that differ in case", `{"module": {"a": {"source": "./a", "Source": "./b"}}}`, false},
		{"a number too big for a float64", `{"locals": {"a": 1e400}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := preinitRepo(t, map[string]string{preinitLock: lockAWS, jsonPath: c.content})
			if !c.repeated {
				expectPreinit(t, repo, 0, preinitOK(1, 1))
				return
			}
			expectPreinit(t, repo, 1,
				preinitFinding(jsonPath, "duplicate-key", "holds a key repeated in one JSON object"), preinitFailed(1))
		})
	}
}

// TestPreinitOutput checks that findings from several files are sorted in byte order and de-duplicated.
func TestPreinitOutput(t *testing.T) {
	repo := preinitRepo(t, map[string]string{
		preinitLock: lockAWS + lockBlock("registry.terraform.io/hashicorp/external", "2.3.5") +
			lockBlock("registry.terraform.io/hashicorp/http", "3.5.0"),
		preinitMain: removedBlock + "\n" + removedBlock,
		"infra/azure/account/main.tf": "module \"" + canary + "\" {\n  source = \"hashicorp/consul/aws\"\n}\n" +
			"module \"y\" {\n  source = \"git::https://example.com/m.git\"\n}\n",
	})
	symlink(t, repo, "../aws", "infra/gcp/link")
	expectPreinit(t, repo, 1,
		preinitFinding(preinitLock, "lock-provider", "locks a provider outside plan-check's list"),
		preinitFinding(preinitMain, "provisioner-block", "holds a provisioner block"),
		preinitFinding("infra/azure/account/main.tf", "module-source",
			"holds a module source that is not a local path under infra/"),
		preinitFinding("infra/gcp/link", "symlink", "is a symbolic link"),
		preinitFailed(4))
}
