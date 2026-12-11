package e2e

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, mode); err != nil {
		t.Fatal(err)
	}
}

func fileSum(t *testing.T, path string) [32]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

// TestAdapterDiscovery: the core finds its adapters as the regular, executable files cleanup-<c> in its own
// directory. The two fake adapters built next to a copy of the test build are both called, a third copy added to the
// directory is called with no change to the core, and a non-executable file and a symlink are refused (D10).
func TestAdapterDiscovery(t *testing.T) {
	e := newEnv(t)
	e.bin = t.TempDir()
	for _, name := range []string{"cleanup", "cleanup-fakea", "cleanup-fakeb"} {
		copyFile(t, filepath.Join(bin, name), filepath.Join(e.bin, name), 0o755)
	}
	core := fileSum(t, filepath.Join(e.bin, "cleanup"))
	r := e.run("run", "--root", e.root)
	if r.code != 0 || len(r.calls["fakea"]) != 1 || len(r.calls["fakeb"]) != 1 {
		t.Fatalf("both fake adapters weren't called\n%s", r)
	}

	copyFile(t, filepath.Join(bin, "cleanup-fakea"), filepath.Join(e.bin, "cleanup-fakec"), 0o755)
	e.contract("fakec", "on", "")
	e.vars["LAB_ACTIVE_CLOUDS"] = "fakea,fakeb,fakec"
	r = e.run("run", "--root", e.root)
	if r.code != 0 || len(r.calls["fakec"]) != 1 || !r.has("cloud fakec: mode hourly, deletion on") {
		t.Errorf("the added adapter wasn't called\n%s", r)
	}
	if fileSum(t, filepath.Join(e.bin, "cleanup")) != core {
		t.Error("the core changed")
	}

	copyFile(t, filepath.Join(bin, "cleanup-fakea"), filepath.Join(e.bin, "cleanup-fakex"), 0o644)
	if err := os.Symlink(filepath.Join(e.bin, "cleanup-fakea"), filepath.Join(e.bin, "cleanup-fakey")); err != nil {
		t.Fatal(err)
	}
	e.contract("fakex", "on", "")
	e.contract("fakey", "on", "")
	e.vars["LAB_ACTIVE_CLOUDS"] = "fakea,fakex,fakey"
	r = e.run("run", "--root", e.root)
	if r.code != 1 || r.last() != "cleanup: result failure: no adapter fakex; no adapter fakey" ||
		len(r.calls["fakex"]) != 0 || len(r.calls["fakey"]) != 0 || len(r.calls["fakea"]) != 3 {
		t.Errorf("a non-executable file or a symlink was used\n%s", r)
	}
}

// TestMissingAdapter: a listed cloud with no cleanup-<c> next to the core fails the run, and the other clouds are
// still processed (D7).
func TestMissingAdapter(t *testing.T) {
	e := newEnv(t)
	e.vars["LAB_ACTIVE_CLOUDS"] = "fakea,fakec"
	e.state("fakea", fakeState{Records: records(persistent("p-1", "fake:export", 2))})
	r := e.run("run", "--root", e.root)
	if r.code != 1 || r.last() != "cleanup: result failure: no adapter fakec" ||
		!r.has("cloud fakec: no adapter cleanup-fakec next to the core") ||
		strings.Join(r.calls["fakea"], ",") != "inventory hourly" || !r.has("count persistent fake:export global 1") {
		t.Errorf("%s", r)
	}
}

// TestMalformedCloudList: LAB_ACTIVE_CLOUDS that isn't a list of clouds fails the run without touching any cloud
// (D7).
func TestMalformedCloudList(t *testing.T) {
	for _, list := range []string{"fakea,,fakeb", "fakea fakeb", "fakea,FAKEB", "fakea,fakea", "../x", ",", "fakea,",
		"x", "fakea;fakeb"} {
		e := newEnv(t)
		e.vars["LAB_ACTIVE_CLOUDS"] = list
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: cloud list malformed" || len(r.calls) != 0 ||
			len(list) > 2 && strings.Contains(r.stdout, list) || r.stderr != "" {
			t.Errorf("LAB_ACTIVE_CLOUDS %q\n%s", list, r)
		}
	}
}
