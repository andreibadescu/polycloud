package addressplan

import (
	"net/netip"
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	// The in-supernet exclusions, the provider blocks and the reserved blocks tile 10.0.0.0/8: each lies inside it,
	// none overlaps another, and their sizes add up to the whole.
	var tiles []Value
	for _, e := range exclusions {
		if e.Name == "defaults" || e.Name == "homelab-services" || e.Name == "homelab-pods-block" {
			tiles = append(tiles, Value{"exclusions." + e.Name, netip.MustParsePrefix(e.CIDR)})
		}
	}
	for _, p := range providers {
		if p.Block != "" {
			tiles = append(tiles, Value{"providers." + p.Code, netip.MustParsePrefix(p.Block)})
		}
	}
	for _, r := range reservedBlocks {
		tiles = append(tiles, Value{"reserved." + r.Name, netip.MustParsePrefix(r.CIDR)})
	}
	var total uint64
	for i, a := range tiles {
		if !inside(a.Prefix, supernet) {
			t.Errorf("%s %s is outside %s", a.Path, a.Prefix, supernet)
		}
		for _, b := range tiles[i+1:] {
			if a.Prefix.Overlaps(b.Prefix) {
				t.Errorf("%s %s overlaps %s %s", a.Path, a.Prefix, b.Path, b.Prefix)
			}
		}
		total += uint64(1) << (32 - a.Prefix.Bits())
	}
	if want := uint64(1) << (32 - supernet.Bits()); total != want {
		t.Errorf("the blocks hold %d addresses, want %d with no gap", total, want)
	}
	if len(tiles) != 16 {
		t.Errorf("got %d top-level blocks, want 16", len(tiles))
	}

	// Every derived site block lies in its provider's block, and none overlaps another.
	var blocks []Value
	for _, s := range sites {
		b, ok := derivedBlock(s)
		if !ok {
			continue
		}
		pb, _ := providerBlock(s.Provider)
		if !inside(b, pb) {
			t.Errorf("%s's block %s is outside its provider's block %s", s.Code, b, pb)
		}
		for _, o := range blocks {
			if b.Overlaps(o.Prefix) {
				t.Errorf("%s's block %s overlaps %s's %s", s.Code, b, o.Path, o.Prefix)
			}
		}
		blocks = append(blocks, Value{s.Code, b})
	}
	if len(blocks) != 20 {
		t.Errorf("got %d site blocks, want 20 (slots 1 to 4 of az, aws and gcp; bm and mac)", len(blocks))
	}

	// The 24 sites of design 3.2: 12 active and 12 reserved.
	var active, reserved []string
	for _, s := range sites {
		if s.Status == "active" && s.Kind != kindReserved {
			active = append(active, s.Code)
		}
		if s.Status == "reserved" && s.Kind == kindReserved {
			reserved = append(reserved, s.Code)
		}
	}
	if got, want := strings.Join(active, " "), "az0 az1 az2 aws0 aws1 aws2 gcp0 gcp1 gcp2 gh0 bm1 mac1"; got != want {
		t.Errorf("active sites %q, want %q", got, want)
	}
	if got, want := strings.Join(reserved, " "), "az3 az4 aws3 aws4 gcp3 gcp4 bm2 bm3 bm4 mac2 mac3 mac4"; got != want {
		t.Errorf("reserved sites %q, want %q", got, want)
	}
	if len(sites) != 24 {
		t.Errorf("got %d sites, want 24", len(sites))
	}
}
