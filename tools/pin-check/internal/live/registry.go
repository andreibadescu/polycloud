package live

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/age"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
)

// The manifest media types (plan 3.12). Every manifest request accepts all four, since a registry refuses an OCI
// index asked for without its type.
const (
	ociIndex       = "application/vnd.oci.image.index.v1+json"
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	ociManifest    = "application/vnd.oci.image.manifest.v1+json"
	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
)

var (
	manifestAccept = ociIndex + ", " + dockerList + ", " + ociManifest + ", " + dockerManifest
	digestRE       = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	challengeRE    = regexp.MustCompile(`([a-z]+)="([^"]*)"`)
)

// registry is a supported registry: the host its API answers on and the host of its token realm.
type registry struct {
	api, realm string
}

var registries = map[string]registry{
	"docker.io": {api: "registry-1.docker.io", realm: "auth.docker.io"},
	"ghcr.io":   {api: "ghcr.io", realm: "ghcr.io"},
}

// Image reads an image pin's index from its registry: the digest must match the body, the platforms are the index's
// entries, and for linux/amd64 and linux/arm64 (the first entry of each, whatever its variant) the platform
// manifest and its config give the newest created date.
func (s *Source) Image(pin string) (meta.Image, error) {
	return memo(s, "image "+pin, func() (meta.Image, error) { return s.image(pin) })
}

func (s *Source) image(pin string) (meta.Image, error) {
	repo, digest, _ := strings.Cut(pin, "@")
	host, path, _ := strings.Cut(repo, "/")
	reg, ok := registries[host]
	if !ok {
		return meta.Image{}, fmt.Errorf("registry not supported: %s", host)
	}
	if !digestRE.MatchString(digest) || path == "" {
		return meta.Image{}, fmt.Errorf("not an image pin: %s", pin)
	}
	auth, err := s.registryAuth(reg, path)
	if err != nil {
		return meta.Image{}, err
	}
	body, typ, err := s.manifest(reg, path, digest, auth)
	if err != nil {
		return meta.Image{}, err
	}
	switch typ {
	case ociManifest, dockerManifest:
		return meta.Image{}, nil
	case ociIndex, dockerList:
	default:
		return meta.Image{}, fmt.Errorf("unexpected manifest type %q", typ)
	}
	var idx struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform *struct {
				OS           string `json:"os"`
				Architecture string `json:"architecture"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &idx); err != nil {
		return meta.Image{}, fmt.Errorf("malformed index %s", digest)
	}
	img := meta.Image{Index: true}
	seen := map[string]bool{}
	chosen := map[string]string{}
	for _, m := range idx.Manifests {
		if m.Platform == nil {
			continue
		}
		p := m.Platform.OS + "/" + m.Platform.Architecture
		if p != "unknown/unknown" && !seen[p] {
			seen[p] = true
			img.Platforms = append(img.Platforms, p)
		}
		a := m.Platform.Architecture
		if m.Platform.OS == "linux" && (a == "amd64" || a == "arm64") && chosen[a] == "" {
			chosen[a] = m.Digest
		}
	}
	if chosen["amd64"] == "" || chosen["arm64"] == "" {
		return img, nil
	}
	for _, arch := range []string{"amd64", "arm64"} {
		created, err := s.platformCreated(reg, path, arch, chosen[arch], auth)
		if err != nil {
			return meta.Image{}, err
		}
		img.Created = max(img.Created, created)
	}
	return img, nil
}

// platformCreated reads a platform manifest and its config, and gives the config's created date ("" if none).
func (s *Source) platformCreated(reg registry, path, arch, digest, auth string) (string, error) {
	if !digestRE.MatchString(digest) {
		return "", fmt.Errorf("the linux/%s entry has a malformed digest", arch)
	}
	body, typ, err := s.manifest(reg, path, digest, auth)
	if err != nil {
		return "", err
	}
	if typ != ociManifest && typ != dockerManifest {
		return "", fmt.Errorf("unexpected platform manifest type %q for linux/%s", typ, arch)
	}
	var m struct {
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &m); err != nil || !digestRE.MatchString(m.Config.Digest) {
		return "", fmt.Errorf("malformed linux/%s manifest %s", arch, digest)
	}
	cfg, err := s.blob(reg, path, m.Config.Digest, auth)
	if err != nil {
		return "", err
	}
	var c struct {
		Created *string `json:"created"`
	}
	if err := json.Unmarshal(cfg, &c); err != nil {
		return "", fmt.Errorf("malformed linux/%s config %s", arch, m.Config.Digest)
	}
	if c.Created == nil || *c.Created == "" {
		return "", nil
	}
	d, ok := age.DateOf(*c.Created)
	if !ok {
		return "", fmt.Errorf("the linux/%s config's created isn't a timestamp", arch)
	}
	return d, nil
}

// registryAuth gives the Authorization value for a repository: the anonymous pull token from the registry's
// WWW-Authenticate challenge, or "" when the registry asks for none. It goes only to the registry's own host.
func (s *Source) registryAuth(reg registry, path string) (string, error) {
	return memo(s, "token "+reg.api+"/"+path, func() (string, error) {
		realm, service, err := s.challenge(reg)
		if err != nil || realm == nil {
			return "", err
		}
		u := *realm
		q := u.Query()
		q.Set("service", service)
		q.Set("scope", "repository:"+path+":pull")
		u.RawQuery = q.Encode()
		var tok struct {
			Token       string `json:"token"`
			AccessToken string `json:"access_token"`
		}
		if err := s.getJSON(u.String(), nil, "", &tok); err != nil {
			return "", err
		}
		t := tok.Token
		if t == "" {
			t = tok.AccessToken
		}
		if t == "" || strings.IndexFunc(t, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
			return "", fmt.Errorf("GET %s: no usable token in the answer", u.Redacted())
		}
		return "Bearer " + t, nil
	})
}

// challenge reads the registry's bearer challenge from its API root, once per registry. The realm must be on the
// registry's own token host.
func (s *Source) challenge(reg registry) (*url.URL, string, error) {
	type ch struct {
		realm   *url.URL
		service string
	}
	c, err := memo(s, "challenge "+reg.api, func() (ch, error) {
		u := "https://" + reg.api + "/v2/"
		r, err := s.c.Get(u, nil)
		if err != nil {
			return ch{}, err
		}
		if r.Status == http.StatusOK {
			return ch{}, nil
		}
		h := r.Header.Get("Www-Authenticate")
		scheme, params, _ := strings.Cut(h, " ")
		if r.Status != http.StatusUnauthorized || !strings.EqualFold(scheme, "Bearer") {
			return ch{}, fmt.Errorf("GET %s: HTTP %d without a bearer challenge", u, r.Status)
		}
		f := map[string]string{}
		for _, m := range challengeRE.FindAllStringSubmatch(params, -1) {
			f[m[1]] = m[2]
		}
		realm, err := url.Parse(f["realm"])
		if err != nil || realm.Scheme != "https" || realm.Host != reg.realm || realm.User != nil {
			return ch{}, fmt.Errorf("GET %s: the token realm isn't on %s", u, reg.realm)
		}
		return ch{realm: realm, service: f["service"]}, nil
	})
	return c.realm, c.service, err
}

// manifest fetches a manifest by digest, checks the body against the digest, and gives its media type.
func (s *Source) manifest(reg registry, path, digest, auth string) ([]byte, string, error) {
	u := "https://" + reg.api + "/v2/" + path + "/manifests/" + digest
	h := http.Header{}
	h.Set("Accept", manifestAccept)
	if auth != "" {
		h.Set("Authorization", auth)
	}
	body, header, err := s.fetchDigest(u, h, digest)
	if err != nil {
		return nil, "", err
	}
	typ, err := mediaType(u, header.Get("Content-Type"), body)
	return body, typ, err
}

// blob fetches a blob by digest, through the registry's CDN redirect, and checks it against the digest.
func (s *Source) blob(reg registry, path, digest, auth string) ([]byte, error) {
	u := "https://" + reg.api + "/v2/" + path + "/blobs/" + digest
	h := http.Header{}
	if auth != "" {
		h.Set("Authorization", auth)
	}
	body, _, err := s.fetchDigest(u, h, digest)
	return body, err
}

func (s *Source) fetchDigest(u string, h http.Header, digest string) ([]byte, http.Header, error) {
	r, err := s.c.Get(u, h)
	if err != nil {
		return nil, nil, err
	}
	if r.Status != http.StatusOK {
		return nil, nil, fmt.Errorf("GET %s: HTTP %d", u, r.Status)
	}
	sum := sha256.Sum256(r.Body)
	if "sha256:"+hex.EncodeToString(sum[:]) != digest {
		return nil, nil, fmt.Errorf("GET %s: the body doesn't match the digest", u)
	}
	return r.Body, r.Header, nil
}

// mediaType gives a manifest's type: its Content-Type, then its mediaType field, which must agree.
func mediaType(u, contentType string, body []byte) (string, error) {
	ct, _, _ := strings.Cut(contentType, ";")
	ct = strings.ToLower(strings.TrimSpace(ct))
	var f struct {
		MediaType string `json:"mediaType"`
	}
	if err := json.Unmarshal(body, &f); err != nil {
		return "", fmt.Errorf("GET %s: malformed JSON", u)
	}
	if ct != "" && f.MediaType != "" && ct != f.MediaType {
		return "", fmt.Errorf("GET %s: Content-Type %s and mediaType %s disagree", u, ct, f.MediaType)
	}
	if ct == "" {
		ct = f.MediaType
	}
	return ct, nil
}
