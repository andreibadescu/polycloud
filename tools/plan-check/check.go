package plancheck

import (
	"bytes"
	"strings"
)

// checkContext is what the rules read: the contracts and their probes, the command line, the stack's stack.yaml,
// the run record, the plan, and the contracts of the provider families the plan uses (3.3, 3.8).
type checkContext struct {
	c        *contracts
	probes   *probes
	plan     *Plan
	stack    *Stack
	run      *RunRecord
	provider string // -stack's provider
	site     string // -site
	instance string // <site>-<stack>
	// accounts are contracts/accounts/<family>.yaml for each family with a contract that the plan uses.
	accounts map[string]*Accounts
	// linked are the Google Cloud projects this plan shows linked to the pinned billing account (3.8.3), once read.
	linked map[string]bool
}

// account returns a pinned value of a family's contract, and whether it is filled in. No value is compared with a
// contract that isn't filled in: that is its own finding (3.8.3).
func (cx *checkContext) account(family, fieldName string) (string, bool) {
	a := cx.accounts[family]
	if a == nil {
		return "", false
	}
	v, ok := a.Values[fieldName]
	return v, ok
}

// planRules run once per plan, in this order (3.8.1 to 3.8.3).
var planRules = []func(*checkContext, *findings) error{
	planLevelRules,
	configurationRules,
	instanceRules,
	providerRules,
}

// changeRule is a rule run on every checked change. A class rule compares with the instance and the run record, so
// it runs only when no instance finding exists (3.8).
type changeRule struct {
	class bool
	run   func(*checkContext, *Change, *findings) error
}

// changeRules are every rule of 3.8.3 to 3.8.9 that looks at one checked change, each in its own file:
// rules_plan.go (3.8.3), rules_marking.go (3.8.4, 3.8.5), rules_names.go (3.8.6) and rules_resources.go (3.8.7 to
// 3.8.9).
var changeRules = []changeRule{
	{false, billingAccountRule},   // 3.8.3
	{false, gcpProjectRule},       // 3.8.3
	{false, githubRepositoryRule}, // 3.8.3
	{false, markingRules},         // 3.8.4
	{true, classRules},            // 3.8.4's fallback names and 3.8.5
	{false, nameRules},            // 3.8.6
	{false, networkModeRule},      // 3.8.7
	{false, tagReplaceRule},       // 3.8.8
	{true, regionRule},            // 3.8.9
}

// runCheck is check mode (3.3): it reads stack.yaml, the run record, the plan and the contracts of the provider
// families the plan uses, runs every rule and writes the findings or the success line. repo, stack and site are
// checked already; stack is <provider>/<stack>.
func runCheck(repo, stack, site, runPath, planPath string, c *contracts, out *bytes.Buffer) (int, error) {
	if err := checkRegistry(c.rules); err != nil {
		return 2, err
	}
	provider, stackName, _ := strings.Cut(stack, "/")
	cx := &checkContext{c: c, probes: c.probes(), provider: provider, site: site, instance: site + "-" + stackName,
		accounts: map[string]*Accounts{}}
	var err error
	if cx.stack, err = loadStack(repo, stack, c.rules); err != nil {
		return 2, err
	}
	if cx.run, err = loadRunRecord(runPath, cx.instance); err != nil {
		return 2, err
	}
	if cx.plan, err = loadPlan(planPath, stack); err != nil {
		return 2, err
	}
	for _, family := range contractFamilies(cx.plan) {
		if cx.accounts[family], err = loadAccounts(repo, family); err != nil {
			return 2, err
		}
	}
	f := newFindings()
	if err := cx.check(f); err != nil {
		return 2, err
	}
	return f.report(out, cx.instance, cx.plan.checkedCount(), len(cx.plan.Providers)), nil
}

// check runs the plan rules, then every change rule on every checked change, class rules only when the instance
// rules found nothing (3.8).
func (cx *checkContext) check(f *findings) error {
	for _, rule := range planRules {
		if err := rule(cx, f); err != nil {
			return err
		}
	}
	classRulesRun := !f.has(ruleInstance)
	for _, ch := range cx.plan.Changes {
		if !ch.Checked {
			continue
		}
		for _, rule := range changeRules {
			if rule.class && !classRulesRun {
				continue
			}
			if err := rule.run(cx, ch, f); err != nil {
				return err
			}
		}
	}
	return nil
}
