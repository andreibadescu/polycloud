package plancheck

import (
	"strings"
	"time"
)

// planLevelRules are plan-errored, plan-incomplete, action and action-invocation (3.8.1).
func planLevelRules(cx *checkContext, f *findings) error {
	p := cx.plan
	if p.Errored {
		f.add(subjectPlan, reasonPlanErrored)
	}
	if !p.Complete || p.Deferred {
		f.add(subjectPlan, reasonPlanIncomplete)
	}
	for _, ch := range p.Changes {
		if ch.Mode == modeManaged && !ch.ActionOK {
			f.add(ch.Address, reasonUnknownAction)
		}
	}
	// Terraform 1.14 actions run provider code at apply outside the resource model [TF5][TF6].
	for _, inv := range p.Invocations {
		f.add(inv.Address, reasonActionInvocation)
	}
	return nil
}

// configurationRules are provisioner, external-data, remote-state and module-source, on every module (3.8.1).
func configurationRules(cx *checkContext, f *findings) error {
	for _, r := range cx.plan.Resources {
		for _, t := range r.Provisioners {
			f.add(r.Address, reasonProvisioner(t))
		}
		if r.Mode != modeData {
			continue
		}
		switch r.Type {
		case "external":
			f.add(r.Address, reasonExternalData)
		case "terraform_remote_state":
			f.add(r.Address, reasonRemoteState)
		}
	}
	for _, m := range cx.plan.Modules {
		if !m.SourceOK {
			f.add(m.Path, reasonModuleSource)
		}
	}
	return nil
}

// instanceRules compare the instance, stack.yaml and the run record (3.8.2). The first two checks stop the rest.
func instanceRules(cx *checkContext, f *findings) error {
	run, st := cx.run, cx.stack
	// destroy and close runs apply nothing (design 3.7); a session run applies session stacks, a create run the rest.
	if run.Kind == "session" && st.Class != "session" || run.Kind == "create" && st.Class == "session" ||
		run.Kind != "session" && run.Kind != "create" {
		f.add(subjectRunRecord, reasonInstanceKind(run.Kind, st.Class))
		return nil
	}
	if !run.Listed {
		f.add(subjectRunRecord, reasonInstanceMissing(cx.instance))
		return nil
	}
	if run.Class == nil || *run.Class != st.Class {
		f.add(subjectStack, reasonInstanceClass)
	}
	if run.Package == nil || *run.Package != st.Package {
		f.add(subjectStack, reasonInstancePackage)
	}
	if st.Provider != cx.provider {
		f.add(subjectStack, reasonInstanceProvider(cx.provider))
	}
	listed := false
	for _, s := range st.Sites {
		listed = listed || s == cx.site
	}
	if !listed {
		f.add(subjectStack, reasonInstanceSites(cx.site))
	}
	if st.Class != "session" {
		return nil
	}
	if run.ID == nil || !cx.c.rules.Patterns["session_id"].MatchString(*run.ID) {
		f.add(subjectRunRecord, reasonInstanceField("id"))
	}
	for _, t := range []struct {
		field string
		value *string
	}{{"started_at", run.StartedAt}, {"planned_end", run.PlannedEnd}, {"expires_at", run.ExpiresAt}} {
		if !utcTime(t.value) {
			f.add(subjectRunRecord, reasonInstanceField(t.field))
		}
	}
	return nil
}

// utcTime reports an RFC 3339 time in UTC with a Z (3.5).
func utcTime(s *string) bool {
	if s == nil || !strings.HasSuffix(*s, "Z") {
		return false
	}
	_, err := time.Parse(time.RFC3339, *s)
	return err == nil
}

// contractFamilies are the families with a contract that the plan uses: a provider configuration of the family, or
// a resource change of its types (3.8.3), in contractFamilyOrder.
func contractFamilies(p *Plan) []string {
	used := map[string]bool{}
	for _, pc := range p.Providers {
		used[providerFamily(pc.FullName)] = true
	}
	for _, ch := range p.Changes {
		used[typeFamily(ch.Type)] = true
	}
	var out []string
	for _, family := range contractFamilyOrder {
		if used[family] {
			out = append(out, family)
		}
	}
	return out
}

// providerRules are provider-denied, provider-family, provider-key and provider-pin (3.8.3).
func providerRules(cx *checkContext, f *findings) error {
	p := cx.plan
	for _, key := range p.ProviderKeys {
		pc := p.Providers[key]
		subject := subjectProviderConfig(key)
		if !providerAllowed(pc.FullName) {
			f.add(subject, reasonProviderDenied)
		}
		if err := cx.pinRules(pc, subject, f); err != nil {
			return err
		}
	}
	// Every resource change, of any mode and action, since a delete or a deferred read runs the provider too; but no
	// other rule looks at a managed change whose action list is unknown (3.7).
	for _, ch := range p.Changes {
		if ch.Mode == modeManaged && !ch.ActionOK {
			continue
		}
		if !providerAllowed(ch.ProviderName) {
			f.add(ch.Address, reasonProviderDenied)
		}
		if family := typeFamily(ch.Type); family != "" && providerFamily(ch.ProviderName) != family {
			f.add(ch.Address, reasonProviderFamily)
		}
	}
	for _, inv := range p.Invocations {
		if !providerAllowed(inv.ProviderName) {
			f.add(inv.Address, reasonProviderDenied)
		}
	}
	// Configuration resources, data sources read during the plan included, which have no resource change.
	for _, r := range p.Resources {
		pc, ok := p.Providers[r.ProviderConfigKey]
		if !ok {
			f.add(r.Address, reasonProviderKey)
			continue
		}
		if family := typeFamily(r.Type); family != "" && providerFamily(pc.FullName) != family {
			f.add(r.Address, reasonProviderFamily)
		}
	}
	for _, family := range contractFamilyOrder {
		if a := cx.accounts[family]; a != nil {
			for _, fieldName := range a.Unfilled {
				f.add(accountsPath(family), reasonNotFilledIn(fieldName))
			}
		}
	}
	return nil
}

// pinRules check a provider configuration's pins by its family (3.8.3). Plan JSON shows an argument's value only
// when it is a literal, its constant_value [TF4].
func (cx *checkContext) pinRules(pc *ProviderConfig, subject string, f *findings) error {
	family := providerFamily(pc.FullName)
	switch family {
	case familyAWS:
		// A reference is checked for presence only: the AWS provider itself refuses another account's credentials.
		e, set, err := pc.expression(argAllowedAccountIDs)
		if err != nil {
			return err
		}
		if !set {
			f.add(subject, reasonPinNotSet(argAllowedAccountIDs))
		} else if cv, literal := e["constant_value"]; literal {
			if account, filled := cx.account(familyAWS, "account_id"); filled && !oneStringList(cv, account) {
				f.add(subject, reasonPinNotValue(argAllowedAccountIDs, familyAWS))
			}
		}
	case familyAzure:
		for _, arg := range []string{argTenantID, argSubscriptionID} {
			pinned, filled := cx.account(familyAzure, arg)
			if err := literalPin(pc, subject, arg, f, func(v any) bool {
				return !filled || v == pinned
			}, reasonPinNotValue(arg, familyAzure)); err != nil {
				return err
			}
		}
	case familyGCP:
		e, set, err := pc.expression(argAttributionLabel)
		if err != nil {
			return err
		}
		if cv, literal := e["constant_value"]; !set || !literal || cv != false {
			f.add(subject, reasonAttributionLabel)
		}
		for arg := range pc.Expressions {
			if strings.HasSuffix(arg, customEndpointSuffix) {
				f.add(subject, reasonCustomEndpoint)
			}
		}
	case familyGitHub:
		if err := literalPin(pc, subject, argOwner, f, func(v any) bool {
			return v == githubOwner
		}, reasonNotOwner); err != nil {
			return err
		}
	}
	for _, arg := range refusedArgs[family] {
		if pc.configured(arg) {
			f.add(subject, reasonPinSet(arg))
		}
	}
	return nil
}

// literalPin checks an argument that must be configured as a literal that matches: Azure's tenant and subscription
// and GitHub's owner, whose providers take a sign-in for whatever their configuration names (3.8.3, C5).
func literalPin(pc *ProviderConfig, subject, arg string, f *findings, matches func(any) bool, wrong reason) error {
	e, set, err := pc.expression(arg)
	if err != nil {
		return err
	}
	cv, literal := e["constant_value"]
	switch {
	case !set:
		f.add(subject, reasonPinNotSet(arg))
	case !literal:
		f.add(subject, reasonPinNotLiteral(arg))
	case !matches(cv):
		f.add(subject, wrong)
	}
	return nil
}

// oneStringList reports a JSON array holding exactly the string want.
func oneStringList(v any, want string) bool {
	a, ok := v.([]any)
	return ok && len(a) == 1 && a[0] == want
}

// billingAccountRule is billing-account (3.8.3): Google Cloud projects are the lab's only when linked to the pinned
// billing account (design 3.6, naming-tags 3.11).
func billingAccountRule(cx *checkContext, ch *Change, f *findings) error {
	if typeFamily(ch.Type) != familyGCP {
		return nil
	}
	pinned, filled := cx.account(familyGCP, "billing_account_id")
	for _, attr := range []string{attrBillingAccount, attrBillingAcctID} {
		st, v, err := ch.attrString(attr)
		if err != nil {
			return err
		}
		switch st {
		case attrAbsent:
			if attr == attrBillingAccount && ch.Type == "google_project" {
				f.add(ch.Address, reasonBillingNotSet(attr))
			}
		case attrNull:
			f.add(ch.Address, reasonBillingNotSet(attr))
		case attrUnknown:
			f.add(ch.Address, reasonBillingUnknown(attr))
		case attrKnown:
			if filled && !isBillingAccount(v, pinned) {
				f.add(ch.Address, reasonBillingNotValue(attr))
			}
		}
	}
	return nil
}

// isBillingAccount reports the pinned billing account, alone or as billingAccounts/<id>.
func isBillingAccount(v, pinned string) bool { return v == pinned || v == "billingAccounts/"+pinned }

// gcpProjectRule is gcp-project (3.8.3): every Google Cloud resource with a project names one this plan shows linked
// to the pinned billing account, since without an organization anyone can label a project of theirs as the lab's.
func gcpProjectRule(cx *checkContext, ch *Change, f *findings) error {
	if typeFamily(ch.Type) != familyGCP || ch.Type == "google_project" {
		return nil
	}
	st, v, err := ch.attrString(attrProject)
	if err != nil {
		return err
	}
	switch st {
	case attrUnknown:
		f.add(ch.Address, reasonProjectUnknown(attrProject))
	case attrNull:
		f.add(ch.Address, reasonProjectNotLinked(attrProject))
	case attrKnown:
		if _, filled := cx.account(familyGCP, "billing_account_id"); !filled {
			return nil
		}
		linked, err := cx.linkedProjects()
		if err != nil {
			return err
		}
		if !linked[strings.TrimPrefix(v, "projects/")] {
			f.add(ch.Address, reasonProjectNotLinked(attrProject))
		}
	}
	return nil
}

// linkedProjects are the projects this plan shows linked to the pinned billing account: a checked google_project
// change, whose billing account billing-account holds to the pin, or a google_project data source in prior_state
// whose billing_account is the pinned one (3.8.3).
func (cx *checkContext) linkedProjects() (map[string]bool, error) {
	if cx.linked != nil {
		return cx.linked, nil
	}
	pinned, _ := cx.account(familyGCP, "billing_account_id")
	linked := map[string]bool{}
	for _, ch := range cx.plan.Changes {
		if !ch.Checked || ch.Type != "google_project" {
			continue
		}
		st, id, err := ch.attrString(attrProjectID)
		if err != nil {
			return nil, err
		}
		if st == attrKnown {
			linked[id] = true
		}
	}
	for _, dp := range cx.plan.DataProjects {
		if dp.ProjectID != nil && dp.BillingAccount != nil && isBillingAccount(*dp.BillingAccount, pinned) {
			linked[*dp.ProjectID] = true
		}
	}
	cx.linked = linked
	return linked, nil
}

// githubRepositoryRule is github-repository (3.8.3): github_ types are deny by default, and only those that name the
// repository by name pass, so neither a type scoped to the signed-in user nor a repository node ID can reach
// another repository.
func githubRepositoryRule(cx *checkContext, ch *Change, f *findings) error {
	if typeFamily(ch.Type) != familyGitHub {
		return nil
	}
	attr := attrRepository
	if ch.Type == "github_repository" {
		attr = attrName
	}
	st, v, err := ch.attrString(attr)
	if err != nil {
		return err
	}
	switch {
	case st == attrAbsent && attr == attrRepository:
		f.add(ch.Address, reasonNotScoped)
	case st == attrUnknown:
		f.add(ch.Address, reasonRepositoryUnknown(attr))
	case st != attrKnown || v != githubRepository:
		f.add(ch.Address, reasonNotPolycloud(attr))
	}
	return nil
}
