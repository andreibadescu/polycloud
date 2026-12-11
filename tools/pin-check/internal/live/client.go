// Package live gives pin-check its release facts in live mode (plan 3.12): it asks the servers that recorded each
// release, over HTTPS, through one guarded HTTP client. The client reaches only a fixed list of public hosts, over
// IPv4 only, never a private, LAN, tailnet or loopback address, and sends no credential but a registry's anonymous
// pull token and, in CI only, the job's GitHub token to api.github.com.
package live

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	maxBody        = 8 << 20
	connectTimeout = 10 * time.Second
	requestTimeout = 30 * time.Second
	attempts       = 3
	maxRetryAfter  = 30 * time.Second
	userAgent      = "polycloud-pin-check"
	githubAPI      = "api.github.com"
	dockerHubAPI   = "registry-1.docker.io"
	hubReserve     = 40
)

var (
	// allowedHosts are the only hosts the client connects to (plan 3.12).
	allowedHosts = map[string]bool{
		"github.com": true, "api.github.com": true,
		"registry-1.docker.io": true, "auth.docker.io": true,
		"production.cloudflare.docker.com": true, "production.cloudfront.docker.com": true,
		"ghcr.io": true, "pkg-containers.githubusercontent.com": true,
		"proxy.golang.org": true, "sum.golang.org": true, "index.golang.org": true,
		"registry.terraform.io": true, "api.releases.hashicorp.com": true,
	}
	// dockerHubHosts are the hosts the Docker Hub pull reserve stops.
	dockerHubHosts = map[string]bool{
		"registry-1.docker.io": true, "auth.docker.io": true,
		"production.cloudflare.docker.com": true, "production.cloudfront.docker.com": true,
	}
	// blobRedirects are the only redirects followed: a registry's blob download to its pull CDNs.
	blobRedirects = map[string]map[string]bool{
		"registry-1.docker.io": {"production.cloudflare.docker.com": true, "production.cloudfront.docker.com": true},
		"ghcr.io":              {"pkg-containers.githubusercontent.com": true},
	}
	// registryHosts are the hosts that may get a registry's anonymous pull token.
	registryHosts = map[string]bool{"registry-1.docker.io": true, "ghcr.io": true}
	// blocked are the IPv4 ranges the dialer refuses: this network, private ranges, the tailnet, loopback,
	// link-local, multicast and the reserved range with broadcast.
	blocked = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("240.0.0.0/4"),
	}
)

// errEgress is the dialer's refusal of an address.
var errEgress = errors.New("address refused by the egress guard")

// egressControl runs on every socket before it connects, with the address actually dialled: only TCP over IPv4 to
// a public address passes.
func egressControl(network, address string, _ syscall.RawConn) error {
	if network != "tcp4" {
		return errEgress
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return errEgress
	}
	a := ap.Addr()
	if !a.Is4() {
		return errEgress
	}
	for _, p := range blocked {
		if p.Contains(a) {
			return errEgress
		}
	}
	return nil
}

// newDialer returns a dial function that always dials tcp4, so Go resolves only A records and never opens an IPv6
// connection, with control checking each address dialled. A nil resolver is Go's own.
func newDialer(resolver *net.Resolver, control func(network, address string, c syscall.RawConn) error) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: connectTimeout, Resolver: resolver, Control: control}
	return func(ctx context.Context, _, addr string) (net.Conn, error) {
		return d.DialContext(ctx, "tcp4", addr)
	}
}

// Options configures the live source. Only Token is set in production; the rest stand in for the network in tests.
type Options struct {
	// Token is the CI job's GitHub token, sent to api.github.com alone; "" sends none.
	Token string
	// Dial replaces the guarded IPv4 dialer; RootCAs the system roots; Sleep the wait between attempts.
	Dial    func(ctx context.Context, network, addr string) (net.Conn, error)
	RootCAs *x509.CertPool
	Sleep   func(time.Duration)
}

// refusal is an error the client raises itself, before or instead of a request: it is never retried and never
// counts as a failed connection. A bare refusal is printed as it is; any other names the URL.
type refusal struct {
	msg  string
	bare bool
}

func (r *refusal) Error() string { return r.msg }

var errNetDown = &refusal{msg: "not checked: network unreachable", bare: true}

// Client is the one HTTP client every source uses. Requests are made one at a time.
type Client struct {
	hc    *http.Client
	token string
	sleep func(time.Duration)
	dials atomic.Int64

	connected int      // lookups that connected
	streak    []string // the hosts of the lookups that failed to connect in a row
	down      bool     // no lookup is made any more: the network is unreachable or lost

	hubStop *refusal // set once Docker Hub's pull count is below the reserve or unreadable
	ghStop  *refusal // set once GitHub's API rate limit is reached
}

// NewClient returns the guarded client.
func NewClient(o Options) *Client {
	c := &Client{token: o.Token, sleep: o.Sleep}
	if c.sleep == nil {
		c.sleep = time.Sleep
	}
	dial := o.Dial
	if dial == nil {
		dial = newDialer(nil, egressControl)
	}
	tr := &http.Transport{
		Proxy: nil, // never a proxy from the environment
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dial(ctx, network, addr)
			if err == nil {
				c.dials.Add(1)
			}
			return conn, err
		},
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: o.RootCAs},
		TLSHandshakeTimeout:    connectTimeout,
		MaxResponseHeaderBytes: 1 << 20,
		IdleConnTimeout:        30 * time.Second,
	}
	c.hc = &http.Client{Transport: &guard{c: c, base: tr}, CheckRedirect: c.checkRedirect, Timeout: requestTimeout}
	return c
}

// Network reports whether the client stopped looking up because lookups failed to connect, how many lookups had
// connected before, and how many failed in a row.
func (c *Client) Network() (down bool, connected, failed int) {
	return c.down, c.connected, len(c.streak)
}

// guard checks every request the client sends, redirects included, before it leaves: HTTPS to an allowed host, no
// Docker Hub request after the reserve stop, and an Authorization header only where one may go. It reads Docker
// Hub's pull count from each manifest response.
type guard struct {
	c    *Client
	base http.RoundTripper
}

func (g *guard) RoundTrip(req *http.Request) (*http.Response, error) {
	c := g.c
	host := req.URL.Hostname()
	switch {
	case req.URL.Scheme != "https":
		return nil, &refusal{msg: "refused: not https"}
	case !allowedHosts[host] || (req.URL.Port() != "" && req.URL.Port() != "443"):
		return nil, &refusal{msg: "refused: host " + req.URL.Host + " isn't on the allowlist"}
	case dockerHubHosts[host] && c.hubStop != nil:
		return nil, c.hubStop
	}
	for _, auth := range req.Header.Values("Authorization") {
		github := c.token != "" && auth == "Bearer "+c.token
		if (github && host != githubAPI) || (!github && !registryHosts[host]) {
			return nil, &refusal{msg: "refused: an Authorization header for " + host}
		}
	}
	resp, err := g.base.RoundTrip(req)
	if err == nil && host == dockerHubAPI && strings.Contains(req.URL.Path, "/manifests/") {
		c.readReserve(resp.Header)
	}
	return resp, err
}

// readReserve reads Docker Hub's ratelimit-remaining, "<n>;w=<seconds>", and stops Docker Hub reads below the
// reserve or when the count is unreadable. No header means the read isn't metered.
func (c *Client) readReserve(h http.Header) {
	v, ok := h[http.CanonicalHeaderKey("ratelimit-remaining")]
	if !ok {
		return
	}
	s := ""
	if len(v) > 0 {
		s, _, _ = strings.Cut(v[0], ";")
		s = strings.TrimSpace(s)
	}
	n, err := strconv.Atoi(s)
	if s == "" || strings.Trim(s, "0123456789") != "" || err != nil {
		c.hubStop = &refusal{msg: "not checked: Docker Hub pull count unreadable", bare: true}
		return
	}
	if n < hubReserve {
		c.hubStop = &refusal{msg: fmt.Sprintf("not checked: Docker Hub pull reserve reached (%d left)", n), bare: true}
	}
}

// checkRedirect follows only a registry's blob download to its pull CDNs, at most 3 times, and never carries an
// Authorization header across.
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	from := via[0].URL
	cdns := blobRedirects[from.Hostname()]
	if len(via) > 3 || cdns == nil || !strings.Contains(from.Path, "/blobs/") || req.URL.Scheme != "https" || !cdns[req.URL.Hostname()] {
		return &refusal{msg: "refused: a redirect from " + via[len(via)-1].URL.Host + " to " + req.URL.Host}
	}
	req.Header.Del("Authorization")
	return nil
}

// Response is a response read in full.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Get fetches rawURL with the extra headers. It makes up to 3 attempts on a connection error, a 429 or a 5xx, and
// returns any other status for the caller to read. Its errors name the URL and what failed, never a header, a body
// or the environment.
func (c *Client) Get(rawURL string, header http.Header) (*Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil, fmt.Errorf("GET %s: refused: not an https URL", rawURL)
	}
	host := u.Hostname()
	switch {
	case !allowedHosts[host] || (u.Port() != "" && u.Port() != "443"):
		return nil, fmt.Errorf("GET %s: refused: host %s isn't on the allowlist", rawURL, u.Host)
	case c.down:
		return nil, errNetDown
	case dockerHubHosts[host] && c.hubStop != nil:
		return nil, c.hubStop
	case host == githubAPI && c.ghStop != nil:
		return nil, c.ghStop
	}

	connected, failedToConnect := false, false
	var resp *Response
	for attempt := 1; ; attempt++ {
		r, conn, err := c.once(u, header)
		connected = connected || conn
		failedToConnect = false
		if err != nil {
			var ref *refusal
			if errors.As(err, &ref) {
				if !ref.bare {
					err = fmt.Errorf("GET %s: %s", rawURL, ref.msg)
				} else {
					err = ref
				}
				c.account(host, connected, false)
				return nil, err
			}
			failedToConnect = !conn
			if attempt < attempts {
				c.sleep(backoff(attempt, ""))
				continue
			}
			c.account(host, connected, failedToConnect)
			return nil, fmt.Errorf("GET %s: %s", rawURL, describe(err))
		}
		if host == githubAPI && (r.Status == http.StatusForbidden || r.Status == http.StatusTooManyRequests) &&
			r.Header.Get("X-Ratelimit-Remaining") == "0" {
			c.ghStop = &refusal{msg: "GitHub API rate limit reached; it resets at " + resetTime(r.Header.Get("X-Ratelimit-Reset")), bare: true}
			c.account(host, connected, false)
			return nil, c.ghStop
		}
		if r.Status == http.StatusTooManyRequests || r.Status >= 500 {
			if attempt < attempts && !(dockerHubHosts[host] && c.hubStop != nil) {
				c.sleep(backoff(attempt, r.Header.Get("Retry-After")))
				continue
			}
			c.account(host, connected, false)
			return nil, fmt.Errorf("GET %s: HTTP %d", rawURL, r.Status)
		}
		resp = r
		break
	}
	c.account(host, connected, false)
	return resp, nil
}

// once makes one attempt and reports whether it connected: a TCP connection was made, or one was reused.
func (c *Client) once(u *url.URL, header http.Header) (*Response, bool, error) {
	var got atomic.Bool
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { got.Store(true) },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, &refusal{msg: "refused: not a URL"}
	}
	for k, v := range header {
		req.Header[http.CanonicalHeaderKey(k)] = append([]string(nil), v...)
	}
	req.Header.Set("User-Agent", userAgent)
	if u.Hostname() == githubAPI && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	before := c.dials.Load()
	resp, err := c.hc.Do(req)
	connected := func() bool { return got.Load() || c.dials.Load() > before }
	if err != nil {
		return nil, connected(), err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, true, err
	}
	if len(body) > maxBody {
		return nil, true, &refusal{msg: "refused: the response is over 8 MiB"}
	}
	return &Response{Status: resp.StatusCode, Header: resp.Header, Body: body}, true, nil
}

// account counts a lookup for the no-network stop: three lookups in a row that failed to connect, with at least
// two hosts among them, stop every later lookup (plan 3.3).
func (c *Client) account(host string, connected, failedToConnect bool) {
	if connected {
		c.connected++
		c.streak = nil
		return
	}
	if !failedToConnect {
		return
	}
	c.streak = append(c.streak, host)
	hosts := map[string]bool{}
	for _, h := range c.streak {
		hosts[h] = true
	}
	if len(c.streak) >= 3 && len(hosts) >= 2 {
		c.down = true
	}
}

// backoff is the wait after a failed attempt: Retry-After up to 30 s, else 2 s then 4 s.
func backoff(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if s, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && s >= 0 {
			return min(time.Duration(s)*time.Second, maxRetryAfter)
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			return min(max(time.Until(t), 0), maxRetryAfter)
		}
	}
	return time.Duration(attempt) * 2 * time.Second
}

// resetTime gives GitHub's x-ratelimit-reset, in Unix seconds, as a UTC time.
func resetTime(v string) string {
	s, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return "an unknown time"
	}
	return time.Unix(s, 0).UTC().Format(time.RFC3339)
}

// describe names a failed attempt in a fixed phrase, never with the error's own text.
func describe(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var ne net.Error
	switch {
	case errors.Is(err, errEgress):
		return "no connection: " + errEgress.Error()
	case errors.As(err, &dns):
		return "no connection: the DNS lookup failed"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "no connection: refused"
	case errors.As(err, &cert):
		return "the TLS certificate isn't trusted"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "timed out"
	}
	return "the connection failed"
}
