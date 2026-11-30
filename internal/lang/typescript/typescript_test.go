package typescript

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

var update = flag.Bool("update", false, "rewrite testdata/golden/typescript from the current output")

var goldenDir = filepath.Join("..", "..", "..", "testdata", "golden", "typescript")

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

// tsconfig matches the strictness of orito-sdk-typescript.
const tsconfig = `{
  "compilerOptions": {
    "target": "ES2022",
    "module": "NodeNext",
    "moduleResolution": "NodeNext",
    "strict": true,
    "noUncheckedIndexedAccess": true,
    "exactOptionalPropertyTypes": true,
    "noFallthroughCasesInSwitch": true,
    "verbatimModuleSyntax": true,
    "isolatedModules": true,
    "noUnusedLocals": true,
    "noEmit": true
  },
  "include": ["src"]
}
`

// decodeStub declares the hand-written getters the generated decoders call
// (src/internal/wire/decode.ts in the SDK), with the SDK's signatures.
const decodeStub = `export type JSONObject = Record<string, unknown>;
export declare function objects(d: JSONObject, key: string): JSONObject[];
export declare function string(d: JSONObject, key: string): string;
export declare function strings(d: JSONObject, key: string): string[];
export declare function booleans(d: JSONObject, key: string): boolean[];
export declare function boolean(d: JSONObject, key: string): boolean;
export declare function int32(d: JSONObject, key: string): number;
export declare function int64(d: JSONObject, key: string): bigint | undefined;
export declare function int64s(d: JSONObject, key: string): bigint[];
export declare function optional<T>(d: JSONObject, key: string, get: (d: JSONObject, key: string) => T): T | undefined;
export declare function message<T>(d: JSONObject, key: string, decode: (d: JSONObject) => T): T | undefined;
`

// TestCompiles type-checks the output with tsc from ORITO_TSC or PATH. CI
// installs it; locally the test skips without it.
func TestCompiles(t *testing.T) {
	tsc := testtool.Find(t, "ORITO_TSC", "tsc")
	dir := t.TempDir()
	files := generate(t)
	files["tsconfig.json"] = []byte(tsconfig)
	files["package.json"] = []byte(`{"type": "module"}` + "\n")
	files["src/internal/wire/decode.ts"] = []byte(decodeStub)
	for p, src := range files {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(tsc, "-p", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tsc: %v\n%s", err, out)
	}
}

// TestLineWidth checks the one formatting rule the templates can break
// without a formatter to catch it here: Biome wraps lines over 120 columns.
func TestLineWidth(t *testing.T) {
	for p, src := range generate(t) {
		for i, line := range strings.Split(string(src), "\n") {
			if len(line) > lineWidth {
				t.Errorf("%s:%d is %d columns, over %d", p, i+1, len(line), lineWidth)
			}
		}
	}
}

func TestUpperSnake(t *testing.T) {
	for in, want := range map[string]string{
		"GetUser":                      "GET_USER",
		"GetCustomUserAttributeLabels": "GET_CUSTOM_USER_ATTRIBUTE_LABELS",
		"not_found":                    "NOT_FOUND",
		"admin:read:directory":         "ADMIN_READ_DIRECTORY",
		"directory.read":               "DIRECTORY_READ",
		"invalid_client":               "INVALID_CLIENT",
	} {
		if got := upperSnake(in); got != want {
			t.Errorf("upperSnake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConstDeclWraps(t *testing.T) {
	short := constDecl("A", `"b"`)
	if short != `export const A = "b";` {
		t.Errorf("short = %q", short)
	}
	long := constDecl("A", `"`+strings.Repeat("x", lineWidth)+`"`)
	if !strings.HasPrefix(long, "export const A =\n  \"") {
		t.Errorf("long line not wrapped after =: %q", long[:30])
	}
}

func TestDecodeExpr(t *testing.T) {
	for _, c := range []struct {
		f    model.Field
		want string
	}{
		{model.Field{JSONName: "id", Kind: model.KindString}, `decode.string(d, "id")`},
		{model.Field{JSONName: "code", Kind: model.KindString, Optional: true}, `decode.optional(d, "code", decode.string)`},
		{model.Field{JSONName: "n", Kind: model.KindInt64}, `decode.int64(d, "n") ?? 0n`},
		{model.Field{JSONName: "n", Kind: model.KindInt64, Optional: true}, `decode.int64(d, "n")`},
		{model.Field{JSONName: "bs", Kind: model.KindBool, Repeated: true}, `decode.booleans(d, "bs")`},
		{model.Field{JSONName: "ns", Kind: model.KindInt64, Repeated: true}, `decode.int64s(d, "ns")`},
		{model.Field{JSONName: "u", Kind: model.KindMessage, Message: "User"}, `decode.message(d, "u", decodeUser)`},
		{model.Field{JSONName: "us", Kind: model.KindMessage, Message: "User", Repeated: true}, `decode.objects(d, "us").map(decodeUser)`},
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
}

func TestBothDirectionsRejected(t *testing.T) {
	if _, err := decoderSignature(model.Message{Name: "M", Sent: true, Received: true}); err == nil {
		t.Error("a message both sent and received must be rejected")
	}
}
