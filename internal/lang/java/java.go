// Package java renders the model as Java for orito-sdk-java.
//
// There is no formatter to run in-process, so the templates produce what
// google-java-format would (2-space indent, 100 columns, `//` comments that it
// leaves alone, one-line Javadoc). The SDK's format check fails if they drift,
// and its generate-check compares bytes.
package java

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"time"
	"unicode"

	"github.com/orito-ai/orito-api/internal/model"
)

//go:embed templates/*.tmpl
var templates embed.FS

// lineWidth is google-java-format's column limit.
const lineWidth = 100

// pkg is the internal package the generated classes live in. The module
// does not export it.
const pkg = "ai/orito/internal/gen"

var outputs = []struct{ template, path string }{
	{"Procedures.java.tmpl", "orito-sdk/src/main/java/" + pkg + "/Procedures.java"},
	{"Contract.java.tmpl", "orito-sdk/src/main/java/" + pkg + "/Contract.java"},
}

// Generate renders m. The result maps paths relative to the SDK repository
// root to source.
func Generate(m *model.Model) (map[string][]byte, error) {
	t, err := template.New("").Funcs(funcs).ParseFS(templates, "templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(outputs))
	for _, o := range outputs {
		var buf bytes.Buffer
		if err := t.ExecuteTemplate(&buf, o.template, m); err != nil {
			return nil, fmt.Errorf("%s: %w", o.template, err)
		}
		out[o.path] = tidy(buf.Bytes())
	}
	src, err := messagesSource(m)
	if err != nil {
		return nil, err
	}
	out[messagesPath] = src
	return out, nil
}

var funcs = template.FuncMap{
	"q":        strconv.Quote,
	"upper":    upperSnake,
	"str":      func(name, value string) string { return field("String", name, strconv.Quote(value)) },
	"int":      func(name string, n any) string { return field("int", name, fmt.Sprint(n)) },
	"double":   func(name string, f float64) string { return field("double", name, double(f)) },
	"duration": func(name string, ms model.Millis) string { return field("Duration", name, duration(ms)) },
	"list":     list,
	"arrow":    arrow,
	"sorted":   model.Sorted,
	"byStatus": model.SortedStatus,
}

// upperSnake turns a schema name into an UPPER_SNAKE identifier:
// "GetCustomUserAttributeLabels" → "GET_CUSTOM_USER_ATTRIBUTE_LABELS",
// "not_found" → "NOT_FOUND", "directory.read" → "DIRECTORY_READ".
func upperSnake(s string) string {
	var words []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ':' || r == '.' }) {
		start := 0
		rs := []rune(part)
		for i := 1; i < len(rs); i++ {
			if unicode.IsUpper(rs[i]) && unicode.IsLower(rs[i-1]) {
				words = append(words, string(rs[start:i]))
				start = i
			}
		}
		words = append(words, string(rs[start:]))
	}
	return strings.ToUpper(strings.Join(words, "_"))
}

// field writes a public constant at class-body indent, breaking after `=`
// with a 4-space continuation the way google-java-format does when the line
// would be too long.
func field(typ, name, value string) string {
	head := "  public static final " + typ + " " + name + " ="
	if len(head)+1+len(value)+1 <= lineWidth {
		return head + " " + value + ";"
	}
	return head + "\n      " + value + ";"
}

// arrow writes one switch rule, `label -> expr;`, at the given indent, breaking
// after the arrow with a 4-space continuation when the line would be too long.
func arrow(indent int, label, expr string) string {
	pad := strings.Repeat(" ", indent)
	line := pad + label + " -> " + expr + ";"
	if len(line) <= lineWidth {
		return line
	}
	return pad + label + " ->\n" + pad + "    " + expr + ";"
}

// list writes an immutable List<String> constant.
func list(name string, xs []string) string {
	qs := make([]string, len(xs))
	for i, x := range xs {
		qs[i] = strconv.Quote(x)
	}
	return field("List<String>", name, "List.of("+strings.Join(qs, ", ")+")")
}

// double writes f as a Java double literal, always with a decimal point.
func double(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// duration writes ms as a java.time.Duration factory call in the largest
// unit that represents it exactly.
func duration(ms model.Millis) string {
	d := ms.Duration()
	for _, u := range []struct {
		d    time.Duration
		name string
	}{{time.Hour, "ofHours"}, {time.Minute, "ofMinutes"}, {time.Second, "ofSeconds"}} {
		if d%u.d == 0 {
			return fmt.Sprintf("Duration.%s(%d)", u.name, d/u.d)
		}
	}
	return fmt.Sprintf("Duration.ofMillis(%d)", ms)
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

// tidy removes trailing spaces and runs of blank lines that template
// conditionals leave behind, and ends the file with one newline.
func tidy(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	s := blankRuns.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return []byte(strings.TrimSpace(s) + "\n")
}
