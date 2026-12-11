package cli

import "regexp"

// Unrecognised is the code of a failed call whose stderr holds no code in a known form.
const Unrecognised = "unrecognised"

// codeRe is the form a candidate code must have to be printed.
var codeRe = regexp.MustCompile(`^[A-Za-z_]{1,64}$`)

// ValidCode reports whether s may be printed as an error code.
func ValidCode(s string) bool {
	return codeRe.MatchString(s)
}

// codePatterns are each CLI's patterns, tried in order; the first match's group is the candidate code. Each reads
// a position that holds a code, never a name or an ID (plan 3.16).
var codePatterns = map[string][]*regexp.Regexp{
	"aws": {regexp.MustCompile(`An error occurred \(([^)]*)\)`)},
	"az": {
		regexp.MustCompile(`(?m)^ERROR: \(([^)]*)\)`),
		regexp.MustCompile(`ErrorCode:\s*(\S+)`),
		regexp.MustCompile(`"code":\s*"([^"]*)"`),
	},
	"gcloud": {regexp.MustCompile(`(?m)^ERROR: \(gcloud\.[a-z0-9._-]+\) ([A-Z][A-Z_]*):`)},
	"bq":     {regexp.MustCompile(`(?m)^BigQuery error in [a-z_]+ operation: (Access Denied|Not found):`)},
}

// bqCodes maps the only two bq phrases read: the text after bq's prefix can hold a name, so nothing else is.
var bqCodes = map[string]string{"Access Denied": "access_denied", "Not found": "not_found"}

// Code takes the error code from a failed call's stderr: the first match of the CLI's patterns, printed only when it
// matches ^[A-Za-z_]{1,64}$. Anything else, or no match, is unrecognised.
func Code(name string, stderr []byte) string {
	for _, re := range codePatterns[name] {
		m := re.FindSubmatch(stderr)
		if m == nil {
			continue
		}
		code := string(m[1])
		if name == "bq" {
			code = bqCodes[code]
		}
		if ValidCode(code) {
			return code
		}
		return Unrecognised
	}
	return Unrecognised
}
