package addressplan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const contractPath = "../../contracts/sites.yaml"

func readContractT(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read the contract: %v", err)
	}
	return data
}

func TestContract(t *testing.T) {
	r := Check(readContractT(t))
	for _, f := range r.Findings {
		t.Error(FormatFinding(contractPath, f))
	}
	if r.Active != 12 || r.Reserved != 12 || r.Leaves != 90 {
		t.Errorf("got %d active, %d reserved sites and %d leaves, want 12, 12 and 90", r.Active, r.Reserved, r.Leaves)
	}
}

// A fixture is a set of changes to the real contract and the exact findings they must produce.
type fixture struct {
	changes [][]string
	expects []string // "rule path other"
}

func loadFixture(path string) (fixture, error) {
	var fx fixture
	data, err := os.ReadFile(path)
	if err != nil {
		return fx, err
	}
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		switch {
		case f[0] == "set" && len(f) == 3, f[0] == "delete" && len(f) == 2:
			fx.changes = append(fx.changes, f)
		case f[0] == "expect" && (len(f) == 3 || len(f) == 4):
			other := ""
			if len(f) == 4 {
				other = f[3]
			}
			fx.expects = append(fx.expects, f[1]+" "+f[2]+" "+other)
		default:
			return fx, fmt.Errorf("line %d: not set <path> <scalar>, delete <path> or expect <rule> <path> [<other>]", i+1)
		}
	}
	return fx, nil
}

// apply makes one change to the tree. set replaces a scalar or adds the key, and any missing parent mappings, at
// the end of its mapping; delete removes a key and everything under it.
func apply(root *Node, change []string) error {
	keys := strings.Split(change[1], ".")
	n := root
	for _, k := range keys[:len(keys)-1] {
		child := n.Fields[k]
		switch {
		case child == nil && change[0] == "set":
			child = &Node{Kind: Map, Fields: map[string]*Node{}}
			n.Keys = append(n.Keys, k)
			n.Fields[k] = child
		case child == nil:
			return fmt.Errorf("delete of a missing path %s", change[1])
		case child.Kind != Map:
			return fmt.Errorf("%s goes through a scalar", change[1])
		}
		n = child
	}
	last := keys[len(keys)-1]
	old := n.Fields[last]
	if change[0] == "delete" {
		if old == nil {
			return fmt.Errorf("delete of a missing path %s", change[1])
		}
		delete(n.Fields, last)
		for i, k := range n.Keys {
			if k == last {
				n.Keys = append(n.Keys[:i], n.Keys[i+1:]...)
				break
			}
		}
		return nil
	}
	v, kind := parseScalar(change[2])
	if kind != "" {
		return fmt.Errorf("set value: %s", kind)
	}
	switch {
	case old == nil:
		n.Keys = append(n.Keys, last)
	case old.Kind == Map:
		return fmt.Errorf("set would replace the mapping %s", change[1])
	default:
		v.Line = old.Line
	}
	n.Fields[last] = v
	return nil
}

func fixturePaths(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("testdata/mutations/*.txt")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(paths)
	return paths
}

func TestFixtures(t *testing.T) {
	contract := readContractT(t)
	for _, path := range fixturePaths(t) {
		name := strings.TrimSuffix(filepath.Base(path), ".txt")
		t.Run(name, func(t *testing.T) {
			fx, err := loadFixture(path)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			root, err := Parse(contract)
			if err != nil {
				t.Fatalf("parse the contract: %v", err)
			}
			for _, ch := range fx.changes {
				if err := apply(root, ch); err != nil {
					t.Fatalf("%s: %v", path, err)
				}
			}
			r := CheckTree(root)
			var got []string
			for _, f := range r.Findings {
				t.Log(FormatFinding(contractPath, f))
				got = append(got, f.Rule+" "+f.Path+" "+f.Other)
			}
			want := append([]string(nil), fx.expects...)
			sort.Strings(got)
			sort.Strings(want)
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("findings differ\ngot:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "),
					strings.Join(want, "\n  "))
			}
		})
	}
}

func TestRuleCoverage(t *testing.T) {
	expected := map[string]bool{}
	for _, path := range fixturePaths(t) {
		fx, err := loadFixture(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if len(fx.changes) == 0 || len(fx.expects) == 0 {
			t.Errorf("%s needs at least one change and one expect", path)
		}
		for _, e := range fx.expects {
			rule := strings.Fields(e)[0]
			if !contains(Rules, rule) {
				t.Errorf("%s expects the unknown rule %s", path, rule)
			}
			expected[rule] = true
		}
	}
	for _, rule := range Rules {
		if rule != "syntax" && !expected[rule] {
			t.Errorf("no fixture expects rule %s", rule)
		}
	}
}
