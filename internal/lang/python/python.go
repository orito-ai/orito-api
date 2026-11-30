// Package python renders the model as Python for orito-sdk-python.
//
// There is no formatter to run in-process, so the templates produce what
// `ruff format` would (line length 100). The SDK's lint fails if they drift,
// and its generate-check compares bytes.
package python

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"unicode"

	"github.com/orito-ai/orito-api/internal/model"
)

//go:embed templates/*.tmpl
var templates embed.FS

// lineWidth is the SDK's ruff line-length.
const lineWidth = 100

var outputs = []struct{ template, path string }{
	{"procedures.py.tmpl", "src/orito/_wire/procedures_gen.py"},
	{"contract.py.tmpl", "src/orito/_contract_gen.py"},
	{"messages.py.tmpl", "src/orito/_wire/messages_gen.py"},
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
	return out, nil
}

var funcs = template.FuncMap{
	"q":        quote,
	"upper":    upperSnake,
	"const":    constDecl,
	"seconds":  seconds,
	"int":      func(n any) string { return fmt.Sprint(n) },
	"float":    float,
	"sorted":   model.Sorted,
	"byStatus": model.SortedStatus,
	"tuple":    tuple,

	"sentField":        sentField,
	"receivedField":    receivedField,
	"decodeArg":        decodeArg,
	"decoderSignature": decoderSignature,
}

// quote writes s as a Python string literal in ruff's preferred double quotes.
// The schema's strings are plain ASCII, which strconv.Quote writes the same
// way Python reads it.
func quote(s string) string { return strconv.Quote(s) }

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

// tuple writes a tuple of string literals as ruff formats it.
func tuple(xs []string) string {
	qs := make([]string, len(xs))
	for i, x := range xs {
		qs[i] = quote(x)
	}
	if len(qs) == 1 {
		return "(" + qs[0] + ",)"
	}
	return "(" + strings.Join(qs, ", ") + ")"
}

// float writes f as a Python float literal: always with a decimal point, so
// the constant's type is float.
func float(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// seconds writes a millisecond duration as Python float seconds, the SDK's
// unit for durations.
func seconds(ms model.Millis) string { return float(float64(ms) / 1000) }

// constDecl writes `NAME: Final = value`, wrapping the value in parentheses
// the way ruff does when the line would be too long.
func constDecl(name, value string) string {
	line := name + ": Final = " + value
	if len(line) <= lineWidth {
		return line
	}
	return name + ": Final = (\n    " + value + "\n)"
}

var blankRuns = regexp.MustCompile(`\n{4,}`)

// tidy removes trailing spaces and runs of more than two blank lines that
// template conditionals leave behind, and ends the file with one newline.
func tidy(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	s := blankRuns.ReplaceAllString(strings.Join(lines, "\n"), "\n\n\n")
	return []byte(strings.TrimSpace(s) + "\n")
}
