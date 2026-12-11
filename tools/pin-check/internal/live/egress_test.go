package live

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/fakenet"
)

func noSleep(time.Duration) {}

func fakeClient(n *fakenet.Net, token string) *Client {
	return NewClient(Options{Token: token, Dial: n.Dial, RootCAs: n.Roots, Sleep: noSleep})
}

func fakeSource(n *fakenet.Net, token string) *Source {
	return New(Options{Token: token, Dial: n.Dial, RootCAs: n.Roots, Sleep: noSleep}, "2026-12-10")
}

// fakeResolver is a DNS server in the test process that answers every query with an A record for 127.0.0.1 (unless
// aaaaOnly) and an AAAA record for ::1, whatever the query asks. It records the query types.
func fakeResolver(aaaaOnly bool) (*net.Resolver, func() []uint16) {
	var mu sync.Mutex
	var types []uint16
	serve := func(c net.Conn) {
		defer c.Close()
		for {
			var l [2]byte
			if _, err := io.ReadFull(c, l[:]); err != nil {
				return
			}
			q := make([]byte, int(l[0])<<8|int(l[1]))
			if _, err := io.ReadFull(c, q); err != nil || len(q) < 12 {
				return
			}
			end := 12
			for end < len(q) && q[end] != 0 {
				end += int(q[end]) + 1
			}
			end += 5
			if end > len(q) {
				return
			}
			mu.Lock()
			types = append(types, uint16(q[end-4])<<8|uint16(q[end-3]))
			mu.Unlock()
			count := byte(2)
			if aaaaOnly {
				count = 1
			}
			resp := append([]byte{q[0], q[1], 0x81, 0x80, 0, 1, 0, count, 0, 0, 0, 0}, q[12:end]...)
			rr := func(typ byte, ip []byte) {
				resp = append(resp, 0xc0, 0x0c, 0, typ, 0, 1, 0, 0, 0, 60, 0, byte(len(ip)))
				resp = append(resp, ip...)
			}
			if !aaaaOnly {
				rr(1, net.IPv4(127, 0, 0, 1).To4())
			}
			rr(28, net.IPv6loopback)
			if _, err := c.Write(append([]byte{byte(len(resp) >> 8), byte(len(resp))}, resp...)); err != nil {
				return
			}
		}
	}
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		a, b := net.Pipe()
		go serve(b)
		return a, nil
	}}
	return r, func() []uint16 {
		mu.Lock()
		defer mu.Unlock()
		return append([]uint16(nil), types...)
	}
}

// TestEgressDialsIPv4Only: with a resolver that returns both A and AAAA records, the dialer connects to the IPv4
// address only, and with only an AAAA record it makes no connection at all. The control hook sees the address
// actually dialled, so the production hook refuses the loopback address the name resolves to.
func TestEgressDialsIPv4Only(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	addr := "egress.pin-check.test:" + port
	ctx := context.Background()

	var seen []string
	record := func(network, address string, _ syscall.RawConn) error {
		seen = append(seen, network+" "+address)
		if network != "tcp4" || address != ln.Addr().String() {
			return errEgress
		}
		return nil
	}

	resolver, types := fakeResolver(false)
	conn, err := newDialer(resolver, record)(ctx, "tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.Close()
	if len(seen) != 1 || seen[0] != "tcp4 "+ln.Addr().String() {
		t.Errorf("addresses dialled: %q, want only the IPv4 one", seen)
	}
	for _, typ := range types() {
		if typ != 1 {
			t.Errorf("the resolver was asked for record type %d, not only A", typ)
		}
	}

	seen = nil
	resolver, _ = fakeResolver(true)
	if _, err := newDialer(resolver, record)(ctx, "tcp", addr); err == nil {
		t.Error("an AAAA-only name connected")
	}
	if len(seen) != 0 {
		t.Errorf("an AAAA-only name dialled %q", seen)
	}

	resolver, _ = fakeResolver(false)
	if _, err := newDialer(resolver, egressControl)(ctx, "tcp", addr); !errors.Is(err, errEgress) {
		t.Errorf("the guard let a name that resolves to loopback through: %v", err)
	}
}

// TestEgressRefusesIPv6: every IPv6 address is refused, public ones included, and so is any network but tcp4.
func TestEgressRefusesIPv6(t *testing.T) {
	for _, a := range []string{"[2606:4700:4700::1111]:443", "[2001:db8::1]:443", "[2a00:1450::1]:443", "[::1]:443",
		"[fe80::1]:443", "[fd00::1]:443", "[::ffff:8.8.8.8]:443", "[::]:443"} {
		if err := egressControl("tcp4", a, nil); err == nil {
			t.Errorf("%s allowed", a)
		}
	}
	for _, network := range []string{"tcp", "tcp6", "udp4"} {
		if err := egressControl(network, "8.8.8.8:443", nil); err == nil {
			t.Errorf("network %s allowed", network)
		}
	}
}

// TestEgressRefusesPrivateIPv4: one address from each refused IPv4 range is refused, and public addresses pass.
func TestEgressRefusesPrivateIPv4(t *testing.T) {
	for _, a := range []string{"0.1.2.3", "10.1.2.3", "100.64.0.1", "100.100.100.100", "100.127.255.254", "127.0.0.1",
		"169.254.169.254", "172.16.0.1", "172.31.255.254", "192.168.200.1", "192.168.64.1", "224.0.0.251",
		"239.255.255.250", "240.0.0.1", "255.255.255.255"} {
		if err := egressControl("tcp4", a+":443", nil); !errors.Is(err, errEgress) {
			t.Errorf("%s allowed", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "140.82.112.3", "104.16.0.1", "100.128.0.1", "172.32.0.1", "11.0.0.1"} {
		if err := egressControl("tcp4", a+":443", nil); err != nil {
			t.Errorf("%s refused: %v", a, err)
		}
	}
	if err := egressControl("tcp4", "not-an-address", nil); err == nil {
		t.Error("an unparsable address allowed")
	}
}

// TestEgressHosts: a host off the allowlist, another port and http:// are refused before any lookup or connection.
func TestEgressHosts(t *testing.T) {
	n := fakenet.New(t)
	n.JSON("evil.example", "/x", `{}`)
	c := fakeClient(n, "")
	for _, u := range []string{"https://evil.example/x", "http://api.github.com/x", "https://api.github.com:8443/x",
		"https://user@api.github.com/x", "ftp://github.com/x"} {
		if _, err := c.Get(u, nil); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s: %v", u, err)
		}
	}
	if d := n.Dials(); len(d) != 0 {
		t.Errorf("dialled %q", d)
	}
}

// TestEgressRedirects: Docker Hub blob redirects to either pull CDN are followed without the Authorization header,
// GHCR's to its CDN too, and any other redirect is refused without following it.
func TestEgressRedirects(t *testing.T) {
	n := fakenet.New(t)
	hub := n.NewRegistry("registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com", "production.cloudfront.docker.com")
	ghcr := n.NewRegistry("ghcr.io", "ghcr.io", "pkg-containers.githubusercontent.com")
	s := fakeSource(n, "")
	hubPin := "docker.io/library/debian@" + hub.Image("2026-10-01T00:00:00Z", "2026-10-02T00:00:00Z")
	if img, err := s.Image(hubPin); err != nil || img.Created != "2026-10-02" {
		t.Fatalf("Docker Hub image: %+v %v", img, err)
	}
	if img, err := s.Image("ghcr.io/x/y@" + ghcr.Image("2026-10-01T00:00:00Z", "")); err != nil || img.Created != "2026-10-01" {
		t.Fatalf("GHCR image: %+v %v", img, err)
	}
	// Two configs each: Docker Hub's go one to each CDN, GHCR's both to its own.
	for h, want := range map[string]int{"production.cloudflare.docker.com": 1, "production.cloudfront.docker.com": 1, "pkg-containers.githubusercontent.com": 2} {
		if n.Count(h) != want {
			t.Errorf("%s got %d requests, not %d", h, n.Count(h), want)
		}
	}
	for _, r := range n.Requests() {
		if strings.Contains(r.Host, "production.") || strings.HasPrefix(r.Host, "pkg-") {
			if r.Header.Get("Authorization") != "" {
				t.Errorf("Authorization sent across a redirect to %s", r.Host)
			}
		}
	}

	for _, to := range []string{"evil.example", "github.com", "ghcr.io"} {
		n2 := fakenet.New(t)
		hub2 := n2.NewRegistry("registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com")
		hub2.BlobRedirectTo = to
		pin := "docker.io/library/debian@" + hub2.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
		if _, err := fakeSource(n2, "").Image(pin); err == nil || !strings.Contains(err.Error(), "refused: a redirect") {
			t.Errorf("redirect to %s: %v", to, err)
		}
		if n2.Count(to) != 0 {
			t.Errorf("the redirect to %s was followed", to)
		}
	}

	n3 := fakenet.New(t)
	n3.Handle("api.github.com", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://api.github.com/elsewhere", http.StatusMovedPermanently)
	})
	if _, err := fakeClient(n3, "").Get("https://api.github.com/repos/a/b/releases/tags/v1", nil); err == nil || !strings.Contains(err.Error(), "refused: a redirect") {
		t.Errorf("GitHub API redirect: %v", err)
	}
	if n3.Count("api.github.com") != 1 {
		t.Errorf("the GitHub API redirect was followed")
	}
}

// TestEgressBodyLimit: a response over 8 MiB is refused; one of exactly 8 MiB is read.
func TestEgressBodyLimit(t *testing.T) {
	n := fakenet.New(t)
	n.Route("proxy.golang.org", "/big", 200, "", make([]byte, maxBody+1))
	n.Route("proxy.golang.org", "/fits", 200, "", make([]byte, maxBody))
	c := fakeClient(n, "")
	if _, err := c.Get("https://proxy.golang.org/big", nil); err == nil || !strings.Contains(err.Error(), "over 8 MiB") {
		t.Errorf("over 8 MiB: %v", err)
	}
	if r, err := c.Get("https://proxy.golang.org/fits", nil); err != nil || len(r.Body) != maxBody {
		t.Errorf("8 MiB: %v", err)
	}
}

// TestEgressNoNetwork: the no-network stop counts lookups that failed to connect, in any order (plan 3.3).
func TestEgressNoNetwork(t *testing.T) {
	get := func(c *Client, host string) error {
		_, err := c.Get("https://"+host+"/x", nil)
		return err
	}
	setup := func() (*fakenet.Net, *Client) {
		n := fakenet.New(t)
		n.Refuse("sum.golang.org")
		n.Refuse("proxy.golang.org")
		n.Refuse("github.com")
		n.JSON("api.github.com", "/x", `{}`)
		return n, fakeClient(n, "")
	}

	// Three failed connections to two hosts, none connected before: network unreachable.
	n, c := setup()
	get(c, "sum.golang.org")
	get(c, "sum.golang.org")
	if down, _, _ := c.Network(); down {
		t.Fatal("stopped after two lookups")
	}
	if err := get(c, "proxy.golang.org"); err == nil || !strings.Contains(err.Error(), "no connection: refused") {
		t.Errorf("third lookup: %v", err)
	}
	if down, connected, failed := c.Network(); !down || connected != 0 || failed != 3 {
		t.Errorf("unreachable: %v %d %d", down, connected, failed)
	}
	dials := len(n.Dials())
	if err := get(c, "api.github.com"); err != errNetDown || err.Error() != "not checked: network unreachable" {
		t.Errorf("after the stop: %v", err)
	}
	if len(n.Dials()) != dials {
		t.Error("a lookup was made after the stop")
	}
	// Each failed lookup made 3 attempts.
	if dials != 9 {
		t.Errorf("%d dials for three lookups, not 9", dials)
	}

	// Three failures on one host, then one on a second: the stop comes at the fourth.
	_, c = setup()
	for i := 0; i < 3; i++ {
		get(c, "sum.golang.org")
	}
	if down, _, _ := c.Network(); down {
		t.Fatal("stopped with one host")
	}
	get(c, "github.com")
	if down, connected, failed := c.Network(); !down || connected != 0 || failed != 4 {
		t.Errorf("fourth: %v %d %d", down, connected, failed)
	}

	// A lookup that connects resets the count; three failures after it on two hosts: network lost.
	_, c = setup()
	get(c, "sum.golang.org")
	get(c, "sum.golang.org")
	if err := get(c, "api.github.com"); err != nil {
		t.Fatal(err)
	}
	get(c, "proxy.golang.org")
	get(c, "proxy.golang.org")
	if down, _, _ := c.Network(); down {
		t.Fatal("the success didn't reset the count")
	}
	get(c, "github.com")
	if down, connected, failed := c.Network(); !down || connected != 1 || failed != 3 {
		t.Errorf("lost: %v %d %d", down, connected, failed)
	}

	// An HTTP status is no connection failure.
	n = fakenet.New(t)
	c = fakeClient(n, "")
	for _, h := range []string{"sum.golang.org", "proxy.golang.org", "index.golang.org", "github.com"} {
		get(c, h)
	}
	if down, connected, _ := c.Network(); down || connected != 4 {
		t.Errorf("404s: %v %d", down, connected)
	}
}

// TestEgressRetries: a 5xx or 429 is retried up to 3 attempts, waiting 2 s then 4 s or Retry-After up to 30 s, and
// a GitHub rate limit fails at once, naming the reset time, and stops later GitHub API lookups.
func TestEgressRetries(t *testing.T) {
	n := fakenet.New(t)
	var waits []time.Duration
	c := NewClient(Options{Dial: n.Dial, RootCAs: n.Roots, Sleep: func(d time.Duration) { waits = append(waits, d) }})
	n.Route("proxy.golang.org", "/x", 503, "", nil)
	if _, err := c.Get("https://proxy.golang.org/x", nil); err == nil || err.Error() != "GET https://proxy.golang.org/x: HTTP 503" {
		t.Errorf("503: %v", err)
	}
	if n.Count("proxy.golang.org") != 3 || len(waits) != 2 || waits[0] != 2*time.Second || waits[1] != 4*time.Second {
		t.Errorf("attempts %d, waits %v", n.Count("proxy.golang.org"), waits)
	}

	waits = nil
	n.Handle("sum.golang.org", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	c.Get("https://sum.golang.org/x", nil)
	if len(waits) != 2 || waits[0] != 30*time.Second {
		t.Errorf("Retry-After waits %v", waits)
	}

	n.Handle("api.github.com", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Ratelimit-Remaining", "0")
		w.Header().Set("X-Ratelimit-Reset", "1797000000")
		w.WriteHeader(http.StatusForbidden)
	})
	_, err := c.Get("https://api.github.com/repos/a/b/releases/tags/v1", nil)
	if err == nil || err.Error() != "GitHub API rate limit reached; it resets at 2026-12-11T14:40:00Z" {
		t.Errorf("rate limit: %v", err)
	}
	if _, err2 := c.Get("https://api.github.com/advisories/x", nil); err2 != err {
		t.Errorf("after the rate limit: %v", err2)
	}
	if n.Count("api.github.com") != 1 {
		t.Errorf("%d GitHub API requests, not 1", n.Count("api.github.com"))
	}
}

// TestEgressDockerHubReserve: Docker Hub's ratelimit-remaining below 40 stops every later Docker Hub request and
// fails the remaining Docker Hub pins; 40 and no header keep reading; an empty or malformed count stops too.
func TestEgressDockerHubReserve(t *testing.T) {
	cases := []struct {
		remaining, want string
	}{
		{"39;w=3600", "not checked: Docker Hub pull reserve reached (39 left)"},
		{"0;w=3600", "not checked: Docker Hub pull reserve reached (0 left)"},
		{";w=21600", "not checked: Docker Hub pull count unreadable"},
		{"abc", "not checked: Docker Hub pull count unreadable"},
		{"-5;w=3600", "not checked: Docker Hub pull count unreadable"},
		{"40;w=3600", ""},
		{"76", ""},
		{"", ""},
	}
	for _, tc := range cases {
		n := fakenet.New(t)
		hub := n.NewRegistry("registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com")
		ghcr := n.NewRegistry("ghcr.io", "ghcr.io", "pkg-containers.githubusercontent.com")
		hub.Remaining = tc.remaining
		first := "docker.io/library/debian@" + hub.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
		second := "docker.io/library/alpine@" + hub.Image("2026-10-02T00:00:00Z", "2026-10-02T00:00:00Z")
		own := "ghcr.io/x/y@" + ghcr.Image("2026-10-01T00:00:00Z", "")
		s := fakeSource(n, "")
		_, err1 := s.Image(first)
		hubRequests := n.Count("registry-1.docker.io") + n.Count("auth.docker.io") + n.Count("production.cloudflare.docker.com")
		_, err2 := s.Image(second)
		_, err3 := s.Image(own)
		if tc.want == "" {
			if err1 != nil || err2 != nil || err3 != nil {
				t.Errorf("%q: %v, %v, %v", tc.remaining, err1, err2, err3)
			}
			continue
		}
		if err1 == nil || err1.Error() != tc.want || err2 == nil || err2.Error() != tc.want {
			t.Errorf("%q: %v, %v", tc.remaining, err1, err2)
		}
		after := n.Count("registry-1.docker.io") + n.Count("auth.docker.io") + n.Count("production.cloudflare.docker.com")
		if after != hubRequests {
			t.Errorf("%q: %d Docker Hub requests after the stop", tc.remaining, after-hubRequests)
		}
		if n.Count("registry-1.docker.io") != 2 { // the ping, then the index (the token comes from auth.docker.io)
			t.Errorf("%q: %d requests to registry-1.docker.io, not 2", tc.remaining, n.Count("registry-1.docker.io"))
		}
		if err3 != nil {
			t.Errorf("%q: GHCR stopped too: %v", tc.remaining, err3)
		}
	}
}
