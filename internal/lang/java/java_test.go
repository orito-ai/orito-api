package java

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/model"
	"github.com/orito-ai/orito-api/internal/testtool"
)

var update = flag.Bool("update", false, "rewrite testdata/golden/java from the current output")

var goldenDir = filepath.Join("..", "..", "..", "testdata", "golden", "java")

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

// writeOutput writes the generated files under a temporary directory and
// returns their paths.
func writeOutput(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for p, src := range generate(t) {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return dir, paths
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", filepath.Base(name), err, out)
	}
}

// stubs declare what the generated code uses from the SDK and its one
// dependency, with the SDK's signatures: the getters in
// ai.orito.internal.wire.Decode, and JSpecify's @Nullable.
var stubs = map[string]string{
	"stubs/ai/orito/internal/wire/Decode.java": `package ai.orito.internal.wire;

import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.function.BiFunction;
import java.util.function.Function;
import org.jspecify.annotations.Nullable;

public final class Decode {
  private Decode() {}

  public static final class DecodeException extends RuntimeException {
    private static final long serialVersionUID = 1L;
  }

  public static String string(Map<String, Object> d, String key) { return ""; }
  public static List<String> strings(Map<String, Object> d, String key) { return List.of(); }
  public static boolean bool(Map<String, Object> d, String key) { return false; }
  public static List<Boolean> bools(Map<String, Object> d, String key) { return List.of(); }
  public static int int32(Map<String, Object> d, String key) { return 0; }
  public static Optional<Long> int64(Map<String, Object> d, String key) { return Optional.empty(); }
  public static List<Long> int64s(Map<String, Object> d, String key) { return List.of(); }

  public static <T> @Nullable T optional(
      Map<String, Object> d, String key, BiFunction<Map<String, Object>, String, T> get) {
    return null;
  }

  public static <T> @Nullable T message(
      Map<String, Object> d, String key, Function<Map<String, Object>, T> decode) {
    return null;
  }

  public static <T> List<T> messages(
      Map<String, Object> d, String key, Function<Map<String, Object>, T> decode) {
    return List.of();
  }
}
`,
	"stubs/org/jspecify/annotations/Nullable.java": `package org.jspecify.annotations;

import java.lang.annotation.ElementType;
import java.lang.annotation.Target;

@Target(ElementType.TYPE_USE)
public @interface Nullable {}
`,
}

// TestCompiles compiles the output the way orito-sdk-java does (release 17,
// all lint warnings as errors), with javac from ORITO_JAVAC or PATH.
func TestCompiles(t *testing.T) {
	javac := testtool.Find(t, "ORITO_JAVAC", "javac")
	dir, paths := writeOutput(t)
	for p, src := range stubs {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	args := append([]string{"--release", "17", "-Xlint:all", "-Werror", "-d", filepath.Join(dir, "classes")}, paths...)
	run(t, javac, args...)
}

// TestFormatted checks the output is exactly what google-java-format writes,
// with the google-java-format all-deps jar in ORITO_GJF_JAR and java from
// ORITO_JAVA or PATH.
// The SDK's generate-check compares bytes, so the formatter must have nothing
// to change.
func TestFormatted(t *testing.T) {
	jar := testtool.Find(t, "ORITO_GJF_JAR", "")
	java := testtool.Find(t, "ORITO_JAVA", "java")
	_, paths := writeOutput(t)
	args := []string{}
	// The formatter uses javac internals, which the JDK no longer exports by default.
	for _, p := range []string{"api", "code", "file", "parser", "tree", "util"} {
		args = append(args, "--add-exports", "jdk.compiler/com.sun.tools.javac."+p+"=ALL-UNNAMED")
	}
	args = append(args, "-jar", jar, "--dry-run", "--set-exit-if-changed")
	run(t, java, append(args, paths...)...)
}

func TestHelpers(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{upperSnake("GetCustomUserAttributeLabels"), "GET_CUSTOM_USER_ATTRIBUTE_LABELS"},
		{upperSnake("admin:read:directory"), "ADMIN_READ_DIRECTORY"},
		{upperSnake("directory.read"), "DIRECTORY_READ"},
		{duration(200), "Duration.ofMillis(200)"},
		{duration(30000), "Duration.ofSeconds(30)"},
		{duration(900000), "Duration.ofMinutes(15)"},
		{duration(3600000), "Duration.ofHours(1)"},
		{double(2), "2.0"},
		{arrow(6, "default", "x"), "      default -> x;"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	long := field("String", "A", `"`+strings.Repeat("x", lineWidth)+`"`)
	if !strings.Contains(long, " =\n      \"") {
		t.Errorf("long field not wrapped: %q", long[:40])
	}
}

func TestDecodeExpr(t *testing.T) {
	for _, c := range []struct {
		f    model.Field
		want string
	}{
		{model.Field{JSONName: "id", Kind: model.KindString}, `Decode.string(d, "id")`},
		{model.Field{JSONName: "code", Kind: model.KindString, Optional: true}, `Decode.optional(d, "code", Decode::string)`},
		{model.Field{JSONName: "n", Kind: model.KindInt64}, `Decode.int64(d, "n").orElse(0L)`},
		{model.Field{JSONName: "n", Kind: model.KindInt64, Optional: true}, `Decode.int64(d, "n").orElse(null)`},
		{model.Field{JSONName: "bs", Kind: model.KindBool, Repeated: true}, `Decode.bools(d, "bs")`},
		{model.Field{JSONName: "ns", Kind: model.KindInt64, Repeated: true}, `Decode.int64s(d, "ns")`},
		{model.Field{JSONName: "u", Kind: model.KindMessage, Message: "User"}, `Decode.message(d, "u", Messages::decodeUser)`},
		{model.Field{JSONName: "us", Kind: model.KindMessage, Message: "User", Repeated: true}, `Decode.messages(d, "us", Messages::decodeUser)`},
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
	if _, err := javaType(model.Field{Name: "default", JSONName: "default", Kind: model.KindString}); err == nil {
		t.Error("a field named after a Java keyword must be rejected")
	}
}

// TestEncodeStmt covers proto-JSON's omission of zero values: a field
// without presence is written only when it isn't its zero value, one with
// presence whenever it is set.
func TestEncodeStmt(t *testing.T) {
	for _, c := range []struct {
		f    model.Field
		want string
	}{
		{model.Field{JSONName: "keyword", Kind: model.KindString}, `if (!m.keyword().isEmpty()) out.put("keyword", m.keyword());`},
		{model.Field{JSONName: "on", Kind: model.KindBool}, `if (m.on()) out.put("on", true);`},
		{model.Field{JSONName: "page", Kind: model.KindInt32}, `if (m.page() != 0) out.put("page", m.page());`},
		{model.Field{JSONName: "n", Kind: model.KindInt64}, `if (m.n() != 0) out.put("n", Long.toString(m.n()));`},
		{model.Field{JSONName: "ids", Kind: model.KindString, Repeated: true}, `if (!m.ids().isEmpty()) out.put("ids", m.ids());`},
		{model.Field{JSONName: "code", Kind: model.KindString, Oneof: "key"}, `    put(out, "code", m.code());`},
		{model.Field{JSONName: "f", Kind: model.KindMessage, Message: "F"}, `    put(out, "f", m.f(), Messages::encodeF);`},
	} {
		got, err := encodeStmt(c.f)
		if err != nil || got != c.want {
			t.Errorf("encodeStmt(%+v) = %q, %v; want %q", c.f, got, err, c.want)
		}
	}
}

func TestMethodWraps(t *testing.T) {
	long := strings.Repeat("X", 50)
	if got, want := method("public static "+long, "decode"+long, "Map<String, Object> d"),
		"  public static "+long+"\n      decode"+long+"(Map<String, Object> d) {"; got != want {
		t.Errorf("a name that doesn't fit breaks before it:\n%s", got)
	}
	if got, want := method("public static Map<String, Object>", "encode"+strings.Repeat("Y", 40), strings.Repeat("Y", 40)+" m"),
		"  public static Map<String, Object> encode"+strings.Repeat("Y", 40)+"(\n      "+strings.Repeat("Y", 40)+" m) {"; got != want {
		t.Errorf("a parameter that doesn't fit breaks after the parenthesis:\n%s", got)
	}
}

func TestBothDirectionsRejected(t *testing.T) {
	m := &model.Model{Messages: []model.Message{{Name: "M", Sent: true, Received: true}}}
	if _, err := messagesSource(m); err == nil {
		t.Error("a message both sent and received must be rejected")
	}
}
