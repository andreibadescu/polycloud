// Package fakenet is a fake internet for pin-check's tests, never for the command: one TLS server that answers for
// every host the live client may reach, a certificate the client trusts for those names, and a dial function that
// routes each host to the server or refuses it. It logs every request with its headers.
package fakenet

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Hosts are the hosts of plan 3.12, plus one host off the allowlist.
var Hosts = []string{
	"github.com", "api.github.com",
	"registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com", "production.cloudfront.docker.com",
	"ghcr.io", "pkg-containers.githubusercontent.com",
	"proxy.golang.org", "sum.golang.org", "index.golang.org",
	"registry.terraform.io", "api.releases.hashicorp.com",
	"evil.example",
}

// Request is a request the server received.
type Request struct {
	Host   string
	Path   string
	Query  string
	Header http.Header
}

type route struct {
	status int
	header http.Header
	body   []byte
}

// Net is the fake internet.
type Net struct {
	// Roots trusts the server's certificate, which names every host.
	Roots *x509.CertPool

	srv      *httptest.Server
	mu       sync.Mutex
	handlers map[string]http.HandlerFunc
	routes   map[string]route
	refused  map[string]bool
	requests []Request
	dials    []string
}

// New starts the server for the test's lifetime.
func New(t testing.TB) *Net {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "pin-check fakenet"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		DNSNames:              Hosts,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	n := &Net{Roots: x509.NewCertPool(), handlers: map[string]http.HandlerFunc{}, routes: map[string]route{}, refused: map[string]bool{}}
	n.Roots.AddCert(cert)
	n.srv = httptest.NewUnstartedServer(http.HandlerFunc(n.serve))
	n.srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	n.srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	n.srv.StartTLS()
	t.Cleanup(n.srv.Close)
	return n
}

// Dial routes a connection to host:port to the server, or refuses it like a closed port.
func (n *Net) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	n.mu.Lock()
	n.dials = append(n.dials, host)
	refused := n.refused[host]
	n.mu.Unlock()
	if refused {
		return nil, &net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", n.srv.Listener.Addr().String())
}

// Refuse makes every connection to host fail; Allow undoes it.
func (n *Net) Refuse(host string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.refused[host] = true
}

// Allow lets connections to host through again.
func (n *Net) Allow(host string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.refused, host)
}

// Handle answers every request to host with h, ahead of any route.
func (n *Net) Handle(host string, h http.HandlerFunc) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.handlers[host] = h
}

// Route answers GET host+path (the query aside) with a fixed response.
func (n *Net) Route(host, path string, status int, contentType string, body []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	h := http.Header{}
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	n.routes[host+path] = route{status: status, header: h, body: body}
}

// JSON routes a JSON body with status 200.
func (n *Net) JSON(host, path, body string) {
	n.Route(host, path, http.StatusOK, "application/json", []byte(body))
}

// Requests returns the requests received so far.
func (n *Net) Requests() []Request {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]Request(nil), n.requests...)
}

// Dials returns the hosts dialled so far, refused ones included.
func (n *Net) Dials() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.dials...)
}

// Count counts the requests received by host.
func (n *Net) Count(host string) int {
	c := 0
	for _, r := range n.Requests() {
		if r.Host == host {
			c++
		}
	}
	return c
}

func (n *Net) serve(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	n.mu.Lock()
	n.requests = append(n.requests, Request{Host: host, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone()})
	h := n.handlers[host]
	rt, ok := n.routes[host+r.URL.Path]
	n.mu.Unlock()
	if h != nil {
		h(w, r)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	for k, v := range rt.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rt.status)
	w.Write(rt.body)
}

// Digest returns the sha256 digest of body, as registries name it.
func Digest(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// The manifest media types.
const (
	OCIIndex       = "application/vnd.oci.image.index.v1+json"
	DockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	OCIManifest    = "application/vnd.oci.image.manifest.v1+json"
	DockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
)

type object struct {
	body        []byte
	contentType string
}

// Registry is a fake registry API on one host with its token realm and pull CDNs. Manifests and blobs are served
// by digest under any repository path.
type Registry struct {
	API, Realm string
	CDNs       []string
	// Token is the anonymous pull token it issues; Remaining the ratelimit-remaining of manifest answers ("" sends
	// none).
	Token, Remaining string
	// RequireOCIAccept answers a manifest request 404 unless Accept names the OCI index type.
	RequireOCIAccept bool
	// BlobRedirectTo, when set, is where blob downloads redirect instead of the CDNs.
	BlobRedirectTo string
	// ContentTypeOverride maps a digest to the Content-Type to send instead of its own.
	ContentTypeOverride map[string]string

	n                *Net
	mu               sync.Mutex
	manifests, blobs map[string]object
	next             int
}

// NewRegistry serves a registry on api, its token on realm (which may be api) and blob redirects to cdns, in turn.
func (n *Net) NewRegistry(api, realm string, cdns ...string) *Registry {
	r := &Registry{n: n, API: api, Realm: realm, CDNs: cdns, Token: "anonymous-pull-" + api,
		manifests: map[string]object{}, blobs: map[string]object{}, ContentTypeOverride: map[string]string{}}
	n.Handle(api, r.serveAPI)
	if realm != api {
		n.Handle(realm, r.serveToken)
	}
	for _, c := range cdns {
		n.Handle(c, r.serveCDN)
	}
	return r
}

func (r *Registry) serveToken(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != "/token" || !strings.HasPrefix(req.URL.Query().Get("scope"), "repository:") {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"token": %q, "access_token": %q}`, r.Token, r.Token)
}

func (r *Registry) serveAPI(w http.ResponseWriter, req *http.Request) {
	p := req.URL.Path
	if r.Realm == r.API && p == "/token" {
		r.serveToken(w, req)
		return
	}
	if p == "/v2/" {
		w.Header().Set("Www-Authenticate", fmt.Sprintf(`Bearer realm="https://%s/token",service="%s"`, r.Realm, r.API))
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if req.Header.Get("Authorization") != "Bearer "+r.Token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := strings.Index(p, "/manifests/"); strings.HasPrefix(p, "/v2/") && i > 0 {
		d := p[i+len("/manifests/"):]
		if r.Remaining != "" {
			w.Header().Set("Ratelimit-Remaining", r.Remaining)
		}
		o, ok := r.manifests[d]
		if !ok || (r.RequireOCIAccept && !strings.Contains(req.Header.Get("Accept"), OCIIndex)) {
			http.NotFound(w, req)
			return
		}
		ct := o.contentType
		if v, ok := r.ContentTypeOverride[d]; ok {
			ct = v
		}
		if ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Write(o.body)
		return
	}
	if i := strings.Index(p, "/blobs/"); strings.HasPrefix(p, "/v2/") && i > 0 {
		d := p[i+len("/blobs/"):]
		if _, ok := r.blobs[d]; !ok {
			http.NotFound(w, req)
			return
		}
		to := r.BlobRedirectTo
		if to == "" && len(r.CDNs) > 0 {
			to = r.CDNs[r.next%len(r.CDNs)]
			r.next++
		}
		if to == "" {
			w.Write(r.blobs[d].body)
			return
		}
		http.Redirect(w, req, "https://"+to+"/blob/"+d+"?signature=x", http.StatusTemporaryRedirect)
		return
	}
	http.NotFound(w, req)
}

func (r *Registry) serveCDN(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	o, ok := r.blobs[strings.TrimPrefix(req.URL.Path, "/blob/")]
	r.mu.Unlock()
	if !ok {
		http.NotFound(w, req)
		return
	}
	w.Write(o.body)
}

// Put stores a manifest body served with contentType, and returns its digest.
func (r *Registry) Put(body []byte, contentType string) string {
	d := Digest(body)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.manifests[d] = object{body: body, contentType: contentType}
	return d
}

// Config stores a config blob with created ("" leaves it out), and returns its digest.
func (r *Registry) Config(created string) string {
	body := `{"architecture":"amd64","os":"linux"}`
	if created != "" {
		body = fmt.Sprintf(`{"architecture":"amd64","created":%q,"os":"linux"}`, created)
	}
	d := Digest([]byte(body))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.blobs[d] = object{body: []byte(body)}
	return d
}

// Manifest stores a platform manifest of mediaType for a config, and returns its digest.
func (r *Registry) Manifest(mediaType, config string) string {
	body := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":2},"layers":[]}`, mediaType, config)
	return r.Put([]byte(body), mediaType)
}

// Entry is an index entry.
type Entry struct {
	Digest, OS, Arch, Variant string
}

// Index stores an index of mediaType with the entries, and returns its digest.
func (r *Registry) Index(mediaType string, entries ...Entry) string {
	var parts []string
	for _, e := range entries {
		v := ""
		if e.Variant != "" {
			v = fmt.Sprintf(`,"variant":%q`, e.Variant)
		}
		parts = append(parts, fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":1,"platform":{"architecture":%q,"os":%q%s}}`,
			OCIManifest, e.Digest, e.Arch, e.OS, v))
	}
	body := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[%s]}`, mediaType, strings.Join(parts, ","))
	return r.Put([]byte(body), mediaType)
}

// Image stores a multi-arch OCI image for linux/amd64 and linux/arm64 whose configs were created at the two
// times, and returns its index digest.
func (r *Registry) Image(amd64Created, arm64Created string) string {
	return r.Index(OCIIndex,
		Entry{Digest: r.Manifest(OCIManifest, r.Config(amd64Created)), OS: "linux", Arch: "amd64"},
		Entry{Digest: r.Manifest(OCIManifest, r.Config(arm64Created)), OS: "linux", Arch: "arm64", Variant: "v8"},
		Entry{Digest: r.Manifest(OCIManifest, r.Config("")), OS: "unknown", Arch: "unknown"})
}

// RefAdvertisement builds a smart HTTP ref advertisement for tags, tag to commit; an annotated tag maps to
// "<tag object> <commit>".
func RefAdvertisement(tags map[string]string) []byte {
	var b strings.Builder
	pkt := func(s string) { fmt.Fprintf(&b, "%04x%s", len(s)+4, s) }
	pkt("# service=git-upload-pack\n")
	b.WriteString("0000")
	pkt(strings.Repeat("a", 40) + " HEAD\x00multi_ack side-band-64k\n")
	for tag, v := range tags {
		obj, commit, annotated := strings.Cut(v, " ")
		pkt(obj + " refs/tags/" + tag + "\n")
		if annotated {
			pkt(commit + " refs/tags/" + tag + "^{}\n")
		}
	}
	b.WriteString("0000")
	return []byte(b.String())
}
