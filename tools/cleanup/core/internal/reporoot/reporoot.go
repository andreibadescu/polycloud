// Package reporoot finds the repository root for tests (docs/plans/cleanup-core.md 3.15): the nearest ancestor of a
// directory that holds contracts/cost-policy.yaml, infra/modules/naming/rules.yaml and tools/cleanup/core/go.mod.
package reporoot

import (
	"errors"
	"os"
	"path/filepath"
)

// markers are the files that identify the repository root.
var markers = []string{
	"contracts/cost-policy.yaml",
	"infra/modules/naming/rules.yaml",
	"tools/cleanup/core/go.mod",
}

// Find returns the nearest ancestor of dir, dir included, that holds every marker.
func Find(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if holdsMarkers(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no ancestor holds contracts/cost-policy.yaml, infra/modules/naming/rules.yaml and tools/cleanup/core/go.mod")
		}
		dir = parent
	}
}

// FromWorkingDirectory returns Find of the working directory.
func FromWorkingDirectory() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return Find(wd)
}

func holdsMarkers(dir string) bool {
	for _, m := range markers {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(m)))
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}
