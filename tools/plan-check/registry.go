package plancheck

import "strings"

// plan-check's own fixed tables (3.9), each with its source. A fast-path change to rules.yaml, a new fallback type or
// a new provider changes them too (3.15).

// genericType is rules.yaml's rule for names of no particular resource type, so it has no name attribute.
const genericType = "generic"

// nameAttributes maps every rules.yaml type but generic to the attribute that holds its name: naming-tags 3.15's
// harness arguments. checkRegistry refuses a rules.yaml type without an entry.
var nameAttributes = map[string]string{
	"aws_lb":              "name",
	"aws_lb_target_group": "name",
	"aws_iam_role":        "name",
	"aws_iam_user":        "name",
	"aws_s3_bucket":       "bucket",

	"azurerm_storage_account":                     "name",
	"azurerm_key_vault":                           "name",
	"azurerm_container_registry":                  "name",
	"azurerm_resource_group":                      "name",
	"azurerm_kubernetes_cluster":                  "name",
	"azurerm_kubernetes_cluster_node_pool":        "name",
	"azurerm_consumption_budget_subscription":     "name",
	"azurerm_subscription_cost_management_export": "name",

	"google_container_cluster":       "name",
	"google_storage_bucket":          "name",
	"google_project":                 "project_id",
	"google_service_account":         "account_id",
	"google_project_iam_custom_role": "role_id",
	"google_bigquery_dataset":        "dataset_id",
	"google_billing_budget":          "display_name",
}

// unnamedTypes are cloud types whose configured name isn't a lab name: a role assignment's is a GUID, a provider
// registration's a provider namespace.
var unnamedTypes = map[string]bool{
	"azurerm_role_assignment":                true,
	"azurerm_resource_provider_registration": true,
}

// descriptionTypes keep their marking in description (design 3.4): the Google Cloud networking types, whose Cloud
// NAT has no description and is covered by its router (naming-tags section 9 item 12), and Azure role assignments and
// custom role definitions.
var descriptionTypes = map[string]bool{
	"google_compute_network":    true,
	"google_compute_subnetwork": true,
	"google_compute_firewall":   true,
	"google_compute_route":      true,
	"google_compute_router":     true,
	"azurerm_role_assignment":   true,
	"azurerm_role_definition":   true,
}

// metadataTypes keep their marking in metadata (design 3.4): Azure policy assignments.
var metadataTypes = map[string]bool{
	"azurerm_subscription_policy_assignment":     true,
	"azurerm_resource_group_policy_assignment":   true,
	"azurerm_management_group_policy_assignment": true,
	"azurerm_resource_policy_assignment":         true,
}

// Attributes the rules read (3.8.3 to 3.8.9).
const (
	attrTags            = "tags"
	attrTagsAll         = "tags_all"
	attrLabels          = "labels"
	attrResourceLabels  = "resource_labels"
	attrTerraformLabels = "terraform_labels"
	attrEffectiveLabels = "effective_labels"
	attrDescription     = "description"
	attrMetadata        = "metadata"
	attrBillingAccount  = "billing_account"
	attrBillingAcctID   = "billing_account_id"
	attrProject         = "project"
	attrProjectID       = "project_id"
	attrRepository      = "repository"
	attrName            = "name"
	attrRegion          = "region"
	attrZone            = "zone"
	attrLocation        = "location"
)

// tagAttributes are the attributes that hold a tag map (3.8.4, 3.8.8).
var tagAttributes = []string{
	attrTags, attrTagsAll, attrLabels, attrResourceLabels, attrTerraformLabels, attrEffectiveLabels,
}

// Pin arguments (3.8.3).
const (
	argAllowedAccountIDs = "allowed_account_ids"
	argTenantID          = "tenant_id"
	argSubscriptionID    = "subscription_id"
	argAttributionLabel  = "add_terraform_attribution_label"
	argOwner             = "owner"
	// customEndpointSuffix ends every Google Cloud argument that sends the OAuth token to the host it names [G3].
	customEndpointSuffix = "_custom_endpoint"
)

// refusedArgs are the arguments each family's provider configuration may not set, since each sends a sign-in or a
// token elsewhere, reaches another tenant or account, turns off TLS verification or writes API responses to disk
// (3.8.3; owner decision 4). Each gives "<arg> is set".
var refusedArgs = map[string][]string{
	familyAWS:    {"insecure"},
	familyAzure:  {"auxiliary_tenant_ids", "metadata_host", "environment", "oidc_request_url", "msi_endpoint"},
	familyGCP:    {"universe_domain"},
	familyGitHub: {"organization", "base_url", "insecure", "cache_path"},
}

// The GitHub constants (owner decision 2.2): the user account that owns the repository, and the repository. A
// transfer or rename changes these, POLYCLOUD_REPOSITORY in make/containers.mk and the module path in go.mod.
const (
	githubOwner      = "andreibadescu"
	githubRepository = "polycloud"
)

// Provider families (3.8.3). The first three have a contract in contracts/accounts/, named after the family.
const (
	familyAWS    = "aws"
	familyAzure  = "azure"
	familyGCP    = "gcp"
	familyGitHub = "github"
)

// contractFamilyOrder is the families with a contract, in the order plan-check reads them.
var contractFamilyOrder = []string{familyAWS, familyAzure, familyGCP}

// provider is an entry of plan-check's provider list: deny by default, so a provider not listed here can't pass by
// being unknown (3.8.3, C11).
type provider struct {
	fullName, family, why string
}

// providers is the list of 3.9. Off it on purpose: hashicorp/external (runs a program during the plan),
// hashicorp/local (reads and writes files, and runs programs through its action), hashicorp/http (requests during
// the plan), hashicorp/null (exists for provisioners), and hashicorp/awscc and azure/azapi (reach a cloud past the
// families' pins). An entry is added by a fast-path change, with security-engineer consulted.
var providers = []provider{
	{"registry.terraform.io/hashicorp/aws", familyAWS, "pinned to the account"},
	{"registry.terraform.io/hashicorp/azurerm", familyAzure, "pinned to the tenant and subscription"},
	{"registry.terraform.io/hashicorp/google", familyGCP,
		"attribution label off; projects linked to the pinned billing account; regions"},
	{"registry.terraform.io/hashicorp/google-beta", familyGCP,
		"attribution label off; projects linked to the pinned billing account; regions"},
	{"registry.terraform.io/integrations/github", familyGitHub, "pinned to the owner and repository"},
	{"registry.terraform.io/hashicorp/random", "", "makes values inside Terraform; no network, files or programs"},
	{"registry.terraform.io/hashicorp/time", "", "timestamps and waits inside Terraform; no network, files or programs"},
	{"terraform.io/builtin/terraform", "",
		"built into Terraform, so never in a lock file: terraform_data; terraform_remote_state is refused by remote-state"},
}

// familyPrefixes maps the type prefix of each family to it.
var familyPrefixes = []struct{ prefix, family string }{
	{"aws_", familyAWS}, {"azurerm_", familyAzure}, {"google_", familyGCP}, {"github_", familyGitHub},
}

// providerAllowed reports a provider address on the list.
func providerAllowed(fullName string) bool {
	for _, p := range providers {
		if p.fullName == fullName {
			return true
		}
	}
	return false
}

// providerFamily is the family of a provider on the list, or "" for a utility or a provider off the list.
func providerFamily(fullName string) string {
	for _, p := range providers {
		if p.fullName == fullName {
			return p.family
		}
	}
	return ""
}

// typeFamily is the family a resource type belongs to by its prefix, or "".
func typeFamily(t string) string {
	for _, p := range familyPrefixes {
		if strings.HasPrefix(t, p.prefix) {
			return p.family
		}
	}
	return ""
}

// checkRegistry refuses a rules.yaml with a type the registry has no name attribute for, so a fast-path addition to
// rules.yaml also adds its attribute here (3.9).
func checkRegistry(r *Rules) error {
	for _, t := range r.TypeNames {
		if _, ok := nameAttributes[t]; !ok && t != genericType {
			return contractError(pathRules, "types", "holds a type without a name attribute in plan-check's registry")
		}
	}
	return nil
}
