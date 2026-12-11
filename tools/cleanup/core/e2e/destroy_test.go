package e2e

import (
	"testing"
)

// TestDestroy: destroy runs the wipe's steps 1 to 7 through delete --mode destroy, the identity last, with the same
// stop at the first blocking step and the same refusal rule, and never writes to $GITHUB_OUTPUT; it exits 3 while
// something is pending, so it is called again, and 1 on a failure (REPO-8).
func TestDestroy(t *testing.T) {
	destroy := func(e *env) result { return e.run("destroy", "--root", e.root, "--clouds", "fakea") }
	t.Run("deletes_every_step_identity_last", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakea", e.fixture("fakea"))
		r := destroy(e)
		want := "inventory full,delete destroy 1 fakea-vm,delete destroy 1 fakea-disk,delete destroy 2 fakea-export," +
			"delete destroy 3 fakea-budget,delete destroy 4 fakea-index,delete destroy 5 fakea-user," +
			"delete destroy 6 fakea-trust,delete destroy 7 fakea-identity"
		if r.code != 0 || r.last() != "cleanup: result success" || joined(r.calls["fakea"]) != want ||
			len(r.calls["fakeb"]) != 0 || len(r.states["fakea"].Records) != 0 || r.outputs != "" ||
			!r.has("cloud fakea: mode destroy, deletion on") || r.index("cleanup destroy at ", true) != 0 {
			t.Errorf("%s\noutputs %q", r, r.outputs)
		}
	})
	t.Run("pending_exits_3", func(t *testing.T) {
		e := newEnv(t)
		st := e.fixture("fakea")
		st.Pending = []string{"fakea-export"}
		e.state("fakea", st)
		r := destroy(e)
		if r.code != 3 || r.last() != "cleanup: result success" ||
			joined(r.calls["fakea"]) != "inventory full,delete destroy 1 fakea-vm,delete destroy 1 fakea-disk,delete destroy 2 fakea-export" {
			t.Errorf("first call\n%s", r)
		}
		n := len(r.calls["fakea"])
		r = destroy(e)
		if r.code != 0 || joined(since(r.calls["fakea"], n)) != "inventory full,delete destroy 3 fakea-budget,"+
			"delete destroy 4 fakea-index,delete destroy 5 fakea-user,delete destroy 6 fakea-trust,delete destroy 7 fakea-identity" {
			t.Errorf("called again\n%s", r)
		}
	})
	t.Run("failure_exits_1", func(t *testing.T) {
		e := newEnv(t)
		st := e.fixture("fakea")
		st.Refuse = map[string]string{"fakea-index": "AccessDenied"}
		e.state("fakea", st)
		r := destroy(e)
		if r.code != 1 || r.last() != "cleanup: result failure: deletion failed fakea" ||
			joined(since(r.calls["fakea"], 5)) != "delete destroy 4 fakea-index" ||
			!r.has("delete step 4 fake:index global pc-aws1-baseline-4 site aws1 expires idle error AccessDenied") {
			t.Errorf("%s", r)
		}
	})
	t.Run("listed_refusal_exits_0", func(t *testing.T) {
		e := newEnv(t)
		e.contract("fakea", "on", refusals)
		st := e.fixture("fakea")
		st.Refuse = map[string]string{"fakea-disk": "DefaultResource"}
		e.state("fakea", st)
		r := destroy(e)
		if r.code != 0 || r.last() != "cleanup: result success" || len(r.calls["fakea"]) != 9 ||
			!r.has("kept refused DefaultResource fake:disk us-east-1 "+hash("fakea", "fakea-disk")) {
			t.Errorf("%s", r)
		}
	})
}
