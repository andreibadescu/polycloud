package plancheck

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// Rule IDs (3.8), in the order of 3.10's reason table.
const (
	rulePlanErrored        = "plan-errored"
	rulePlanIncomplete     = "plan-incomplete"
	ruleAction             = "action"
	ruleActionInvocation   = "action-invocation"
	ruleProvisioner        = "provisioner"
	ruleExternalData       = "external-data"
	ruleRemoteState        = "remote-state"
	ruleModuleSource       = "module-source"
	ruleInstance           = "instance"
	ruleProviderDenied     = "provider-denied"
	ruleProviderFamily     = "provider-family"
	ruleProviderKey        = "provider-key"
	ruleProviderPin        = "provider-pin"
	ruleBillingAccount     = "billing-account"
	ruleGCPProject         = "gcp-project"
	ruleGitHubRepository   = "github-repository"
	ruleTagsMissing        = "tags-missing"
	ruleTagsUnknown        = "tags-unknown"
	ruleTagKey             = "tag-key"
	ruleLabelExternal      = "label-external"
	ruleTagValue           = "tag-value"
	ruleMarkingMissing     = "marking-missing"
	ruleStackMismatch      = "stack-mismatch"
	ruleSiteMismatch       = "site-mismatch"
	rulePackageMismatch    = "package-mismatch"
	ruleSessionMismatch    = "session-mismatch"
	ruleIdleInSession      = "idle-in-session"
	ruleExpiryInPersistent = "expiry-in-persistent"
	ruleExpiryRecord       = "expiry-record"
	ruleExpiryCap          = "expiry-cap"
	ruleName               = "name"
	ruleNameUnknown        = "name-unknown"
	ruleGCPNetworkMode     = "gcp-network-mode"
	ruleTagReplace         = "tag-replace"
	ruleGCPRegion          = "gcp-region"
)

// reason is one reason of 3.10's table with its rule. Rules build findings only from the reasons below, whose
// placeholders take only closed lists and values that aren't attribute values: an attribute, key, argument, field,
// type or form name from plan-check's own tables, a number, the command line's instance, site and provider, a run
// kind or stack class its reader checked, and the run record's id and package once 3.8.2 has checked them.
type reason struct{ rule, text string }

// Subjects that aren't addresses (3.10).
const (
	subjectPlan      = "plan"
	subjectRunRecord = "run record"
	subjectStack     = "stack.yaml"
)

// subjectProviderConfig is a provider configuration's subject.
func subjectProviderConfig(key string) string { return "provider_config " + key }

// Plan-level and configuration rules (3.8.1).
var (
	reasonPlanErrored      = reason{rulePlanErrored, "the plan reports an error"}
	reasonPlanIncomplete   = reason{rulePlanIncomplete, "the plan is incomplete or defers changes"}
	reasonUnknownAction    = reason{ruleAction, "unknown planned action"}
	reasonActionInvocation = reason{ruleActionInvocation, "the plan invokes an action"}
	reasonExternalData     = reason{ruleExternalData, "the external data source runs a local program"}
	reasonRemoteState      = reason{ruleRemoteState, "terraform_remote_state reads another instance's state"}
	reasonModuleSource     = reason{ruleModuleSource, "the module source is not a local path under infra/"}
)

// reasonProvisioner names the provisioner type when it is one of the three Terraform has.
func reasonProvisioner(t string) reason {
	switch t {
	case "local-exec", "remote-exec", "file":
		return reason{ruleProvisioner, "has a " + t + " provisioner"}
	}
	return reason{ruleProvisioner, "has a provisioner of another type"}
}

// Instance rules (3.8.2).
var (
	reasonInstanceClass   = reason{ruleInstance, "class is not the run record's"}
	reasonInstancePackage = reason{ruleInstance, "package is not the run record's"}
)

func reasonInstanceKind(kind, class string) reason {
	return reason{ruleInstance, "a " + kind + " run can't apply a " + class + " stack"}
}

func reasonInstanceMissing(instance string) reason {
	return reason{ruleInstance, instance + " is missing from its instances"}
}

func reasonInstanceProvider(provider string) reason {
	return reason{ruleInstance, "provider is not " + provider}
}

func reasonInstanceSites(site string) reason {
	return reason{ruleInstance, "sites don't include " + site}
}

func reasonInstanceField(field string) reason {
	return reason{ruleInstance, field + " is missing or malformed"}
}

// Providers and pins (3.8.3).
var (
	reasonProviderDenied   = reason{ruleProviderDenied, "uses a provider outside plan-check's list"}
	reasonProviderFamily   = reason{ruleProviderFamily, "uses a provider outside its type's family"}
	reasonProviderKey      = reason{ruleProviderKey, "uses a provider configuration missing from provider_config"}
	reasonNotOwner         = reason{ruleProviderPin, "owner is not the repository's owner"}
	reasonCustomEndpoint   = reason{ruleProviderPin, "a custom endpoint argument is set"}
	reasonAttributionLabel = reason{ruleProviderPin, argAttributionLabel + " is not the constant false"}
	reasonNotScoped        = reason{ruleGitHubRepository, "is not scoped to a repository by name"}
)

func reasonPinNotSet(arg string) reason { return reason{ruleProviderPin, arg + " is not set"} }

func reasonPinNotLiteral(arg string) reason {
	return reason{ruleProviderPin, arg + " is not a literal"}
}

// reasonPinNotValue is for an argument compared with contracts/accounts/<family>.yaml.
func reasonPinNotValue(arg, family string) reason {
	return reason{ruleProviderPin, arg + " is not the value in " + accountsPath(family)}
}

func reasonPinSet(arg string) reason { return reason{ruleProviderPin, arg + " is set"} }

func reasonNotFilledIn(field string) reason {
	return reason{ruleProviderPin, field + " is not filled in"}
}

func reasonBillingNotSet(attr string) reason { return reason{ruleBillingAccount, attr + " is not set"} }

func reasonBillingUnknown(attr string) reason {
	return reason{ruleBillingAccount, attr + " is unknown at plan time"}
}

func reasonBillingNotValue(attr string) reason {
	return reason{ruleBillingAccount, attr + " is not the value in " + accountsPath(familyGCP)}
}

func reasonProjectUnknown(attr string) reason {
	return reason{ruleGCPProject, attr + " is unknown at plan time"}
}

func reasonProjectNotLinked(attr string) reason {
	return reason{ruleGCPProject, attr + " is not a project linked to the pinned billing account"}
}

func reasonNotPolycloud(attr string) reason {
	return reason{ruleGitHubRepository, attr + " is not polycloud"}
}

func reasonRepositoryUnknown(attr string) reason {
	return reason{ruleGitHubRepository, attr + " is unknown at plan time"}
}

// Markings (3.8.4). keys are tag key names, joined in the order given: tag_keys order, then scope.
func reasonTagsMissing(attr string, keys []string) reason {
	return reason{ruleTagsMissing, attr + " lacks " + strings.Join(keys, ", ")}
}

func reasonTagsUnknown(attr string) reason {
	return reason{ruleTagsUnknown, attr + " is unknown at plan time"}
}

func reasonTagKeyOutside(attr string) reason {
	return reason{ruleTagKey, attr + " holds a key outside the lab's keys"}
}

func reasonTagKeyName(attr string) reason {
	return reason{ruleTagKey, attr + " holds Name, allowed on AWS types only"}
}

func reasonTagKeyScope(attr string) reason {
	return reason{ruleTagKey, attr + " holds scope, allowed on google_project only"}
}

var reasonLabelExternal = reason{ruleLabelExternal,
	attrEffectiveLabels + " holds a label outside " + attrTerraformLabels}

func reasonTagValue(attr, key string) reason {
	return reason{ruleTagValue, attr + " " + key + " is not valid"}
}

func reasonMarkingNotSet(attr string) reason { return reason{ruleMarkingMissing, attr + " is not set"} }

func reasonMarkingEncoding(attr string) reason {
	return reason{ruleMarkingMissing, attr + " is not the lab's description encoding"}
}

var reasonMetadataNotObject = reason{ruleMarkingMissing, attrMetadata + " is not a JSON object"}

// Classes and expiry (3.8.5).
func reasonStackMismatch(attr, instance string) reason {
	return reason{ruleStackMismatch, attr + " stack is not " + instance}
}

// reasonFallbackStack is for a fallback name that doesn't decode to the instance.
func reasonFallbackStack(attr, instance string) reason {
	return reason{ruleStackMismatch, attr + " doesn't carry " + instance}
}

func reasonSiteMismatch(attr, site string) reason {
	return reason{ruleSiteMismatch, attr + " site is not " + site}
}

func reasonPackageMismatch(attr, pkg string) reason {
	return reason{rulePackageMismatch, attr + " package is not " + pkg}
}

func reasonSessionNotID(attr, id string) reason {
	return reason{ruleSessionMismatch, attr + " session is not " + id}
}

func reasonSessionNotPersistent(attr string) reason {
	return reason{ruleSessionMismatch, attr + " session is not persistent"}
}

func reasonIdleInSession(attr string) reason {
	return reason{ruleIdleInSession, attr + " expires is idle in a session stack"}
}

func reasonExpiryInPersistent(attr, class string) reason {
	return reason{ruleExpiryInPersistent, attr + " expires is not idle in a " + class + " stack"}
}

func reasonExpiryRecord(attr string) reason {
	return reason{ruleExpiryRecord, attr + " expires is not the run record's expires_at"}
}

func reasonExpiryCap(attr string) reason {
	return reason{ruleExpiryCap, attr + " expires is past the cost policy's cap"}
}

// Names (3.8.6). attr is a name attribute, or "<map> Name" for the AWS Name tag.
func reasonNameForm(attr, form, typ string) reason {
	return reason{ruleName, attr + " is not in the " + form + " form for " + typ}
}

func reasonNamePrefix(attr string) reason {
	return reason{ruleName, attr + " doesn't start with pc and a site"}
}

func reasonNameProvider(attr string) reason {
	return reason{ruleName, attr + " names a site of another provider"}
}

func reasonNameLong(attr string, n int, typ string) reason {
	return reason{ruleName, fmt.Sprintf("%s is longer than %d for %s", attr, n, typ)}
}

func reasonNameShort(attr string, n int, typ string) reason {
	return reason{ruleName, fmt.Sprintf("%s is shorter than %d for %s", attr, n, typ)}
}

func reasonNameForbidden(attr, typ string) reason {
	return reason{ruleName, attr + " holds a substring " + typ + " forbids"}
}

func reasonNameS3(attr string) reason {
	return reason{ruleName, attr + " is not in this account's S3 namespace for its site's region"}
}

func reasonNameResourceGroup(attr, instance string) reason {
	return reason{ruleName, attr + " is not pc-" + instance}
}

func reasonAKSNodeGroup(n int) reason {
	return reason{ruleName, fmt.Sprintf("the AKS node resource group is longer than %d", n)}
}

func reasonNameNotSet(attr string) reason { return reason{ruleNameUnknown, attr + " is not set"} }

func reasonNameUnknown(attr string) reason {
	return reason{ruleNameUnknown, attr + " is unknown at plan time"}
}

// Google Cloud network mode, tag-only replacement and regions (3.8.7 to 3.8.9).
var (
	reasonNetworkMode = reason{ruleGCPNetworkMode, "auto_create_subnetworks is not false"}
	reasonTagReplace  = reason{ruleTagReplace, "replaced only because of a tag change"}
)

func reasonRegionOutside(attr string) reason {
	return reason{ruleGCPRegion, attr + " is outside the lab's Google Cloud regions"}
}

func reasonRegionUnknown(attr string) reason {
	return reason{ruleGCPRegion, attr + " is unknown at plan time"}
}

// findings are the findings of one check: "<subject>: <rule>: <reason>" lines, de-duplicated.
type findings struct {
	lines map[string]bool
	rules map[string]bool
}

func newFindings() *findings { return &findings{lines: map[string]bool{}, rules: map[string]bool{}} }

// add records a finding about subject: an address, a provider configuration or a fixed subject (3.10).
func (f *findings) add(subject string, r reason) {
	f.lines[subject+": "+r.rule+": "+r.text] = true
	f.rules[r.rule] = true
}

// has reports a finding of rule.
func (f *findings) has(rule string) bool { return f.rules[rule] }

// report writes the findings sorted in byte order and the summary, or the success line, and returns the exit code
// (3.10). changes is the number of checked resource changes and providers that of provider configurations.
func (f *findings) report(out *bytes.Buffer, instance string, changes, providers int) int {
	if len(f.lines) == 0 {
		fmt.Fprintf(out, "plan-check: %s: ok, %d resource changes and %d provider configurations checked\n",
			instance, changes, providers)
		return 0
	}
	lines := make([]string, 0, len(f.lines))
	for l := range f.lines {
		lines = append(lines, l)
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Fprintf(out, "plan-check: %s: %s\n", instance, l)
	}
	fmt.Fprintf(out, "plan-check: %s: failed, findings: %d\n", instance, len(lines))
	return 1
}
