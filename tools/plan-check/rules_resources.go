package plancheck

import "strings"

// The Google Cloud network mode, tag-only replacement and Google Cloud region rules (3.8.7 to 3.8.9).

// Google Cloud's network type and its mode attribute (3.8.7), the Google Cloud sites' provider code in sites.yaml and
// the location that isn't a region (3.8.9), and the actions of a replacement (3.8.8).
const (
	typeGCPNetwork      = "google_compute_network"
	attrAutoSubnetworks = "auto_create_subnetworks"
	providerGCPSites    = "gcp"
	locationGlobal      = "global"
	actionCreate        = "create"
	actionDelete        = "delete"
	actionForget        = "forget"
)

// networkModeRule is gcp-network-mode (3.8.7): every Google Cloud VPC is custom mode (design 3.5, decision 0004).
// Auto mode takes a subnet in every region from 10.128.0.0/9, and it is the resource's default [S52], so anything but
// the JSON value false fails: true, null, absent or unknown.
func networkModeRule(cx *checkContext, ch *Change, f *findings) error {
	if ch.Type != typeGCPNetwork {
		return nil
	}
	st, v, err := ch.attr(attrAutoSubnetworks)
	if err != nil {
		return err
	}
	if st != attrKnown || v != false {
		f.add(ch.Address, reasonNetworkMode)
	}
	return nil
}

// tagReplaceRule is tag-replace (3.8.8): a replacement whose every replace path starts at a tag attribute of the
// type (design 5). replace_paths is absent when nothing in the configuration forced the replacement, a tainted
// resource for example [TF2], and that isn't flagged; nor is a replacement another attribute forces too.
func tagReplaceRule(cx *checkContext, ch *Change, f *findings) error {
	if !holds(ch.Actions, actionCreate) || !holds(ch.Actions, actionDelete) && !holds(ch.Actions, actionForget) {
		return nil
	}
	if len(ch.ReplacePaths) == 0 {
		return nil
	}
	for _, path := range ch.ReplacePaths {
		if len(path) == 0 {
			return nil
		}
		first, ok := path[0].(string)
		if !ok || !isTagAttribute(ch.Type, first) {
			return nil
		}
	}
	f.add(ch.Address, reasonTagReplace)
	return nil
}

// holds reports whether list holds s.
func holds(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// isTagAttribute reports a tag attribute of type t: a tag map, or description on description types and metadata on
// metadata types (3.8.8).
func isTagAttribute(t, attr string) bool {
	for _, a := range tagAttributes {
		if a == attr {
			return true
		}
	}
	return attr == attrDescription && descriptionTypes[t] || attr == attrMetadata && metadataTypes[t]
}

// regionRule is gcp-region (3.8.9), a class rule: in a session stack, a Google Cloud resource's top-level region,
// zone or location must be a region or zone of a gcp site in sites.yaml, or global for a location. The set is per
// provider, not per site, since the gcp0 stack holds the global network, whose subnets sit in both slots' regions
// (design 3.5). Strings compare without regard to case: the provider stores a bucket's location in upper case. A
// null value passes: the type doesn't place the resource by it.
func regionRule(cx *checkContext, ch *Change, f *findings) error {
	if cx.stack.Class != classSession || typeFamily(ch.Type) != familyGCP {
		return nil
	}
	regions, zones := cx.c.sites.placements(providerGCPSites)
	allowed := map[string][]string{
		attrRegion:   regions,
		attrZone:     zones,
		attrLocation: append(append(append([]string{}, regions...), zones...), locationGlobal),
	}
	for _, attr := range []string{attrRegion, attrZone, attrLocation} {
		// A non-string is an input error (3.7).
		st, v, err := ch.attrString(attr)
		if err != nil {
			return err
		}
		switch st {
		case attrUnknown:
			f.add(ch.Address, reasonRegionUnknown(attr))
		case attrKnown:
			if !foldIn(allowed[attr], v) {
				f.add(ch.Address, reasonRegionOutside(attr))
			}
		}
	}
	return nil
}

// foldIn reports whether list holds s, without regard to case.
func foldIn(list []string, s string) bool {
	for _, e := range list {
		if strings.EqualFold(e, s) {
			return true
		}
	}
	return false
}
