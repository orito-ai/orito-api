// Package typescript renders the model as TypeScript for orito-sdk-typescript.
//
// There is no formatter to run in-process, so the templates and helpers here
// produce what Biome would (2-space indent, double quotes, 120 columns). The
// SDK's own lint fails if they drift, and its generate-check compares bytes.
package typescript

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

// lineWidth is the SDK's Biome lineWidth.
const lineWidth = 120

var outputs = []struct{ template, path string }{
	{"procedures.ts.tmpl", "src/internal/wire/procedures.gen.ts"},
	{"contract.ts.tmpl", "src/internal/contract.gen.ts"},
	{"messages.ts.tmpl", "src/internal/wire/messages.gen.ts"},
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
	"q":        strconv.Quote,
	"upper":    upperSnake,
	"const":    constDecl,
	"ms":       func(ms model.Millis) string { return strconv.FormatInt(int64(ms), 10) },
	"float":    func(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) },
	"sorted":   model.Sorted,
	"byStatus": model.SortedStatus,

	"field":            field,
	"decodeExpr":       decodeExpr,
	"decoderSignature": decoderSignature,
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

// constDecl writes `export const NAME = value;`, breaking after `=` the way
// Biome does when the line would be too long.
func constDecl(name, value string) string {
	line := "export const " + name + " = " + value + ";"
	if len(line) <= lineWidth {
		return line
	}
	return "export const " + name + " =\n  " + value + ";"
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
