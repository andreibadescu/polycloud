package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/fakenet"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/live"
)

// testToken stands in for the CI job's GitHub token.
const testToken = "pin-check-test-token-7f3a9c"

func liveRun(w *fakenet.World, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	e := env{now: clock, live: live.Options{Dial: w.Dial, RootCAs: w.Roots, Sleep: func(time.Duration) {}}}
	code := run(append([]string{"-root", w.Root}, args...), &out, &errOut, e)
	return code, out.String(), errOut.String()
}

// TestLiveRun: a live run over a repository with one pin of every kind passes, with the Go module's exception.
func TestLiveRun(t *testing.T) {
	w := fakenet.NewWorld(t)
	code, out, errOut := liveRun(w)
	want := "pin-check: age exception: example.com/dep@v1.0.0 https://github.com/advisories/GHSA-2345-6789-cfgh\n" +
		"pin-check: ok: actions 1, images 2, os-packages 0, apt-snapshots 0, tools 2, go-mod-files 1, go-modules 1, terraform-modules 1, providers 1, exceptions 1 (live)\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
}

// TestLiveNetworkStop: with every host refused, the run stops after three lookups, and every pin still needing a
// fact fails "not checked"; with the network lost part-way, the last line says how many had connected.
func TestLiveNetworkStop(t *testing.T) {
	w := fakenet.NewWorld(t)
	for _, h := range fakenet.Hosts {
		w.Refuse(h)
	}
	code, out, _ := liveRun(w)
	if code != 1 || !strings.HasSuffix(out, "pin-check: network unreachable: no lookup connected (live)\n") ||
		!strings.Contains(out, "metadata: docker.io/library/debian@sha256:") || !strings.Contains(out, ": not checked: network unreachable\n") {
		t.Errorf("unreachable: exit %d\n%s", code, out)
	}
	if d := len(w.Dials()); d != 9 {
		t.Errorf("%d dials, not 9 (three lookups of three attempts)", d)
	}

	// GitHub answers: the action's three lookups and the tool's release connect, then registry.terraform.io,
	// api.releases.hashicorp.com and sum.golang.org fail in a row (the images failed between, then the tool reset
	// the count).
	w = fakenet.NewWorld(t)
	for _, h := range fakenet.Hosts {
		if h != "github.com" && h != "api.github.com" {
			w.Refuse(h)
		}
	}
	code, out, _ = liveRun(w)
	if code != 1 || !strings.HasSuffix(out, "pin-check: network lost: 4 lookups had connected, then 3 in a row failed (live)\n") {
		t.Errorf("lost: exit %d\n%s", code, out)
	}
}

// checkToken checks a run's requests and output: the token went to api.github.com alone, as a bearer token, and
// was printed nowhere.
func checkToken(t *testing.T, w *fakenet.World, out, errOut string) {
	t.Helper()
	for _, r := range w.Requests() {
		for k, vs := range r.Header {
			for _, v := range vs {
				if strings.Contains(v, testToken) && (r.Host != "api.github.com" || k != "Authorization") {
					t.Errorf("the token went to %s %s in %s", r.Host, r.Path, k)
				}
			}
		}
		if r.Host == "api.github.com" && r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("api.github.com %s without the token", r.Path)
		}
	}
	if strings.Contains(out, testToken) || strings.Contains(errOut, testToken) {
		t.Errorf("the token was printed:\n%s%s", out, errOut)
	}
	if _, ok := os.LookupEnv(tokenEnv); ok {
		t.Errorf("%s is still in the environment", tokenEnv)
	}
}

// TestTokenOnlyToGitHubAPI: with PIN_CHECK_GITHUB_TOKEN set, the api.github.com fake gets it as a bearer token,
// and no fake for any other host of plan 3.12 gets it in any header, though each gets requests.
func TestTokenOnlyToGitHubAPI(t *testing.T) {
	w := fakenet.NewWorld(t)
	t.Setenv(tokenEnv, testToken)
	code, out, errOut := liveRun(w)
	if code != 0 {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	checkToken(t, w, out, errOut)
	for _, h := range fakenet.Hosts {
		if h != "evil.example" && w.Count(h) == 0 {
			t.Errorf("no request to %s, so the run doesn't show it gets no token", h)
		}
	}
}

// TestTokenUnset: with the variable unset or empty, no request carries an Authorization header but a registry's
// own anonymous token.
func TestTokenUnset(t *testing.T) {
	for _, set := range []bool{false, true} {
		w := fakenet.NewWorld(t)
		if set {
			t.Setenv(tokenEnv, "")
		} else {
			os.Unsetenv(tokenEnv)
		}
		if code, out, errOut := liveRun(w); code != 0 {
			t.Errorf("exit %d\n%s%s", code, out, errOut)
		}
		for _, r := range w.Requests() {
			auth := r.Header.Get("Authorization")
			if auth != "" && !((r.Host == "registry-1.docker.io" && auth == "Bearer "+w.Hub.Token) || (r.Host == "ghcr.io" && auth == "Bearer "+w.GHCR.Token)) {
				t.Errorf("Authorization %q to %s %s", auth, r.Host, r.Path)
			}
		}
	}
}

// TestTokenRedirect: a redirect from the api.github.com fake is refused without following it, so the token never
// leaves on one.
func TestTokenRedirect(t *testing.T) {
	w := fakenet.NewWorld(t)
	w.Handle("api.github.com", func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, "https://evil.example/steal", http.StatusTemporaryRedirect)
	})
	w.Handle("evil.example", func(rw http.ResponseWriter, r *http.Request) {})
	t.Setenv(tokenEnv, testToken)
	code, out, errOut := liveRun(w)
	if code != 1 || !strings.Contains(out, "refused: a redirect from api.github.com to evil.example") {
		t.Errorf("exit %d\n%s%s", code, out, errOut)
	}
	if w.Count("evil.example") != 0 {
		t.Error("the redirect was followed")
	}
	checkToken(t, w, out, errOut)
}

// TestTokenFailures: in runs that fail every way the tool can, the output never holds the token, and a planted
// occurrence in a violation's pin is printed as ***.
func TestTokenFailures(t *testing.T) {
	status := func(code int, header map[string]string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			for k, v := range header {
				rw.Header().Set(k, v)
			}
			rw.WriteHeader(code)
			rw.Write([]byte(`{"message": "` + testToken + `"}`))
		}
	}
	cases := map[string]func(w *fakenet.World){
		"401": func(w *fakenet.World) { w.Handle("api.github.com", status(401, nil)) },
		"403 rate limit": func(w *fakenet.World) {
			w.Handle("api.github.com", status(403, map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": "1797000000"}))
		},
		"500": func(w *fakenet.World) {
			w.Handle("api.github.com", status(500, nil))
			w.Handle("registry.terraform.io", status(500, nil))
		},
		"refused connection": func(w *fakenet.World) { w.Refuse("api.github.com"); w.Refuse("registry-1.docker.io") },
		"malformed JSON": func(w *fakenet.World) {
			w.Handle("api.github.com", func(rw http.ResponseWriter, r *http.Request) { rw.Write([]byte(`{"tag_name": "` + testToken)) })
		},
		"planted": func(w *fakenet.World) {
			w.Write(t, ".github/workflows/planted.yml", "jobs:\n  a:\n    steps:\n      - uses: actions/checkout@"+testToken+"\n")
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			w := fakenet.NewWorld(t)
			setup(w)
			t.Setenv(tokenEnv, testToken)
			code, out, errOut := liveRun(w)
			if code != 1 {
				t.Errorf("exit %d\n%s", code, out)
			}
			if name == "planted" && !strings.Contains(out, ".github/workflows/planted.yml:4: action-sha: actions/checkout@***: ") {
				t.Errorf("the planted token wasn't replaced:\n%s", out)
			}
			if name == "403 rate limit" && !strings.Contains(out, "GitHub API rate limit reached; it resets at 2026-12-11T14:40:00Z") {
				t.Errorf("no reset time:\n%s", out)
			}
			checkToken(t, w, out, errOut)
		})
	}
}

// TestTokenFilter: the output filter replaces the token in anything written, recorded mode and stderr included,
// and the variable is gone from the environment after start.
func TestTokenFilter(t *testing.T) {
	var b bytes.Buffer
	redact(&b, testToken).Write([]byte("a " + testToken + " b " + testToken + "\n"))
	if b.String() != "a *** b ***\n" {
		t.Errorf("filter: %q", b.String())
	}
	t.Setenv(tokenEnv, testToken)
	code, out, errOut := runArgs("-root", t.TempDir(), "-metadata", "/no/such/"+testToken)
	if code != 2 || strings.Contains(out+errOut, testToken) || !strings.Contains(errOut, "/no/such/***") {
		t.Errorf("exit %d %q %q", code, out, errOut)
	}
	if _, ok := os.LookupEnv(tokenEnv); ok {
		t.Errorf("%s is still in the environment", tokenEnv)
	}
	t.Setenv(tokenEnv, "two words")
	if code, _, errOut := runArgs("-root", t.TempDir(), "-metadata", "x"); code != 2 || strings.Contains(errOut, "two words") {
		t.Errorf("a malformed token: %d %q", code, errOut)
	}
}
