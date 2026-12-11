// Package adapter finds and runs the cleanup adapters, and reads and checks their messages (docs/plans/cleanup-core.md
// 3.4; contracts/inventory-record.schema.json). An adapter is the executable cleanup-<cloud> in the core's own
// directory; there is no registry.
package adapter

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
)

// TimeLayout is a TS of naming-tags plan 3.5: YYYY-MM-DDTHH:MM:SSZ, UTC.
const TimeLayout = "2006-01-02T15:04:05Z"

// providerRe is PROVIDER, the form of a cloud code (3.3).
var providerRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,11}$`)

// ValidCloud reports whether s is a cloud code.
func ValidCloud(s string) bool { return providerRe.MatchString(s) }

// Record is one checked inventory record.
type Record struct {
	ID         string // never printed, only hashed
	Type       string
	Region     string
	Scope      string // session or persistent
	Name       string // printed only for lab-marked records in the scheme's form
	CreatedAt  time.Time
	HasCreated bool // created_at was given, and is a real date and time
	Step       int
	Deleting   bool
	Marking    marking.Input // never printed
	Attributes map[string]string
	Line       int // the record's line in the inventory output
}

// Request is one deletion request.
type Request struct {
	ID, Type, Region string
	Step             int
}

// Result answers one request: outcome deleted, absent, pending or error, and the provider's code for an error.
type Result struct {
	ID, Outcome, Code string
}

// Step is one self-removal step: outcome ok or error, and the provider's code for an error.
type Step struct {
	Name, Outcome, Code string
}

// CoreDir returns the directory of the running core: its own path, with symbolic links resolved.
func CoreDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

// Find returns dir/cleanup-<cloud> when it is a regular file, not a symbolic link, with an execute bit.
func Find(dir, cloud string) (string, bool) {
	if dir == "" || !ValidCloud(cloud) {
		return "", false
	}
	path := filepath.Join(dir, "cleanup-"+cloud)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	return path, true
}

// scrubbed are the variables the adapters never get: the job's token and the runner's file-command variables.
var scrubbed = map[string]bool{
	"GITHUB_TOKEN": true, "GH_TOKEN": true, "GITHUB_OUTPUT": true, "GITHUB_ENV": true, "GITHUB_PATH": true,
	"GITHUB_STATE": true, "GITHUB_STEP_SUMMARY": true,
}

// Environment returns env without the scrubbed variables. It stops accidents, not hostile code (3.4).
func Environment(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !scrubbed[name] {
			out = append(out, kv)
		}
	}
	return out
}
