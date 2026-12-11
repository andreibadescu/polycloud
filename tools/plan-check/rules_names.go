package plancheck

import "unicode/utf8"

// The name rules (3.8.6).

// Attributes the AKS node resource group check reads (3.8.6), besides the cluster's name.
const (
	attrNodeResourceGroup = "node_resource_group"
	attrResourceGroupName = "resource_group_name"
)

// Types with a name rule beyond the probe: one resource group per instance, named pc-<instance> (design 3.3), and AKS
// clusters, whose node resource group Azure names MC_<resource group>_<cluster>_<location> unless it is given.
const (
	typeResourceGroup = "azurerm_resource_group"
	typeAKSCluster    = "azurerm_kubernetes_cluster"
)

// nameToCheck is a name of a checked change: its attribute, as findings print it, and its state and value.
type nameToCheck struct {
	attr  string
	st    attrState
	value string
	// registry reports the type's registry name attribute, which the resource group and AKS checks read.
	registry bool
}

// nameRules are name and name-unknown on a checked change's names (3.8.6): a rules.yaml type's registry name
// attribute, configured or not; another cloud type's configured name, unless the registry lists the type as unnamed;
// and an AWS type's Name tag. Each name gets one finding at most.
func nameRules(cx *checkContext, ch *Change, f *findings) error {
	if typeProvider(ch.Type) == "" {
		return nil
	}
	names, err := cx.names(ch)
	if err != nil {
		return err
	}
	// In plan mode an s3-account-regional name holds the pinned AWS account when it is filled in (3.6).
	account, _ := cx.account(familyAWS, "account_id")
	for _, n := range names {
		switch n.st {
		case attrAbsent, attrNull:
			f.add(ch.Address, reasonNameNotSet(n.attr))
			continue
		case attrUnknown:
			f.add(ch.Address, reasonNameUnknown(n.attr))
			continue
		}
		res := cx.probes.name(ch.Type, n.value, account)
		if res.Check != namePass {
			if r, ok := nameReason(res, n.attr, ch.Type); ok {
				f.add(ch.Address, r)
			}
			continue
		}
		if !n.registry {
			continue
		}
		switch ch.Type {
		case typeResourceGroup:
			if n.value != "pc-"+cx.instance {
				f.add(ch.Address, reasonNameResourceGroup(n.attr, cx.instance))
			}
		case typeAKSCluster:
			if err := nodeResourceGroup(ch, n.value, res.Rule.NodeResourceGroupMax, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// names are the names 3.8.6 checks on a checked change of a cloud type, in this order: the registry name attribute
// or the configured name, then the AWS Name tag.
func (cx *checkContext) names(ch *Change) ([]nameToCheck, error) {
	var names []nameToCheck
	read := func(attr string, registry bool) error {
		st, v, err := ch.attrString(attr)
		if err == nil {
			names = append(names, nameToCheck{attr: attr, st: st, value: v, registry: registry})
		}
		return err
	}
	if _, listed := cx.c.rules.Types[ch.Type]; listed && ch.Type != genericType {
		// checkRegistry has refused a rules.yaml type without a name attribute.
		if err := read(nameAttributes[ch.Type], true); err != nil {
			return nil, err
		}
	} else if !unnamedTypes[ch.Type] && ch.Config != nil && ch.Config.configures(attrName) {
		// Configured only: some Google types compute name as a full resource name, which isn't a lab name.
		if err := read(attrName, false); err != nil {
			return nil, err
		}
	}
	if typeFamily(ch.Type) == familyAWS {
		// The naming module sets Name to the entry's name (naming-tags 3.11); it is checked when the effective map is
		// known and holds it. An unknown map is tags-unknown's finding.
		if attr := effectiveTagAttr(ch); attr != "" {
			st, tags, err := ch.stringMap(attr)
			if err != nil {
				return nil, err
			}
			if v, ok := tags[nameTag]; st == attrKnown && ok {
				names = append(names, nameToCheck{attr: attr + " " + nameTag, st: attrKnown, value: v})
			}
		}
	}
	return names, nil
}

// nameReason is the name finding for the probe's first failing check (3.6, 3.10). The fallback form's structural
// failure reads like the form's pattern failing.
func nameReason(res nameResult, attr, t string) (reason, bool) {
	switch res.Check {
	case nameForm:
		return reasonNameForm(attr, res.Rule.Form, t), true
	case namePrefix:
		return reasonNamePrefix(attr), true
	case nameProvider:
		return reasonNameProvider(attr), true
	case nameLong:
		return reasonNameLong(attr, res.Rule.Max, t), true
	case nameShort:
		return reasonNameShort(attr, res.Rule.Min, t), true
	case nameForbidden:
		return reasonNameForbidden(attr, t), true
	case nameS3:
		return reasonNameS3(attr), true
	case nameFallback:
		return reasonNameForm(attr, "fallback", t), true
	}
	// nameNoRule: every cloud type has a rule, its own or defaults.
	return reason{}, false
}

// nodeResourceGroup checks an AKS cluster's node resource group against its type's node_resource_group_max, once the
// cluster's name passed the probe: node_resource_group when known and set, else the name Azure gives it,
// MC_<resource_group_name>_<name>_<location>, which needs both known, else name-unknown (3.8.6).
func nodeResourceGroup(ch *Change, name string, limit int, f *findings) error {
	if limit <= 0 {
		return nil
	}
	st, group, err := ch.attrString(attrNodeResourceGroup)
	if err != nil {
		return err
	}
	if st != attrKnown || group == "" {
		resourceGroup, ok, err := knownPart(ch, attrResourceGroupName, f)
		if err != nil || !ok {
			return err
		}
		location, ok, err := knownPart(ch, attrLocation, f)
		if err != nil || !ok {
			return err
		}
		group = "MC_" + resourceGroup + "_" + name + "_" + location
	}
	// Azure counts characters.
	if utf8.RuneCountInString(group) > limit {
		f.add(ch.Address, reasonAKSNodeGroup(limit))
	}
	return nil
}

// knownPart reads a string attribute the node resource group check needs, and reports name-unknown when it isn't
// known.
func knownPart(ch *Change, attr string, f *findings) (string, bool, error) {
	st, v, err := ch.attrString(attr)
	switch {
	case err != nil:
		return "", false, err
	case st == attrUnknown:
		f.add(ch.Address, reasonNameUnknown(attr))
		return "", false, nil
	case st != attrKnown:
		f.add(ch.Address, reasonNameNotSet(attr))
		return "", false, nil
	}
	return v, true, nil
}
