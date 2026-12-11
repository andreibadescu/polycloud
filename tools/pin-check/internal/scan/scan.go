// Package scan walks the repository and lists the files pin-check reads (plan 3.4). It never follows a symlink and
// skips every testdata directory (design 3.1), every .git and .terraform, and .work and build at the root.
package scan

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
)

// Kind is the reason pin-check reads a file. A file may have more than one.
type Kind int

// The file kinds of plan 3.4.
const (
	Workflow Kind = iota
	ActionFile
	BuildFile
	MakeFile
	ImagesLock
	Pins
	GoMod
	GoSum
	GoWork
	TerraformFile
	TerraformJSON
	TerraformLock
	Exceptions
)

// MaxSize is the largest file pin-check reads.
const MaxSize = 1 << 20

// File is a file pin-check reads, with its content.
type File struct {
	Rel   string // relative to the root, with /
	Kinds []Kind
	Data  string
}

// Is reports whether the file has the kind.
func (f File) Is(k Kind) bool {
	for _, x := range f.Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Lines splits the content into physical lines on LF. A final LF ends the last line.
func (f File) Lines() []string {
	return SplitLines(f.Data)
}

// SplitLines splits text into lines on LF; a final LF ends the last line rather than starting an empty one.
func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// IsBuildFile reports whether a base name is a build file name: compared in any case, it is or ends with
// containerfile or dockerfile, or starts with containerfile. or dockerfile.
func IsBuildFile(base string) bool {
	b := strings.ToLower(base)
	for _, n := range []string{"containerfile", "dockerfile"} {
		if strings.HasSuffix(b, n) || strings.HasPrefix(b, n+".") {
			return true
		}
	}
	return false
}

// Classify returns the kinds of a path relative to the root.
func Classify(rel string) []Kind {
	var kinds []Kind
	dir, base := path.Split(rel)
	dir = strings.TrimSuffix(dir, "/")
	workflow := dir == ".github/workflows" && (strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml"))
	if workflow {
		kinds = append(kinds, Workflow)
	}
	if !workflow && (base == "action.yml" || base == "action.yaml") {
		kinds = append(kinds, ActionFile)
	}
	if IsBuildFile(base) {
		kinds = append(kinds, BuildFile)
	}
	if rel == "Makefile" || (dir == "make" && strings.HasSuffix(base, ".mk")) {
		kinds = append(kinds, MakeFile)
	}
	switch rel {
	case "containers/images.lock":
		kinds = append(kinds, ImagesLock)
	case "containers/pins.yaml":
		kinds = append(kinds, Pins)
	case "contracts/pin-exceptions.yaml":
		kinds = append(kinds, Exceptions)
	}
	switch base {
	case "go.mod":
		kinds = append(kinds, GoMod)
	case "go.sum":
		kinds = append(kinds, GoSum)
	case "go.work":
		kinds = append(kinds, GoWork)
	case ".terraform.lock.hcl":
		kinds = append(kinds, TerraformLock)
	}
	if strings.HasSuffix(base, ".tf") {
		kinds = append(kinds, TerraformFile)
	}
	if strings.HasSuffix(base, ".tf.json") {
		kinds = append(kinds, TerraformJSON)
	}
	return kinds
}

// Skip reports whether the walk skips a directory, by its path relative to the root.
func Skip(rel string) bool {
	base := path.Base(rel)
	return base == "testdata" || base == ".git" || base == ".terraform" || rel == ".work" || rel == "build"
}

// Walk lists the files pin-check reads under root. A file of one of those names that is a symlink, isn't a regular
// file, is larger than MaxSize or holds a CR byte fails unreadable and isn't read. An error means the root can't be
// walked.
func Walk(root string) ([]File, []report.Finding, error) {
	var files []File
	var finds []report.Finding
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(r)
		if d.IsDir() {
			if rel != "." && Skip(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		kinds := Classify(rel)
		if len(kinds) == 0 {
			return nil
		}
		bad := func(line int, detail string) {
			finds = append(finds, report.Finding{Path: rel, Line: line, Rule: "unreadable", Pin: "-", Detail: detail})
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			bad(1, "a symlink, which pin-check never follows")
			return nil
		case !d.Type().IsRegular():
			bad(1, "not a regular file")
			return nil
		}
		data, err := readLimited(p)
		if err != nil {
			return err
		}
		if len(data) > MaxSize {
			bad(1, fmt.Sprintf("larger than %d bytes", MaxSize))
			return nil
		}
		if i := strings.IndexByte(data, '\r'); i >= 0 {
			bad(strings.Count(data[:i], "\n")+1, "holds a CR byte")
			return nil
		}
		files = append(files, File{Rel: rel, Kinds: kinds, Data: data})
		return nil
	})
	return files, finds, err
}

func readLimited(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Root resolves and checks the root directory.
func Root(root string) (string, error) {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(r)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New(root + " is not a directory")
	}
	return r, nil
}

// Inside resolves a slash path relative to the root and checks it stays inside the root with no testdata
// component. It returns the cleaned relative path and, if it doesn't qualify, why.
func Inside(rel string) (string, string) {
	for _, c := range strings.Split(rel, "/") {
		if c == "testdata" {
			return "", "has a testdata component"
		}
	}
	if strings.HasPrefix(rel, "/") {
		return "", "is absolute"
	}
	clean := path.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", "leaves the root"
	}
	return clean, ""
}

// Symlinked reports whether any existing component of a clean relative path, the last one included, is a
// symlink. Components after a missing one aren't checked.
func Symlinked(root, clean string) bool {
	if clean == "." {
		return false
	}
	p := root
	for _, c := range strings.Split(clean, "/") {
		p = filepath.Join(p, c)
		info, err := os.Lstat(p)
		if err != nil {
			return false
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return true
		}
	}
	return false
}
