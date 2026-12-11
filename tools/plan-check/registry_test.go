package plancheck

import (
	"regexp"
	"testing"
)

func TestRegistryNames(t *testing.T) {
	r := realContracts(t).rules
	if err := checkRegistry(r); err != nil {
		t.Errorf("the real rules.yaml: %v", err)
	}
	listed := map[string]bool{}
	for _, typ := range r.TypeNames {
		listed[typ] = true
		if _, ok := nameAttributes[typ]; !ok && typ != genericType {
			t.Errorf("%s has no name attribute", typ)
		}
	}
	for typ := range nameAttributes {
		if !listed[typ] {
			t.Errorf("the registry names %s, which rules.yaml doesn't list", typ)
		}
	}

	// A rules.yaml with a type the registry doesn't know is refused.
	repo := testRepo(t, nil)
	writeFile(t, repo, pathRules, readRepo(t, pathRules)+"  aws_vpc:\n    form: hyphen\n    max: 32\n")
	expectInputError(t, []string{"-repo", repo, "-stack", "aws/network", "-site", "aws1", "-run",
		"testdata/runs/session.yaml", "testdata/plans/aws-network.json"},
		"plan-check: infra/modules/naming/rules.yaml: types holds a type without a name attribute in plan-check's registry",
		"testdata/runs/session.yaml", "testdata/plans/aws-network.json")
}

func TestRegistryProviders(t *testing.T) {
	address := regexp.MustCompile(`^registry\.terraform\.io/[a-z0-9-]+/[a-z0-9-]+$`)
	for _, p := range providers {
		if !address.MatchString(p.fullName) && p.fullName != "terraform.io/builtin/terraform" {
			t.Errorf("%s isn't a provider address", p.fullName)
		}
		if p.why == "" {
			t.Errorf("%s has no reason to be on the list", p.fullName)
		}
	}
	for _, off := range []string{"hashicorp/external", "hashicorp/local", "hashicorp/http", "hashicorp/null",
		"hashicorp/awscc", "azure/azapi"} {
		if providerAllowed("registry.terraform.io/" + off) {
			t.Errorf("%s is on the list", off)
		}
	}
	families := map[string][]string{
		familyAWS:    {"registry.terraform.io/hashicorp/aws"},
		familyAzure:  {"registry.terraform.io/hashicorp/azurerm"},
		familyGCP:    {"registry.terraform.io/hashicorp/google", "registry.terraform.io/hashicorp/google-beta"},
		familyGitHub: {"registry.terraform.io/integrations/github"},
	}
	for prefix, family := range map[string]string{"aws_": familyAWS, "azurerm_": familyAzure, "google_": familyGCP,
		"github_": familyGitHub} {
		if got := typeFamily(prefix + "x"); got != family {
			t.Errorf("%sx is in family %q, want %s", prefix, got, family)
		}
		var got []string
		for _, p := range providers {
			if p.family == family {
				got = append(got, p.fullName)
			}
		}
		if len(got) != len(families[family]) {
			t.Errorf("family %s has providers %q, want %q", family, got, families[family])
		}
		for i := range got {
			if i < len(families[family]) && got[i] != families[family][i] {
				t.Errorf("family %s has providers %q, want %q", family, got, families[family])
			}
		}
	}
	for _, typ := range []string{"terraform_data", "random_id", "time_sleep", "awscc_s3_bucket", "azapi_resource"} {
		if f := typeFamily(typ); f != "" {
			t.Errorf("%s is in family %q", typ, f)
		}
	}
}
