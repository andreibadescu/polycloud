package addressplan

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRun(t *testing.T) {
	code, out, _ := run(contractPath)
	if want := "address-plan-check: " + contractPath + ": ok, 12 active and 12 reserved sites, 90 leaf ranges\n"; code != 0 || out != want {
		t.Errorf("contract: exit %d, output %q; want 0 and %q", code, out, want)
	}

	dir := t.TempDir()
	broken := filepath.Join(dir, "sites.yaml")
	data := strings.Replace(string(readContractT(t)), "z3: use1-az4", "z3: use1-az3", 1)
	if err := os.WriteFile(broken, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ = run(broken)
	if code != 1 || !strings.Contains(out, ": eks-zone: sites.aws1.zones.z3: ") ||
		!strings.HasSuffix(out, "address-plan-check: "+broken+": 1 findings\n") {
		t.Errorf("one defect: exit %d, output %q; want 1 and an eks-zone finding", code, out)
	}

	big := filepath.Join(dir, "big.yaml")
	if err := os.WriteFile(big, bytes.Repeat([]byte("#\n"), MaxSize/2+1)[:MaxSize+1], 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"no argument":       {},
		"two arguments":     {contractPath, contractPath},
		"a missing file":    {filepath.Join(dir, "missing.yaml")},
		"1 MiB and 1 byte":  {big},
		"an unknown flag":   {"-x", contractPath},
		"-list on its own":  {"-list"},
		"a directory":       {dir},
		"-list, two files":  {"-list", contractPath, contractPath},
		"flag after a file": {contractPath, "-list"},
	} {
		if code, out, _ := run(args...); code != 2 || out != "" {
			t.Errorf("%s: exit %d, output %q; want 2 and nothing on stdout", name, code, out)
		}
	}

	code, out, _ = run("-list", contractPath)
	if code != 0 {
		t.Fatalf("-list: exit %d", code)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "address-plan-check: ") {
		t.Errorf("-list: the last line is %q, want the ok line", lines[len(lines)-1])
	}
	lines = lines[:len(lines)-1]
	for _, want := range []string{
		"10.0.0.0/12 exclusions.defaults", "10.96.0.0/12 exclusions.homelab-services",
		"10.240.0.0/12 exclusions.homelab-pods-block", "10.244.0.0/16 exclusions.homelab-pods",
		"172.16.0.0/12 exclusions.mac-networks-172", "192.168.0.0/16 exclusions.mac-networks-192",
		"192.168.1.0/24 exclusions.home-lan", "100.64.0.0/10 exclusions.tailnet",
		"10.64.0.128/26 sites.bm1.pools.lb", "10.80.0.128/26 sites.mac1.pools.lb",
	} {
		if !contains(lines, want) {
			t.Errorf("-list lacks %q", want)
		}
	}
	for i := 1; i < len(lines); i++ {
		if !listLess(t, lines[i-1], lines[i]) {
			t.Errorf("-list is not sorted at %q, %q", lines[i-1], lines[i])
		}
	}
}

// listLess orders -list lines by address, then prefix length, then path.
func listLess(t *testing.T, a, b string) bool {
	t.Helper()
	fa, fb := strings.Fields(a), strings.Fields(b)
	pa, errA := netip.ParsePrefix(fa[0])
	pb, errB := netip.ParsePrefix(fb[0])
	if errA != nil || errB != nil {
		t.Fatalf("-list lines %q, %q", a, b)
	}
	if c := pa.Addr().Compare(pb.Addr()); c != 0 {
		return c < 0
	}
	if pa.Bits() != pb.Bits() {
		return pa.Bits() < pb.Bits()
	}
	return fa[1] < fb[1]
}
