package addressplan

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"
)

// Finding is one broken rule.
type Finding struct {
	Rule    string
	Path    string // keys joined by "."; for a missing key, the path it should have
	Other   string // the other path or value involved, when the rule names one
	Line    int    // the node's line, or its parent's for a missing key; 0 when there is none
	Message string
}

// Value is an exclusion or an address value, with its path.
type Value struct {
	Path   string
	Prefix netip.Prefix
}

// Report is the result of a check.
type Report struct {
	Findings         []Finding // sorted by path, then rule, then other
	Active, Reserved int       // sites by status
	Leaves           int       // subnets and cluster ranges of active sites
	Values           []Value   // every exclusion and usable address value, sorted by address, length, then path
}

// Rules lists every rule ID the checker reports.
var Rules = []string{
	"syntax", "schema", "cidr", "supernet", "top-level", "exclusion-set", "exclusion", "site-missing",
	"site-unknown", "site-identity", "site-status", "reserved-allocated", "gcp-global-network", "gcp-custom-mode",
	"gcp-cluster-subnet", "home-region", "distinct-regions", "zones", "eks-zone", "subnet-set", "site-block",
	"split", "outside-block", "pool-range", "overlap", "aws-vpc-size", "eks-service-range", "aks-reserved",
	"aks-service-range", "pod-capacity",
}

var awsZoneRe = regexp.MustCompile(`^[a-z]+[0-9]+-az[0-9]+$`)

// Check parses a contract and checks it.
func Check(data []byte) *Report {
	root, err := Parse(data)
	if err != nil {
		var se *SyntaxError
		if !errors.As(err, &se) {
			se = &SyntaxError{Line: 1, Column: 1, Kind: "unreadable"}
		}
		return &Report{Findings: []Finding{{Rule: "syntax", Line: se.Line, Message: se.Error()}}}
	}
	return CheckTree(root)
}

type leaf struct {
	path   string
	prefix netip.Prefix
	line   int
}

type checker struct {
	findings         []Finding
	values           []Value
	leaves           []leaf
	regions          map[string]*Node // the usable region of each site that has one
	active, reserved int
}

func (c *checker) addf(rule, path, other string, line int, format string, args ...any) {
	c.findings = append(c.findings, Finding{rule, path, other, line, fmt.Sprintf(format, args...)})
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// CheckTree checks a parsed contract: its structure, then the registry rules, then the address rules.
func CheckTree(root *Node) *Report {
	c := &checker{regions: map[string]*Node{}}
	top := []string{"version", "supernet", "exclusions", "providers", "reserved", "sites"}
	c.keys(root, "", top, "schema", "schema")

	if v := root.Get("version"); v != nil && (v.Kind != Int || v.Text != "1") {
		c.addf("schema", "version", "", v.Line, "version is %s, not 1", describe(v))
	}
	if s := root.Get("supernet"); s != nil && c.scalar(s, "supernet", true) && s.Text != supernet.String() {
		c.addf("supernet", "supernet", "", s.Line, "supernet is %s, not %s", s.Text, supernet)
	}
	if n := root.Get("exclusions"); n != nil && c.mapping(n, "exclusions") {
		c.exclusionSet(n)
	}
	if n := root.Get("providers"); n != nil && c.mapping(n, "providers") {
		c.providers(n)
	}
	if n := root.Get("reserved"); n != nil && c.mapping(n, "reserved") {
		c.reservedBlocks(n)
	}
	if n := root.Get("sites"); n != nil && c.mapping(n, "sites") {
		c.sites(n)
	}

	sort.Slice(c.findings, func(i, j int) bool {
		a, b := c.findings[i], c.findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if a.Other != b.Other {
			return a.Other < b.Other
		}
		return a.Message < b.Message
	})
	values := c.values
	for _, e := range exclusions {
		values = append(values, Value{"exclusions." + e.Name, netip.MustParsePrefix(e.CIDR)})
	}
	sort.Slice(values, func(i, j int) bool {
		a, b := values[i], values[j]
		if cmp := a.Prefix.Addr().Compare(b.Prefix.Addr()); cmp != 0 {
			return cmp < 0
		}
		if a.Prefix.Bits() != b.Prefix.Bits() {
			return a.Prefix.Bits() < b.Prefix.Bits()
		}
		return a.Path < b.Path
	})
	return &Report{Findings: c.findings, Active: c.active, Reserved: c.reserved, Leaves: len(c.leaves), Values: values}
}

func describe(n *Node) string {
	switch {
	case n.Kind == Map:
		return "a mapping"
	case n.Quoted:
		return `"` + n.Text + `"`
	}
	return n.Text
}

// keys reports each key of mapping n outside allowed under rule unknown, and each allowed key missing under rule
// missing. An empty rule skips that report.
func (c *checker) keys(n *Node, path string, allowed []string, unknown, missing string) {
	if unknown != "" {
		for _, k := range n.Keys {
			if !contains(allowed, k) {
				c.addf(unknown, join(path, k), "", n.Fields[k].Line, "%s is not a key here", k)
			}
		}
	}
	if missing != "" {
		for _, k := range allowed {
			if n.Get(k) == nil {
				c.addf(missing, join(path, k), "", n.Line, "%s is missing", join(path, k))
			}
		}
	}
}

// mapping reports a scalar where a mapping belongs.
func (c *checker) mapping(n *Node, path string) bool {
	if n.Kind != Map {
		c.addf("schema", path, "", n.Line, "%s is the value %s, not a mapping", path, describe(n))
		return false
	}
	return true
}

// scalar reports a mapping where a scalar belongs and, for a CIDR or zone field, an INT.
func (c *checker) scalar(n *Node, path string, noInt bool) bool {
	switch {
	case n.Kind == Map:
		c.addf("schema", path, "", n.Line, "%s is a mapping, not a value", path)
		return false
	case noInt && n.Kind == Int:
		c.addf("schema", path, "", n.Line, "%s is the integer %s, not a string", path, n.Text)
		return false
	}
	return true
}

// name reports a value that isn't a NAME.
func (c *checker) name(n *Node, path string) bool {
	if !c.scalar(n, path, false) {
		return false
	}
	if n.Kind != Str || n.Quoted || !nameRe.MatchString(n.Text) {
		c.addf("schema", path, "", n.Line, "%s is %s, not a name", path, describe(n))
		return false
	}
	return true
}

// address checks an address value: its kind, that it is a canonical IPv4 prefix, inside the supernet, clear of the
// exclusions and, on an Azure region site, clear of AKS's reserved ranges. It reports whether the value is usable.
func (c *checker) address(n *Node, path string, s *site) (netip.Prefix, bool) {
	if !c.scalar(n, path, true) {
		return netip.Prefix{}, false
	}
	p, err := netip.ParsePrefix(n.Text)
	if err != nil || !p.Addr().Is4() || p.Masked().String() != n.Text {
		c.addf("cidr", path, "", n.Line, "%s is not a canonical IPv4 prefix", describe(n))
		return netip.Prefix{}, false
	}
	c.values = append(c.values, Value{path, p})
	if !inside(p, supernet) {
		c.addf("supernet", path, "", n.Line, "%s is outside %s", p, supernet)
	}
	for _, e := range exclusions {
		if p.Overlaps(netip.MustParsePrefix(e.CIDR)) {
			c.addf("exclusion", path, "exclusions."+e.Name, n.Line, "%s overlaps exclusions.%s %s", p, e.Name, e.CIDR)
		}
	}
	if s != nil && s.Provider == "az" && s.Kind == kindRegion {
		for _, r := range aksReserved {
			if p.Overlaps(netip.MustParsePrefix(r)) {
				c.addf("aks-reserved", path, r, n.Line, "%s overlaps AKS's reserved range %s", p, r)
			}
		}
	}
	return p, true
}

func (c *checker) exclusionSet(n *Node) {
	for _, e := range exclusions {
		path := "exclusions." + e.Name
		v := n.Get(e.Name)
		if v == nil {
			c.addf("exclusion-set", path, "", n.Line, "%s is missing; it must be %s", path, e.CIDR)
			continue
		}
		if c.scalar(v, path, true) && v.Text != e.CIDR {
			c.addf("exclusion-set", path, "", v.Line, "%s is %s; it must be %s", path, describe(v), e.CIDR)
		}
	}
	for _, k := range n.Keys {
		known := false
		for _, e := range exclusions {
			known = known || e.Name == k
		}
		if !known {
			c.addf("exclusion-set", "exclusions."+k, "", n.Fields[k].Line,
				"exclusions.%s is not one of the eight exclusions", k)
		}
	}
}

func (c *checker) providers(n *Node) {
	codes := make([]string, len(providers))
	for i, p := range providers {
		codes[i] = p.Code
	}
	c.keys(n, "providers", codes, "top-level", "top-level")
	for _, p := range providers {
		path := "providers." + p.Code
		pn := n.Get(p.Code)
		if pn == nil || !c.mapping(pn, path) {
			continue
		}
		allowed := []string{"name", "block"}
		if p.Block == "" {
			allowed = allowed[:1]
		}
		c.keys(pn, path, allowed, "top-level", "top-level")
		if v := pn.Get("name"); v != nil && c.scalar(v, path+".name", false) && (v.Kind != Str || v.Text != p.Name) {
			c.addf("top-level", path+".name", "", v.Line, "%s.name is %s, not %s", path, describe(v), p.Name)
		}
		if p.Block == "" {
			continue
		}
		if v := pn.Get("block"); v != nil {
			if b, ok := c.address(v, path+".block", nil); ok && b.String() != p.Block {
				c.addf("top-level", path+".block", "", v.Line, "%s.block is %s, not %s", path, b, p.Block)
			}
		}
	}
}

func (c *checker) reservedBlocks(n *Node) {
	names := make([]string, len(reservedBlocks))
	for i, r := range reservedBlocks {
		names[i] = r.Name
	}
	c.keys(n, "reserved", names, "top-level", "top-level")
	for _, r := range reservedBlocks {
		path := "reserved." + r.Name
		if v := n.Get(r.Name); v != nil {
			if b, ok := c.address(v, path, nil); ok && b.String() != r.CIDR {
				c.addf("top-level", path, "", v.Line, "%s is %s, not %s", path, b, r.CIDR)
			}
		}
	}
}

func (c *checker) sites(n *Node) {
	for _, s := range sites {
		path := "sites." + s.Code
		sn := n.Get(s.Code)
		if sn == nil {
			c.addf("site-missing", path, "", n.Line, "%s is missing", path)
			continue
		}
		if c.mapping(sn, path) {
			c.site(s, sn, path)
		}
	}
	for _, k := range n.Keys {
		if _, ok := siteByCode(k); !ok {
			c.addf("site-unknown", "sites."+k, "", n.Fields[k].Line, "%s is not a site of the registry", k)
		}
	}

	if a0, a1 := c.regions["az0"], c.regions["az1"]; a0 != nil && a1 != nil && a0.Text != a1.Text {
		c.addf("home-region", "sites.az0.region", "sites.az1.region", a0.Line,
			"az0's region %s is not az1's region %s", a0.Text, a1.Text)
	}
	if w0 := c.regions["aws0"]; w0 != nil && w0.Text != aws0Region {
		c.addf("home-region", "sites.aws0.region", "", w0.Line, "aws0's region is %s, not %s", w0.Text, aws0Region)
	}
	for _, p := range []string{"az", "aws", "gcp"} {
		r1, r2 := c.regions[p+"1"], c.regions[p+"2"]
		if r1 != nil && r2 != nil && r1.Text == r2.Text {
			c.addf("distinct-regions", "sites."+p+"2.region", "sites."+p+"1.region", r2.Line,
				"%s2 and %s1 are both in %s", p, p, r2.Text)
		}
	}

	for i, a := range c.leaves {
		for _, b := range c.leaves[i+1:] {
			if !a.prefix.Overlaps(b.prefix) {
				continue
			}
			hi, lo := a, b
			if hi.path < lo.path {
				hi, lo = lo, hi
			}
			c.addf("overlap", hi.path, lo.path, hi.line, "%s overlaps %s %s", hi.prefix, lo.path, lo.prefix)
		}
	}
}

func (c *checker) site(s site, n *Node, path string) {
	required := siteKeys[s.Kind]
	for _, k := range n.Keys {
		if contains(required, k) {
			continue
		}
		kp, line := path+"."+k, n.Fields[k].Line
		switch {
		case s.Kind == kindReserved:
			c.addf("reserved-allocated", kp, "", line, "%s is reserved: it has only provider, slot, status and block", s.Code)
		case k == "network":
			c.addf("gcp-global-network", kp, "", line, "only gcp0 names the global network")
		default:
			c.addf("schema", kp, "", line, "%s is not a key of %s", k, s.Code)
		}
	}
	for _, k := range required {
		if n.Get(k) != nil {
			continue
		}
		if k == "network" {
			c.addf("gcp-global-network", path+".network", "", n.Line, "gcp0 must name the global network")
		} else {
			c.addf("schema", path+"."+k, "", n.Line, "%s is missing", path+"."+k)
		}
	}

	if v := n.Get("provider"); v != nil && c.name(v, path+".provider") && v.Text != s.Provider {
		c.addf("site-identity", path+".provider", "", v.Line, "%s's provider is %s, not %s", s.Code, v.Text, s.Provider)
	}
	if v := n.Get("slot"); v != nil {
		want := fmt.Sprint(s.Slot)
		switch {
		case v.Kind != Int:
			c.addf("schema", path+".slot", "", v.Line, "%s.slot is %s, not an integer", path, describe(v))
		case v.Text != want:
			c.addf("site-identity", path+".slot", "", v.Line, "%s's slot is %s, not %s", s.Code, v.Text, want)
		}
	}
	if v := n.Get("status"); v != nil && c.name(v, path+".status") {
		switch v.Text {
		case "active":
			c.active++
		case "reserved":
			c.reserved++
		}
		if v.Text != s.Status {
			c.addf("site-status", path+".status", "", v.Line, "%s's status is %s, not %s", s.Code, v.Text, s.Status)
		}
	}
	if contains(required, "region") {
		if v := n.Get("region"); v != nil && c.name(v, path+".region") {
			c.regions[s.Code] = v
		}
	}

	switch s.Kind {
	case kindNetwork:
		c.network(n.Get("network"), path+".network")
	case kindRegion:
		c.zones(s, n.Get("zones"), path+".zones")
		c.block(s, n, path)
		vpc, vpcOK := c.ranges(s, n, path)
		c.cluster(s, n, path, vpc, vpcOK)
		c.regionSubnets(s, n, path)
	case kindMachine:
		c.block(s, n, path)
		c.ranges(s, n, path)
		c.cluster(s, n, path, netip.Prefix{}, false)
		subnet, ok := c.machineSubnets(s, n, path)
		c.pools(s, n, path, subnet, ok)
	case kindReserved:
		c.block(s, n, path)
	}
}

func (c *checker) network(n *Node, path string) {
	if n == nil || !c.mapping(n, path) {
		return
	}
	c.keys(n, path, []string{"mode"}, "schema", "schema")
	if v := n.Get("mode"); v != nil && c.scalar(v, path+".mode", false) && (v.Kind != Str || v.Text != "custom") {
		c.addf("gcp-custom-mode", path+".mode", "", v.Line, "the global network's mode is %s, not custom", describe(v))
	}
}

func (c *checker) zones(s site, n *Node, path string) {
	if n == nil || !c.mapping(n, path) {
		return
	}
	for _, k := range n.Keys {
		if !contains(zoneKeys, k) {
			c.addf("zones", path+"."+k, "", n.Fields[k].Line, "%s is not a zone key; use z1, z2 and z3", k)
		}
	}
	region := c.regions[s.Code]
	var seen []string // the zone keys read so far
	for _, k := range zoneKeys {
		kp := path + "." + k
		v := n.Get(k)
		if v == nil {
			c.addf("zones", kp, "", n.Line, "%s is missing", kp)
			continue
		}
		if !c.scalar(v, kp, true) {
			continue
		}
		switch s.Provider {
		case "az":
			if len(v.Text) != 1 || v.Text[0] < '1' || v.Text[0] > '9' {
				c.addf("zones", kp, "", v.Line, "Azure zone %s is not a digit 1 to 9", describe(v))
			}
		case "aws":
			if !awsZoneRe.MatchString(v.Text) {
				c.addf("zones", kp, "", v.Line, "AWS zone %s is not an AZ ID", describe(v))
			}
			if contains(eksExcludedZones, v.Text) {
				c.addf("eks-zone", kp, "", v.Line, "EKS can't place a cluster in %s", v.Text)
			}
		case "gcp":
			if region != nil && !gcpZone(region.Text, v.Text) {
				c.addf("zones", kp, "", v.Line, "zone %s is not a standard zone of %s", describe(v), region.Text)
			}
		}
		for _, prev := range seen {
			if n.Fields[prev].Text == v.Text {
				c.addf("zones", kp, path+"."+prev, v.Line, "zone %s repeats %s.%s", describe(v), path, prev)
				break
			}
		}
		seen = append(seen, k)
	}
}

// gcpZone reports whether zone is a standard zone of region: the region, "-" and one letter.
func gcpZone(region, zone string) bool {
	last := zone[len(zone)-1]
	return strings.HasPrefix(zone, region+"-") && len(zone) == len(region)+2 && last >= 'a' && last <= 'z'
}

func (c *checker) block(s site, n *Node, path string) {
	v := n.Get("block")
	if v == nil {
		return
	}
	p, ok := c.address(v, path+".block", &s)
	if want, known := derivedBlock(s); ok && known && p != want {
		c.addf("site-block", path+".block", "", v.Line, "%s's block is %s, not %s", s.Code, p, want)
	}
}

// ranges checks the four /16s and returns the contract's nodes range, the VPC or VNet space, when usable.
func (c *checker) ranges(s site, n *Node, path string) (netip.Prefix, bool) {
	r := n.Get("ranges")
	rp := path + ".ranges"
	if r == nil || !c.mapping(r, rp) {
		return netip.Prefix{}, false
	}
	c.keys(r, rp, rangeNames, "schema", "schema")
	var nodes netip.Prefix
	nodesOK := false
	for i, name := range rangeNames {
		v := r.Get(name)
		if v == nil {
			continue
		}
		p, ok := c.address(v, rp+"."+name, &s)
		if !ok {
			continue
		}
		if want, known := derivedRange(s, i); known && p != want {
			c.addf("split", rp+"."+name, "", v.Line, "%s's %s range is %s, not %s", s.Code, name, p, want)
		}
		if name != "nodes" {
			continue
		}
		nodes, nodesOK = p, true
		if s.Provider == "aws" && (p.Bits() < awsVPCMinBits || p.Bits() > awsVPCMaxBits) {
			c.addf("aws-vpc-size", rp+".nodes", "", v.Line, "the VPC block %s is not /%d to /%d", p, awsVPCMinBits,
				awsVPCMaxBits)
		}
	}
	return nodes, nodesOK
}

func (c *checker) leaf(path string, p netip.Prefix, n *Node) {
	c.leaves = append(c.leaves, leaf{path, p, n.Line})
}

// within reports outside-block when a leaf isn't inside the site's derived range i.
func (c *checker) within(s site, path string, p netip.Prefix, n *Node, i int) {
	want, known := derivedRange(s, i)
	if known && !inside(p, want) {
		other := "sites." + s.Code + ".ranges." + rangeNames[i]
		c.addf("outside-block", path, other, n.Line, "%s is outside %s %s", p, other, want)
	}
}

func (c *checker) cluster(s site, n *Node, path string, vpc netip.Prefix, vpcOK bool) {
	cl := n.Get("cluster")
	cp := path + ".cluster"
	if cl == nil || !c.mapping(cl, cp) {
		return
	}
	gcpRegion := s.Provider == "gcp" && s.Kind == kindRegion
	allowed := []string{"pods", "services"}
	if gcpRegion {
		allowed = append(allowed, "subnet")
	}
	c.keys(cl, cp, allowed, "schema", "")
	c.keys(cl, cp, allowed[:2], "", "schema")
	if gcpRegion {
		v := cl.Get("subnet")
		switch {
		case v == nil:
			c.addf("gcp-cluster-subnet", cp+".subnet", "", cl.Line, "%s.subnet is missing", cp)
		case c.name(v, cp+".subnet") && !contains(zoneKeys, v.Text):
			c.addf("gcp-cluster-subnet", cp+".subnet", "", v.Line, "%s.subnet is %s, not z1, z2 or z3", cp, v.Text)
		}
	}
	if v := cl.Get("pods"); v != nil {
		if p, ok := c.address(v, cp+".pods", &s); ok {
			c.leaf(cp+".pods", p, v)
			c.within(s, cp+".pods", p, v, 1)
			if p.Bits() > podMaxBits {
				c.addf("pod-capacity", cp+".pods", "", v.Line, "%s holds fewer than 256 /24s; use a /%d or larger", p,
					podMaxBits)
			}
		}
	}
	if v := cl.Get("services"); v != nil {
		if p, ok := c.address(v, cp+".services", &s); ok {
			c.leaf(cp+".services", p, v)
			c.within(s, cp+".services", p, v, 2)
			if s.Provider == "aws" && s.Kind == kindRegion {
				c.eksServices(cp+".services", p, v, vpc, vpcOK)
			}
			if s.Provider == "az" && s.Kind == kindRegion && p.Bits() <= aksServiceMaxBlockBits {
				c.addf("aks-service-range", cp+".services", "", v.Line, "the AKS service range %s is not smaller than /%d",
					p, aksServiceMaxBlockBits)
			}
		}
	}
}

func (c *checker) eksServices(path string, p netip.Prefix, n *Node, vpc netip.Prefix, vpcOK bool) {
	var why []string
	if p.Bits() < eksServiceMinBits || p.Bits() > eksServiceMaxBits {
		why = append(why, fmt.Sprintf("is not /%d to /%d", eksServiceMinBits, eksServiceMaxBits))
	}
	private := false
	for _, r := range rfc1918 {
		private = private || inside(p, netip.MustParsePrefix(r))
	}
	if !private {
		why = append(why, "is not inside an RFC 1918 block")
	}
	if vpcOK && p.Overlaps(vpc) {
		why = append(why, fmt.Sprintf("overlaps the VPC %s", vpc))
	}
	if len(why) > 0 {
		c.addf("eks-service-range", path, "", n.Line, "the EKS service range %s %s", p, strings.Join(why, ", "))
	}
}

func (c *checker) regionSubnets(s site, n *Node, path string) {
	sn := n.Get("subnets")
	sp := path + ".subnets"
	if sn == nil || !c.mapping(sn, sp) {
		return
	}
	c.keys(sn, sp, roles, "schema", "subnet-set")
	for _, role := range roles {
		rv := sn.Get(role)
		rp := sp + "." + role
		if rv == nil || !c.mapping(rv, rp) {
			continue
		}
		c.keys(rv, rp, zoneKeys, "subnet-set", "subnet-set")
		for _, z := range zoneKeys {
			v := rv.Get(z)
			if v == nil {
				continue
			}
			if p, ok := c.address(v, rp+"."+z, &s); ok {
				c.leaf(rp+"."+z, p, v)
				c.within(s, rp+"."+z, p, v, 0)
			}
		}
	}
}

// machineSubnets checks a machine site's one node subnet and returns it when usable.
func (c *checker) machineSubnets(s site, n *Node, path string) (netip.Prefix, bool) {
	sn := n.Get("subnets")
	sp := path + ".subnets"
	if sn == nil || !c.mapping(sn, sp) {
		return netip.Prefix{}, false
	}
	c.keys(sn, sp, []string{"nodes"}, "schema", "subnet-set")
	v := sn.Get("nodes")
	if v == nil {
		return netip.Prefix{}, false
	}
	p, ok := c.address(v, sp+".nodes", &s)
	if !ok {
		return netip.Prefix{}, false
	}
	c.leaf(sp+".nodes", p, v)
	c.within(s, sp+".nodes", p, v, 0)
	return p, true
}

func (c *checker) pools(s site, n *Node, path string, subnet netip.Prefix, subnetOK bool) {
	pl := n.Get("pools")
	pp := path + ".pools"
	if pl == nil || !c.mapping(pl, pp) {
		return
	}
	c.keys(pl, pp, []string{"lb"}, "schema", "schema")
	v := pl.Get("lb")
	if v == nil {
		return
	}
	p, ok := c.address(v, pp+".lb", &s)
	if !ok || !subnetOK {
		return
	}
	first, last := subnet.Addr(), lastAddr(subnet)
	if !inside(p, subnet) || p.Contains(first) || p.Contains(last) {
		c.addf("pool-range", pp+".lb", path+".subnets.nodes", v.Line,
			"%s must lie inside %s.subnets.nodes %s and hold neither %s nor %s", p, path, subnet, first, last)
	}
}
