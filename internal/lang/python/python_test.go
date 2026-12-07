package python

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/model"
	"github.com/orito-ai/orito-api/internal/testtool"
)

var update = flag.Bool("update", false, "rewrite testdata/golden/python from the current output")

var goldenDir = filepath.Join("..", "..", "..", "testdata", "golden", "python")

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

// pyproject matches the ruff settings of orito-sdk-python.
const pyproject = `[tool.ruff]
line-length = 100
target-version = "py310"

[tool.ruff.lint]
select = ["E", "F", "W", "I", "B", "UP", "SIM", "RUF", "ASYNC", "PT", "TID", "S"]
ignore = ["E501"]
`

func writeOutput(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := generate(t)
	files["pyproject.toml"] = []byte(pyproject)
	for p, src := range files {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func run(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", filepath.Base(name), strings.Join(args, " "), err, out)
	}
}

// TestCompiles checks that the output compiles on Python 3.10, the oldest
// Python the SDK supports, with ruff from ORITO_RUFF or PATH instead of a
// Python. Whatever rules are selected, ruff reports invalid syntax, and syntax
// newer than its target-version. The selected rules add the errors Python finds
// only when it compiles: F7 (break, continue, return and yield outside their
// blocks), F404 (a late __future__ import), F406 (import * below the module
// level), F622 (two starred targets), PLE0115 and PLE0117 (a nonlocal name that
// is also global, or has no binding), PLE0118 (a name used before its global
// declaration) and PLE1142 (await outside an async function). ruff has no rule
// for a return with a value in an async generator.
func TestCompiles(t *testing.T) {
	ruff := testtool.Find(t, "ORITO_RUFF", "ruff")
	dir := writeOutput(t)
	run(t, dir, ruff, "check", "--select", "F7,F404,F406,F622,PLE0115,PLE0117,PLE0118,PLE1142", "src")
}

// TestRuff checks the output is already formatted and lint-clean, with ruff
// from ORITO_RUFF or PATH. The SDK's generate-check compares bytes, so the
// formatter must have nothing to change.
func TestRuff(t *testing.T) {
	ruff := testtool.Find(t, "ORITO_RUFF", "ruff")
	dir := writeOutput(t)
	run(t, dir, ruff, "format", "--check", "src")
	run(t, dir, ruff, "check", "src")
}

func TestUpperSnake(t *testing.T) {
	for in, want := range map[string]string{
		"GetCustomUserAttributeLabels": "GET_CUSTOM_USER_ATTRIBUTE_LABELS",
		"not_found":                    "NOT_FOUND",
		"admin:read:directory":         "ADMIN_READ_DIRECTORY",
		"directory.read":               "DIRECTORY_READ",
	} {
		if got := upperSnake(in); got != want {
			t.Errorf("upperSnake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLiterals(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{seconds(200), "0.2"},
		{seconds(30000), "30.0"},
		{seconds(3600000), "3600.0"},
		{float(2), "2.0"},
		{float(0.8), "0.8"},
		{tuple([]string{"RS256"}), `("RS256",)`},
		{tuple([]string{"a", "b"}), `("a", "b")`},
	} {
		if c.got != c.want {
			t.Errorf("got %s, want %s", c.got, c.want)
		}
	}
	long := constDecl("A", `"`+strings.Repeat("x", lineWidth)+`"`)
	if !strings.HasPrefix(long, "A: Final = (\n    \"") {
		t.Errorf("long line not wrapped: %q", long[:24])
	}
}

func TestSnake(t *testing.T) {
	for in, want := range map[string]string{
		"User":              "user",
		"AICoworkerDetails": "ai_coworker_details",
		"GetCustomUserAttributeLabelsResponseLabel": "get_custom_user_attribute_labels_response_label",
		"DateTimeAttribute":                         "date_time_attribute",
	} {
		if got := snake(in); got != want {
			t.Errorf("snake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeExpr(t *testing.T) {
	for _, c := range []struct {
		f    model.Field
		want string
	}{
		{model.Field{JSONName: "id", Kind: model.KindString}, `decode.string(d, "id")`},
		{model.Field{JSONName: "code", Kind: model.KindString, Optional: true}, `decode.optional(d, "code", decode.string)`},
		{model.Field{JSONName: "n", Kind: model.KindInt64}, `decode.int64(d, "n") or 0`},
		{model.Field{JSONName: "n", Kind: model.KindInt64, Optional: true}, `decode.int64(d, "n")`},
		{model.Field{JSONName: "bs", Kind: model.KindBool, Repeated: true}, `decode.booleans(d, "bs")`},
		{model.Field{JSONName: "ns", Kind: model.KindInt64, Repeated: true}, `decode.int64s(d, "ns")`},
		{model.Field{JSONName: "u", Kind: model.KindMessage, Message: "User"}, `decode.message(d, "u", decode_user)`},
		{model.Field{JSONName: "us", Kind: model.KindMessage, Message: "User", Repeated: true}, `decode.messages(d, "us", decode_user)`},
	} {
		got, err := decodeExpr(c.f)
		if err != nil || got != c.want {
			t.Errorf("decodeExpr(%+v) = %q, %v; want %q", c.f, got, err, c.want)
		}
	}
	for _, f := range []model.Field{
		{Name: "d", Kind: model.KindDouble},
		{Name: "ds", Kind: model.KindDouble, Repeated: true},
	} {
		if _, err := decodeExpr(f); err == nil {
			t.Errorf("decodeExpr(%+v) succeeded; want an unsupported-field error", f)
		}
	}
	if _, err := receivedField(model.Field{Name: "from", Kind: model.KindString}); err == nil {
		t.Error("a field named after a Python keyword must be rejected")
	}
}

func TestDecodeArgWraps(t *testing.T) {
	f := model.Field{
		Name: "labels", JSONName: "labels", Kind: model.KindMessage, Repeated: true,
		Message: "GetCustomUserAttributeLabelsResponseLabelDetails",
	}
	got, err := decodeArg(f)
	if err != nil {
		t.Fatal(err)
	}
	want := "labels=decode.messages(\n" +
		`            d, "labels", decode_get_custom_user_attribute_labels_response_label_details` + "\n" +
		"        ),"
	if got != want {
		t.Errorf("decodeArg = %q, want %q", got, want)
	}
}

func TestBothDirectionsRejected(t *testing.T) {
	if _, err := decoderSignature(model.Message{Name: "M", Sent: true, Received: true}); err == nil {
		t.Error("a message both sent and received must be rejected")
	}
}
