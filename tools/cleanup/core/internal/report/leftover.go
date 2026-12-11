package report

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Leftover is leftover.json (3.14), evidence for people, committed with a run's evidence, so the public-log rule
// applies. It has no schema: the exit code is what tools read.
type Leftover struct {
	Version   int             `json:"version"`
	Kind      string          `json:"kind"`
	Session   string          `json:"session,omitempty"`
	All       bool            `json:"all"`
	CheckedAt string          `json:"checked_at"`
	Result    string          `json:"result"` // clean, leftovers or incomplete
	Clouds    []LeftoverCloud `json:"clouds"`
}

// LeftoverCloud is one cloud's part of leftover.json.
type LeftoverCloud struct {
	Provider  string      `json:"provider"`
	Inventory string      `json:"inventory"` // complete or failed
	Lab       []LabObject `json:"lab"`
	Unmarked  []Unmarked  `json:"unmarked"`
	Counts    []Count     `json:"counts"`
}

// LabObject is a lab-marked leftover: its name only when printable, else null.
type LabObject struct {
	Type    string  `json:"type"`
	Region  string  `json:"region"`
	Name    *string `json:"name"`
	Hash    string  `json:"hash"`
	Site    string  `json:"site"`
	Session string  `json:"session"`
	Expires string  `json:"expires"`
}

// Unmarked is an unmarked record leftover reports.
type Unmarked struct {
	Type     string `json:"type"`
	Region   string `json:"region"`
	Hash     string `json:"hash"`
	Billable bool   `json:"billable"`
}

// WriteLeftover writes l to path through a temporary file in the same directory and a rename, so the file is either
// whole or absent.
func WriteLeftover(path string, l Leftover) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".leftover-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
