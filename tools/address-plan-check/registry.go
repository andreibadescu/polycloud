package addressplan

import "net/netip"

// The design's fixed tables (foundations design 2.6, 3.2 and 3.5; decision 0004). They change only with the
// design, and the checker compares the contract against them, never against the contract's own values.

// supernet is the only block the lab uses.
var supernet = netip.MustParsePrefix("10.0.0.0/8")

type namedCIDR struct {
	Name, CIDR string
}

// exclusions are the ranges the lab must never use. The contract's exclusions must be exactly these.
var exclusions = []namedCIDR{
	{"defaults", "10.0.0.0/12"},
	{"homelab-services", "10.96.0.0/12"},
	{"homelab-pods-block", "10.240.0.0/12"},
	{"homelab-pods", "10.244.0.0/16"},
	{"mac-networks-172", "172.16.0.0/12"},
	{"mac-networks-192", "192.168.0.0/16"},
	{"home-lan", "192.168.1.0/24"},
	{"tailnet", "100.64.0.0/10"},
}

type provider struct {
	Code, Name, Block string // Block is empty for a provider with no addresses
}

var providers = []provider{
	{"az", "azure", "10.16.0.0/12"},
	{"aws", "aws", "10.32.0.0/12"},
	{"gcp", "google-cloud", "10.48.0.0/12"},
	{"gh", "github", ""},
	{"bm", "bare-metal", "10.64.0.0/12"},
	{"mac", "macbook", "10.80.0.0/12"},
}

// reservedBlocks are the unallocated top-level /12s.
var reservedBlocks = []namedCIDR{
	{"future-sites", "10.112.0.0/12"},
	{"cross-site", "10.128.0.0/12"},
	{"reserve-1", "10.144.0.0/12"},
	{"reserve-2", "10.160.0.0/12"},
	{"reserve-3", "10.176.0.0/12"},
	{"reserve-4", "10.192.0.0/12"},
	{"reserve-5", "10.208.0.0/12"},
	{"reserve-6", "10.224.0.0/12"},
}

type siteKind int

const (
	kindAccount  siteKind = iota // az0, aws0
	kindNetwork                  // gcp0, which names the global VPC
	kindSettings                 // gh0
	kindRegion                   // an active cloud region
	kindMachine                  // an active machine of our own
	kindReserved                 // a reserved slot
)

type site struct {
	Code, Provider string
	Slot           int
	Kind           siteKind
	Status         string
}

// sites are the 24 sites of design 3.2, in its order.
var sites = []site{
	{"az0", "az", 0, kindAccount, "active"},
	{"az1", "az", 1, kindRegion, "active"},
	{"az2", "az", 2, kindRegion, "active"},
	{"aws0", "aws", 0, kindAccount, "active"},
	{"aws1", "aws", 1, kindRegion, "active"},
	{"aws2", "aws", 2, kindRegion, "active"},
	{"gcp0", "gcp", 0, kindNetwork, "active"},
	{"gcp1", "gcp", 1, kindRegion, "active"},
	{"gcp2", "gcp", 2, kindRegion, "active"},
	{"gh0", "gh", 0, kindSettings, "active"},
	{"bm1", "bm", 1, kindMachine, "active"},
	{"mac1", "mac", 1, kindMachine, "active"},
	{"az3", "az", 3, kindReserved, "reserved"},
	{"az4", "az", 4, kindReserved, "reserved"},
	{"aws3", "aws", 3, kindReserved, "reserved"},
	{"aws4", "aws", 4, kindReserved, "reserved"},
	{"gcp3", "gcp", 3, kindReserved, "reserved"},
	{"gcp4", "gcp", 4, kindReserved, "reserved"},
	{"bm2", "bm", 2, kindReserved, "reserved"},
	{"bm3", "bm", 3, kindReserved, "reserved"},
	{"bm4", "bm", 4, kindReserved, "reserved"},
	{"mac2", "mac", 2, kindReserved, "reserved"},
	{"mac3", "mac", 3, kindReserved, "reserved"},
	{"mac4", "mac", 4, kindReserved, "reserved"},
}

// siteKeys are the keys each kind of site has, all required (plan 3.3).
var siteKeys = map[siteKind][]string{
	kindAccount:  {"provider", "slot", "status", "region"},
	kindNetwork:  {"provider", "slot", "status", "network"},
	kindSettings: {"provider", "slot", "status"},
	kindRegion:   {"provider", "slot", "status", "region", "zones", "block", "ranges", "cluster", "subnets"},
	kindMachine:  {"provider", "slot", "status", "block", "ranges", "cluster", "subnets", "pools"},
	kindReserved: {"provider", "slot", "status", "block"},
}

var (
	rangeNames = []string{"nodes", "pods", "services", "reserve"} // the /16s of a site's /14, in order
	roles      = []string{"nodes", "lb", "endpoints", "cplane"}
	zoneKeys   = []string{"z1", "z2", "z3"}
)

// Provider constants.
var (
	// AKS's reserved ranges [S16].
	aksReserved = []string{"169.254.0.0/16", "172.30.0.0/16", "172.31.0.0/16", "192.0.2.0/24"}
	// RFC 1918's three blocks.
	rfc1918 = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
	// The AZ IDs where EKS can't place a cluster [A1].
	eksExcludedZones = []string{"use1-az3", "usw1-az2", "cac1-az3"}
)

const (
	eksServiceMinBits, eksServiceMaxBits = 12, 24 // an EKS service range is /12 to /24 [S15]
	awsVPCMinBits, awsVPCMaxBits         = 16, 28 // an AWS VPC block is /16 to /28 [S15]
	aksServiceMaxBlockBits               = 12     // an AKS service range is smaller than /12 [S16]
	podMaxBits                           = 16     // 256 nodes at a /24 each (design 2.6)
	aws0Region                           = "us-east-1"
)

func siteByCode(code string) (site, bool) {
	for _, s := range sites {
		if s.Code == code {
			return s, true
		}
	}
	return site{}, false
}

func providerBlock(code string) (netip.Prefix, bool) {
	for _, p := range providers {
		if p.Code == code && p.Block != "" {
			return netip.MustParsePrefix(p.Block), true
		}
	}
	return netip.Prefix{}, false
}

func toU32(a netip.Addr) uint32 {
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func fromU32(v uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// derivedBlock is a site's expected /14: its provider's block plus (slot - 1) /14s.
func derivedBlock(s site) (netip.Prefix, bool) {
	pb, ok := providerBlock(s.Provider)
	if !ok || s.Slot < 1 {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(fromU32(toU32(pb.Addr())+uint32(s.Slot-1)<<18), 14), true
}

// derivedRange is the i-th /16 of a site's expected block: nodes, pods, services, reserve.
func derivedRange(s site, i int) (netip.Prefix, bool) {
	b, ok := derivedBlock(s)
	if !ok {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(fromU32(toU32(b.Addr())+uint32(i)<<16), 16), true
}

// inside reports whether p lies entirely in outer.
func inside(p, outer netip.Prefix) bool {
	return outer.Bits() <= p.Bits() && outer.Contains(p.Addr())
}

// lastAddr is the last address of an IPv4 prefix.
func lastAddr(p netip.Prefix) netip.Addr {
	return fromU32(toU32(p.Addr()) | (uint32(1)<<(32-p.Bits()) - 1))
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
