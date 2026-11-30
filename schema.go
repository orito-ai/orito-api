// Package schema embeds the Orito SDK schema (the protos under proto/ and the
// contract in contract/contract.yaml) and the conformance cases.
//
// orito-sdkgen generates from these embedded files, so each release of this
// module carries exactly the schema it generates. An SDK pins one version and
// needs nothing but a Go toolchain to regenerate.
package schema

import (
	"embed"
	"io/fs"
)

//go:embed proto contract/contract.yaml
var files embed.FS

//go:embed conformance/cases
var cases embed.FS

//go:embed conformance/live
var liveCases embed.FS

// FS returns the schema files, rooted like this repository: proto/... and
// contract/contract.yaml.
func FS() fs.FS { return files }

// Cases returns the conformance cases, rooted like this repository:
// conformance/cases/<area>/<name>.yaml. orito-mock serves them, so cases and
// mock always come from the same release.
func Cases() fs.FS { return cases }

// LiveCases returns the live conformance cases, rooted like this repository:
// conformance/live/<area>/<name>.yaml, with their README and example
// variables and profiles. orito-mock -live runs them by default.
func LiveCases() fs.FS { return liveCases }
