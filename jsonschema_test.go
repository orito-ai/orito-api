package schema_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orito-ai/orito-api/internal/testtool"
)

// schemas maps each JSON Schema to the files it describes.
var schemas = map[string]string{
	"contract/contract.schema.json": "contract/contract.yaml",
	"conformance/case.schema.json":  "conformance/cases/*/*.yaml",
}

// TestJSONSchemas checks the contract and every conformance case against
// their JSON Schemas with ajv (tools/validate-schemas.mjs). ajv checks each
// schema against its metaschema, runs patterns as the ECMA-262 regular
// expressions JSON Schema specifies, and asserts formats such as date-time.
func TestJSONSchemas(t *testing.T) {
	node := findValidator(t)
	for schema, pattern := range schemas {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no files (%v)", pattern, err)
		}
		if out, err := validate(node, schema, files...); err != nil {
			t.Errorf("%s: %v\n%s", schema, err, out)
		}
	}
}

// TestJSONSchemasReject checks that the validator rejects what the schemas
// forbid, where a validator that is not ECMA-262 or YAML 1.2 would let it
// through: Unicode whitespace that Go's \s does not match, and a bare date
// that a YAML 1.1 parser turns into a timestamp.
func TestJSONSchemasReject(t *testing.T) {
	node := findValidator(t)
	for _, tc := range []struct {
		name, schema, file, old, new, want string
	}{
		{"no-break space in a URL", "contract/contract.schema.json", "contract/contract.yaml",
			"base_url: https://app.orito-api.com", "base_url: https://app.or\u00a0ito-api.com", "/endpoints/production/base_url must match pattern"},
		{"vertical tab in a path", "contract/contract.schema.json", "contract/contract.yaml",
			"userinfo_jwks_path: /.well-known/agent/userinfo/jwks.json",
			`userinfo_jwks_path: "/.well-known/agent/user\vinfo/jwks.json"`, // a YAML escape
			"/endpoints/userinfo_jwks_path must match pattern"},
		{"bare date", "conformance/case.schema.json", "conformance/cases/compat/empty-int64-rejected.yaml",
			"clock: 2026-10-06T12:00:00Z", "clock: 2026-10-06", `/clock must match format "date-time"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			src := string(b)
			if !strings.Contains(src, tc.old) {
				t.Fatalf("%s no longer contains %q", tc.file, tc.old)
			}
			src = strings.Replace(src, tc.old, tc.new, 1)
			f := filepath.Join(t.TempDir(), filepath.Base(tc.file))
			if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := validate(node, tc.schema, f)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Errorf("want an error with %q, got %v\n%s", tc.want, err, out)
			}
		})
	}
}

// findValidator returns node, from ORITO_NODE or PATH, once the packages that
// make test installs from tools/package-lock.json are there.
func findValidator(t *testing.T) string {
	t.Helper()
	node := testtool.Find(t, "ORITO_NODE", "node")
	if _, err := os.Stat("tools/node_modules/ajv/package.json"); err != nil {
		testtool.Missing(t, "tools/node_modules has no ajv; run make test, or npm ci --prefix tools --ignore-scripts")
	}
	return node
}

func validate(node, schema string, files ...string) (string, error) {
	out, err := exec.Command(node, append([]string{"tools/validate-schemas.mjs", schema}, files...)...).CombinedOutput()
	return string(out), err
}
