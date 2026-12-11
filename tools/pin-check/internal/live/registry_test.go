package live

import (
	"net/http"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/fakenet"
)

func hubAndSource(t *testing.T) (*fakenet.Net, *fakenet.Registry, *Source) {
	n := fakenet.New(t)
	hub := n.NewRegistry("registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com", "production.cloudfront.docker.com")
	return n, hub, fakeSource(n, "")
}

// TestRegistryPlatformMatching: platforms match by os and architecture whatever the variant, attestation entries
// are ignored, and only the first linux/amd64 entry's config is read.
func TestRegistryPlatformMatching(t *testing.T) {
	n, hub, s := hubAndSource(t)
	amd := hub.Manifest(fakenet.OCIManifest, hub.Config("2026-10-01T00:00:00Z"))
	arm := hub.Manifest(fakenet.OCIManifest, hub.Config("2026-10-03T00:00:00Z"))
	att := hub.Manifest(fakenet.OCIManifest, hub.Config(""))
	amd2 := hub.Manifest(fakenet.OCIManifest, hub.Config("2099-01-01T00:00:00Z"))
	idx := hub.Index(fakenet.OCIIndex,
		fakenet.Entry{Digest: amd, OS: "linux", Arch: "amd64"},
		fakenet.Entry{Digest: arm, OS: "linux", Arch: "arm64", Variant: "v8"},
		fakenet.Entry{Digest: att, OS: "unknown", Arch: "unknown"},
		fakenet.Entry{Digest: amd2, OS: "linux", Arch: "amd64", Variant: "v3"})
	img, err := s.Image("docker.io/library/debian@" + idx)
	if err != nil {
		t.Fatal(err)
	}
	if !img.Index || strings.Join(img.Platforms, ",") != "linux/amd64,linux/arm64" || img.Created != "2026-10-03" {
		t.Errorf("image: %+v", img)
	}
	for _, r := range n.Requests() {
		if strings.HasSuffix(r.Path, amd2) || strings.HasSuffix(r.Path, att) {
			t.Errorf("read %s", r.Path)
		}
	}
}

// TestRegistryAccept: every manifest request accepts the four types, so a registry that refuses an OCI index asked
// for without its type still answers; a Docker manifest list is an index too.
func TestRegistryAccept(t *testing.T) {
	n, hub, s := hubAndSource(t)
	hub.RequireOCIAccept = true
	pin := "docker.io/library/debian@" + hub.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
	if img, err := s.Image(pin); err != nil || !img.Index {
		t.Fatalf("OCI index: %+v %v", img, err)
	}
	manifests := 0
	for _, r := range n.Requests() {
		if strings.Contains(r.Path, "/manifests/") {
			manifests++
			if r.Header.Get("Accept") != manifestAccept {
				t.Errorf("Accept %q", r.Header.Get("Accept"))
			}
		}
	}
	if manifests != 3 {
		t.Errorf("%d manifest requests, not 3", manifests)
	}

	list := hub.Index(fakenet.DockerList,
		fakenet.Entry{Digest: hub.Manifest(fakenet.DockerManifest, hub.Config("2026-10-01T00:00:00Z")), OS: "linux", Arch: "amd64"},
		fakenet.Entry{Digest: hub.Manifest(fakenet.DockerManifest, hub.Config("2026-10-01T00:00:00Z")), OS: "linux", Arch: "arm64"})
	if img, err := s.Image("docker.io/library/debian@" + list); err != nil || !img.Index || len(img.Platforms) != 2 {
		t.Errorf("Docker manifest list: %+v %v", img, err)
	}
}

// TestRegistryMediaTypes: a single manifest of either type isn't an index; a nested index, another type, or a
// Content-Type that disagrees with the body fails.
func TestRegistryMediaTypes(t *testing.T) {
	_, hub, s := hubAndSource(t)
	for _, typ := range []string{fakenet.OCIManifest, fakenet.DockerManifest} {
		single := hub.Manifest(typ, hub.Config("2026-10-01T00:00:00Z"))
		if img, err := s.Image("docker.io/library/debian@" + single); err != nil || img.Index {
			t.Errorf("%s: %+v %v", typ, img, err)
		}
	}

	inner := hub.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
	nested := hub.Index(fakenet.OCIIndex,
		fakenet.Entry{Digest: inner, OS: "linux", Arch: "amd64"},
		fakenet.Entry{Digest: hub.Manifest(fakenet.OCIManifest, hub.Config("")), OS: "linux", Arch: "arm64"})
	_, err := s.Image("docker.io/library/debian@" + nested)
	if err == nil || !strings.Contains(err.Error(), "unexpected platform manifest type") {
		t.Errorf("nested index: %v", err)
	}

	other := hub.Put([]byte(`{"mediaType":"application/vnd.example+json"}`), "application/vnd.example+json")
	if _, err := s.Image("docker.io/library/debian@" + other); err == nil || !strings.Contains(err.Error(), "unexpected manifest type") {
		t.Errorf("other type: %v", err)
	}

	disagree := hub.Image("2026-10-02T00:00:00Z", "2026-10-02T00:00:00Z")
	hub.ContentTypeOverride[disagree] = fakenet.OCIManifest
	if _, err := s.Image("docker.io/library/debian@" + disagree); err == nil || !strings.Contains(err.Error(), "disagree") {
		t.Errorf("disagreeing types: %v", err)
	}
}

// TestRegistryDigests: a body that doesn't match its digest, an unknown digest and an unsupported registry fail;
// platforms short of linux/amd64 and linux/arm64 read no config.
func TestRegistryDigests(t *testing.T) {
	n, hub, s := hubAndSource(t)
	missing := "sha256:" + strings.Repeat("0", 64)
	if _, err := s.Image("docker.io/library/debian@" + missing); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("unknown digest: %v", err)
	}
	d := hub.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
	n.Handle("registry-1.docker.io", nil)
	n.Route("registry-1.docker.io", "/v2/", 200, "", nil)
	n.Route("registry-1.docker.io", "/v2/library/alpine/manifests/"+d, 200, fakenet.OCIIndex, []byte(`{"mediaType":"`+fakenet.OCIIndex+`","manifests":[]}`))
	if _, err := fakeSource(n, "").Image("docker.io/library/alpine@" + d); err == nil || !strings.Contains(err.Error(), "doesn't match the digest") {
		t.Errorf("mismatch: %v", err)
	}

	before := len(n.Requests())
	for _, pin := range []string{"quay.io/x/y@" + d, "registry.example.com:5000/x@" + d, "gcr.io/x/y@" + d} {
		if _, err := s.Image(pin); err == nil || !strings.Contains(err.Error(), "registry not supported") {
			t.Errorf("%s: %v", pin, err)
		}
	}
	if len(n.Requests()) != before {
		t.Error("an unsupported registry was asked")
	}

	n2, hub2, s2 := hubAndSource(t)
	amdOnly := hub2.Index(fakenet.OCIIndex, fakenet.Entry{Digest: hub2.Manifest(fakenet.OCIManifest, hub2.Config("2026-10-01T00:00:00Z")), OS: "linux", Arch: "amd64"})
	img, err := s2.Image("docker.io/library/debian@" + amdOnly)
	if err != nil || !img.Index || strings.Join(img.Platforms, ",") != "linux/amd64" || img.Created != "" {
		t.Errorf("amd64 only: %+v %v", img, err)
	}
	for _, r := range n2.Requests() {
		if strings.Contains(r.Path, "/blobs/") {
			t.Errorf("read a config for an image short of a platform: %s", r.Path)
		}
	}
}

// TestRegistryToken: the anonymous token comes from the challenge's realm on the registry's own token host, is
// sent only to the registry, and a realm on another host is refused.
func TestRegistryToken(t *testing.T) {
	n, hub, s := hubAndSource(t)
	pin := "docker.io/library/debian@" + hub.Image("2026-10-01T00:00:00Z", "2026-10-01T00:00:00Z")
	if _, err := s.Image(pin); err != nil {
		t.Fatal(err)
	}
	for _, r := range n.Requests() {
		auth := r.Header.Get("Authorization")
		switch {
		case r.Host == "auth.docker.io":
			if auth != "" || !strings.Contains(r.Query, "scope=repository%3Alibrary%2Fdebian%3Apull") || !strings.Contains(r.Query, "service=registry-1.docker.io") {
				t.Errorf("token request %q %q", r.Query, auth)
			}
		case r.Host == "registry-1.docker.io" && r.Path != "/v2/":
			if auth != "Bearer "+hub.Token {
				t.Errorf("%s without the token", r.Path)
			}
		case auth != "":
			t.Errorf("Authorization to %s %s", r.Host, r.Path)
		}
	}

	n2 := fakenet.New(t)
	n2.Route("ghcr.io", "/v2/", 401, "", nil)
	n2.Handle("ghcr.io", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Www-Authenticate", `Bearer realm="https://evil.example/token",service="ghcr.io"`)
		w.WriteHeader(http.StatusUnauthorized)
	})
	if _, err := fakeSource(n2, "").Image(strings.Replace(pin, "docker.io/library/debian", "ghcr.io/x/y", 1)); err == nil || !strings.Contains(err.Error(), "token realm") {
		t.Errorf("foreign realm: %v", err)
	}
	if n2.Count("evil.example") != 0 {
		t.Error("asked a foreign realm")
	}
}
