package golang

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/model"
)

var update = flag.Bool("update", false, "rewrite testdata/golden/go from the current output")

// goldenDir holds the expected output, laid out like the SDK repository.
var goldenDir = filepath.Join("..", "..", "..", "testdata", "golden", "go")

func generate(t *testing.T) map[string][]byte {
	t.Helper()
	m, err := model.Load(schema.FS())
	if err != nil {
		t.Fatal(err)
	}
	files, err := Generate(m)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestGolden(t *testing.T) {
	for p, got := range generate(t) {
		path := filepath.Join(goldenDir, filepath.FromSlash(p))
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run go test ./... -update)", p, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from %s; run go test ./... -update and review the diff", p, path)
		}
	}
}

// TestCompiles builds and vets the output in a throwaway module, so a
// template change that produces invalid Go fails here, not in the SDK.
func TestCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go tool")
	}
	dir := t.TempDir()
	files := generate(t)
	files["go.mod"] = []byte("module example.test/sdk\n\ngo 1.23\n")
	// The messages refer to two types each SDK writes by hand.
	files["internal/wire/types.go"] = []byte("package wire\n\ntype Int64 int64\n")
	for p, src := range files {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go vet: %v\n%s", err, out)
	}
}

func TestCamel(t *testing.T) {
	for in, want := range map[string]string{
		"not_found":                 "NotFound",
		"admin:read:directory":      "AdminReadDirectory",
		"directory.read":            "DirectoryRead",
		"invalid_client":            "InvalidClient",
		"identity_kind_unsupported": "IdentityKindUnsupported",
		"user_id":                   "UserID",
		"mcp_jwks_url":              "MCPJWKSURL",
	} {
		if got := camel(in); got != want {
			t.Errorf("camel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	for ms, want := range map[model.Millis]string{
		200:     "200 * time.Millisecond",
		1000:    "time.Second",
		30000:   "30 * time.Second",
		60000:   "time.Minute",
		900000:  "15 * time.Minute",
		3600000: "time.Hour",
		1500:    "1500 * time.Millisecond",
	} {
		if got := duration(ms); got != want {
			t.Errorf("duration(%d) = %q, want %q", ms, got, want)
		}
	}
}
