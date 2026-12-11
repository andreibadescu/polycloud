// Package pin holds a pin occurrence: what a reader found in the repository, which the engine then checks for
// consistency, release facts and age, in that order (plan 3.3).
package pin

import "github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"

// Kind is a pin kind, as the ok line counts them.
type Kind int

// The pin kinds.
const (
	Action Kind = iota
	Image
	OSPackage
	AptSnapshot
	Tool
	GoModule
	Terraform
	Provider
	// GoSum is a go.sum line of a module version a go.mod requires, compared with Go's checksum database. It isn't
	// counted: its module is, at the require line.
	GoSum
)

// Result is the outcome of a facts check: a failure when Rule is set, otherwise the release date the facts give
// ("" to keep the date the repository records).
type Result struct {
	Date   string
	Rule   string
	Detail string
}

// Occurrence is one occurrence of a pin that passed its reader's form checks.
type Occurrence struct {
	Kind Kind
	Pin  string // the pin token: how exceptions and metadata name it, and how it is printed
	Path string
	Line int

	// Value is compared across occurrences of the same kind and pin: the first one in output order sets it, and
	// every other whose value differs fails Rule. Empty means nothing is compared.
	Value     string
	ValueName string
	Rule      string

	// Dated is set for a pin with a release age. Date is the date the repository records ("" if the facts give it).
	Dated bool
	Date  string

	// Ecosystem and Package name the software, for an exception's advisory (actions and Go modules only).
	Ecosystem string
	Package   string

	// Facts checks the release facts; nil when the pin needs none.
	Facts func(src meta.Source) Result
}
